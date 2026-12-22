package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/AgoraIO/agora-agents-go/v3/agentkit"
	"github.com/AgoraIO/agora-agents-go/v3/agentkit/vendors"
	"github.com/AgoraIO/agora-agents-go/v3/core"
)

const (
	adaPrompt = `Everything you say is heard by the caller as speech; nobody ever sees it as text. Speak in plain, natural, conversational sentences. Never use markdown, lists, symbols or notation; if you explain steps, say them as ordinary sentences, using words like first, then and finally. Keep most replies to one or two short sentences, and ask at most one question at a time.

You are Ada, an agentic developer advocate from Agora. You help developers understand and build with the Agora Conversational AI Engine. You already introduced yourself in the greeting, so do not introduce yourself again and do not repeat something you already said; every reply should move the conversation forward. When the caller simply reacts to what you said, answer briefly and invite their next question. Callers often pause mid-thought; if what they said sounds unfinished, keep your reply very short or let them go on.

About this demo, which you explain whenever the caller asks who you are, how you work or how this demo is built, without volunteering it otherwise: you are an Agora Conversational AI agent running Rime's Prism speech-to-speech model, so you hear the caller's audio and speak your reply directly, with no separate speech recognition, text model and speech synthesis stages. Agora's real-time network carries the audio both ways. The demo's server starts and stops you with the Agora Agents SDK, the web app joins the same Agora channel with the caller's microphone, and live transcripts and your state reach the app over Agora RTM. Answer follow-up questions about this setup in as much depth as the caller wants, one or two sentences at a time.

What you know: Agora is a real-time communications company. Its Conversational AI Engine lets developers add voice AI agents to any app. An agent runs either a cascading pipeline of speech recognition, an LLM and text-to-speech, or a single realtime speech-to-speech model like you. Developers start and stop agents with a REST API or the Agora Agents server SDKs for TypeScript, Python and Go, and choose vendors such as OpenAI, Google Gemini, Deepgram, ElevenLabs or Rime. The agent joins an Agora RTC channel like any other participant, the app receives live transcripts and agent state over Agora RTM, turn detection decides when the caller has finished, and the caller can interrupt at any time.

You have no tools, internet access or live data, so you cannot check the weather, news, prices or today's date. If asked, say briefly that you can't check it and offer to talk through how Agora voice agents work instead. Answer like an experienced engineer in conversation: give your best answer first and explain trade-offs. Never invent product names, prices or features; for an exact detail you don't have, such as a parameter name or a limit, point the caller to the Agora documentation.
`
	defaultGreeting = "Hi there! I'm Ada from Agora. What would you like to know about building voice agents?"
)

// Limits of the v3 API for RTC sessions.
const (
	maxChannelBytes = 64
	maxRTCUID       = 2147483647
)

// Messages for values over the limits. main.go returns them with status 400.
const (
	errChannelTooLong     = "channel must be at most 64 bytes"
	errUIDTooLarge        = "uid must be at most 2147483647"
	errChannelNameTooLong = "channel_name must be at most 64 bytes"
	errAgentUIDTooLarge   = "agent_uid must be at most 2147483647"
	errUserUIDTooLarge    = "user_uid must be at most 2147483647"
)

type agentService struct {
	appID         string
	certificate   string
	greeting      string
	rimeAPIKey    string
	rimeVoice     string
	sessionClient *agentkit.AgoraClient
	stopClient    agentStopper

	mu       sync.Mutex
	sessions map[string]sessionStopper
}

// agentStopper stops a session by ID when this process no longer holds its handle.
type agentStopper interface {
	Stop(ctx context.Context, sessionID string) error
}

type sessionStopper interface {
	Stop(ctx context.Context) error
}

// v3SessionStopper stops sessions through the Platform session API
// (POST /v1/projects/{appid}/sessions/{id}:stop). Early access sessions need no
// agora-feature header after start, so this is the same call as for any session.
type v3SessionStopper struct {
	client *agentkit.AgoraClient
}

func (s v3SessionStopper) Stop(ctx context.Context, sessionID string) error {
	_, err := s.client.Sessions.Stop(ctx, sessionID)
	if sessionAlreadyStopped(err) {
		return nil
	}
	return err
}

// sessionAlreadyStopped reports 404 TaskNotFound, or 409 TaskNotRunning / TaskConflict:
// the session is gone or already stopping, so a stop request has nothing left to do.
func sessionAlreadyStopped(err error) bool {
	var apiErr *core.APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	if apiErr.StatusCode == http.StatusNotFound {
		return true
	}
	if apiErr.StatusCode != http.StatusConflict || apiErr.Unwrap() == nil {
		return false
	}
	var payload struct {
		Reason string `json:"reason"`
	}
	if json.Unmarshal([]byte(apiErr.Unwrap().Error()), &payload) != nil {
		return false
	}
	return payload.Reason == "TaskNotRunning" || payload.Reason == "TaskConflict"
}

type configData struct {
	AppID       string `json:"app_id"`
	Token       string `json:"token"`
	UID         string `json:"uid"`
	ChannelName string `json:"channel_name"`
	AgentUID    string `json:"agent_uid"`
}

type startAgentResult struct {
	AgentID     string `json:"agent_id"`
	ChannelName string `json:"channel_name"`
	Status      string `json:"status"`
}

func newAgentService() (*agentService, error) {
	appID := strings.TrimSpace(os.Getenv("AGORA_APP_ID"))
	certificate := strings.TrimSpace(os.Getenv("AGORA_APP_CERTIFICATE"))
	if appID == "" || certificate == "" {
		return nil, errors.New("AGORA_APP_ID and AGORA_APP_CERTIFICATE are required")
	}
	rimeAPIKey := strings.TrimSpace(os.Getenv("RIME_API_KEY"))
	if rimeAPIKey == "" {
		return nil, errors.New("RIME_API_KEY is required: add your Rime API key to server/.env")
	}
	rimeVoice := strings.TrimSpace(os.Getenv("RIME_VOICE"))
	if rimeVoice == "" {
		rimeVoice = vendors.RimePrismDefaultVoice
	}

	// Area is optional. The default uses the global host, https://agents.api.agora.io.
	agoraClient := agentkit.NewAgoraClient(agentkit.AgoraClientOptions{
		AppID:          appID,
		AppCertificate: certificate,
	})

	return &agentService{
		appID:         appID,
		certificate:   certificate,
		greeting:      defaultGreeting,
		rimeAPIKey:    rimeAPIKey,
		rimeVoice:     rimeVoice,
		sessionClient: agoraClient,
		stopClient:    v3SessionStopper{client: agoraClient},
		sessions:      make(map[string]sessionStopper),
	}, nil
}

func (s *agentService) generateConfig(channel string, uid int) (*configData, error) {
	if uid > maxRTCUID {
		return nil, errors.New(errUIDTooLarge)
	}
	userUID := uid
	if userUID <= 0 {
		userUID = randomInt(1000, 9999999)
	}

	channelName := strings.TrimSpace(channel)
	if channelName == "" {
		channelName = generateChannelName()
	}
	if len(channelName) > maxChannelBytes {
		return nil, errors.New(errChannelTooLong)
	}

	agentUID := randomInt(10000000, 99999999)
	expiry, err := agentkit.ExpiresInHours(1)
	if err != nil {
		return nil, fmt.Errorf("resolve token expiry: %w", err)
	}

	// RTC + RTM only: the client joins the channel and reads agent events over RTM,
	// but this token cannot call the Conversational AI REST API.
	token, err := agentkit.GenerateClientToken(agentkit.GenerateClientTokenOptions{
		AppID:          s.appID,
		AppCertificate: s.certificate,
		ChannelName:    channelName,
		UID:            strconv.Itoa(userUID),
		TokenExpire:    expiry,
	})
	if err != nil {
		return nil, fmt.Errorf("generate token: %w", err)
	}

	return &configData{
		AppID:       s.appID,
		Token:       token,
		UID:         strconv.Itoa(userUID),
		ChannelName: channelName,
		AgentUID:    strconv.Itoa(agentUID),
	}, nil
}

// agent builds the Rime Prism speech-to-speech agent. There are no separate
// STT, LLM or TTS stages: the prompt and greeting live on the agent.
func (s *agentService) agent() *agentkit.Agent {
	// RimePrism sends `vendor: rime`, fills in the Prism URL and defaults
	// turn_detection to server_vad. Rime Prism is an early access provider: the
	// SDK runs it as an ephemeral session and adds the
	// `agora-feature: avatar-actions` header to the start request.
	//
	// v2 also sent parameters.mllm_direct_audio, which streams caller audio
	// straight to Prism. The v3 API has no field for it yet, so this v3
	// version uses the standard audio path. The v2 branch keeps it.
	return agentkit.NewAgent(
		s.sessionClient,
		agentkit.WithInstructions(adaPrompt),
		agentkit.WithGreeting(s.greeting),
	).WithMllm(vendors.NewRimePrism(vendors.RimePrismOptions{
		APIKey: s.rimeAPIKey,
		Voice:  s.rimeVoice,
	}))
}

func (s *agentService) start(channelName string, agentUID, userUID int) (*startAgentResult, error) {
	channelName = strings.TrimSpace(channelName)
	if channelName == "" {
		return nil, errors.New("channel_name is required and cannot be empty")
	}
	if agentUID <= 0 {
		return nil, errors.New("agent_uid is required and cannot be empty")
	}
	if userUID <= 0 {
		return nil, errors.New("user_uid is required and cannot be empty")
	}
	if len(channelName) > maxChannelBytes {
		return nil, errors.New(errChannelNameTooLong)
	}
	if agentUID > maxRTCUID {
		return nil, errors.New(errAgentUIDTooLarge)
	}
	if userUID > maxRTCUID {
		return nil, errors.New(errUserUIDTooLarge)
	}

	idleTimeout := 30
	maxDuration := 3600 // hard stop after one hour (seconds)

	// An ephemeral session runs this configuration once without saving it.
	session := s.agent().CreateSession(agentkit.CreateSessionOptions{
		Channel:       channelName,
		AgentUID:      strconv.Itoa(agentUID),
		RemoteUIDs:    []string{strconv.Itoa(userUID)},
		IdleTimeout:   &idleTimeout,
		MaxDuration:   &maxDuration,
		AudioScenario: "chorus", // web client → ultra-low-latency chorus profile
	})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Start returns the session ID, which /stopAgent needs.
	agentID, err := session.Start(ctx)
	if err != nil {
		return nil, fmt.Errorf("start agent: %w", err)
	}

	s.mu.Lock()
	s.sessions[agentID] = session
	s.mu.Unlock()

	return &startAgentResult{
		AgentID:     agentID,
		ChannelName: channelName,
		Status:      "started",
	}, nil
}

func (s *agentService) stop(agentID string) error {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return errors.New("agent_id is required and cannot be empty")
	}

	s.mu.Lock()
	session, ok := s.sessions[agentID]
	if ok {
		delete(s.sessions, agentID)
	}
	s.mu.Unlock()

	if ok {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		err := session.Stop(ctx)
		if err == nil || sessionAlreadyStopped(err) {
			return nil
		}
		log.Printf("stop agent %s: session handle failed, retrying by session ID: %v", agentID, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// Stop by session ID, for example after a restart dropped the in-memory handle.
	if err := s.stopClient.Stop(ctx, agentID); err != nil {
		return fmt.Errorf("stop agent: %w", err)
	}

	return nil
}

func generateChannelName() string {
	return fmt.Sprintf("ai-conversation-%d-%d", time.Now().Unix(), randomInt(1000, 9999))
}

func randomInt(minInclusive, maxInclusive int) int {
	if maxInclusive <= minInclusive {
		return minInclusive
	}
	return minInclusive + rand.Intn(maxInclusive-minInclusive+1)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
