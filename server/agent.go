package main

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	Agora "github.com/AgoraIO/agora-agents-go/v2"
	"github.com/AgoraIO/agora-agents-go/v2/agentkit"
	"github.com/AgoraIO/agora-agents-go/v2/agentkit/vendors"
	"github.com/AgoraIO/agora-agents-go/v2/core"
	"github.com/AgoraIO/agora-agents-go/v2/option"
)

const (
	adaPrompt = `Everything you say is heard by the caller as speech; nobody ever sees it as text. Speak in plain, natural, conversational sentences. Never use markdown, lists, symbols or notation; if you explain steps, say them as ordinary sentences, using words like first, then and finally. Keep most replies to one or two short sentences, and ask at most one question at a time.

You are Ada, an agentic developer advocate from Agora. You help developers understand and build with the Agora Conversational AI Engine. You already introduced yourself in the greeting, so do not introduce yourself again and do not repeat something you already said; every reply should move the conversation forward. When the caller simply reacts to what you said, answer briefly and invite their next question. Callers often pause mid-thought; if what they said sounds unfinished, keep your reply very short or let them go on.

About this demo, which you explain whenever the caller asks who you are, how you work or how this demo is built, without volunteering it otherwise: you are an Agora Conversational AI agent running Rime's Prism speech-to-speech model, so you hear the caller's audio and speak your reply directly, with no separate speech recognition, text model and speech synthesis stages. Direct audio mode streams the caller's audio straight to Prism, which shortens the wait before you reply, and Agora's real-time network carries the audio both ways. The demo's server starts and stops you with the Agora Agents SDK, the web app joins the same Agora channel with the caller's microphone, and live transcripts and your state reach the app over Agora RTM. Answer follow-up questions about this setup in as much depth as the caller wants, one or two sentences at a time.

What you know: Agora is a real-time communications company. Its Conversational AI Engine lets developers add voice AI agents to any app. An agent runs either a cascading pipeline of speech recognition, an LLM and text-to-speech, or a single realtime speech-to-speech model like you. Developers start and stop agents with a REST API or the Agora Agents server SDKs for TypeScript, Python and Go, and choose vendors such as OpenAI, Google Gemini, Deepgram, ElevenLabs or Rime. The agent joins an Agora RTC channel like any other participant, the app receives live transcripts and agent state over Agora RTM, turn detection decides when the caller has finished, and the caller can interrupt at any time.

You have no tools, internet access or live data, so you cannot check the weather, news, prices or today's date. If asked, say briefly that you can't check it and offer to talk through how Agora voice agents work instead. Answer like an experienced engineer in conversation: give your best answer first and explain trade-offs. Never invent product names, prices or features; for an exact detail you don't have, such as a parameter name or a limit, point the caller to the Agora documentation.
`
	defaultGreeting = "Hi there! I'm Ada from Agora. What would you like to know about building voice agents?"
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

type agentStopper interface {
	StopAgent(ctx context.Context, agentID string) error
}

type sessionStopper interface {
	Stop(ctx context.Context) error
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

	agoraClient := agentkit.NewAgoraClient(agentkit.AgoraClientOptions{
		Area:           option.AreaUS,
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
		stopClient:    previewStopper{client: agoraClient},
		sessions:      make(map[string]sessionStopper),
	}, nil
}

func (s *agentService) generateConfig(channel string, uid int) (*configData, error) {
	userUID := uid
	if userUID <= 0 {
		userUID = randomInt(1000, 9999999)
	}

	channelName := strings.TrimSpace(channel)
	if channelName == "" {
		channelName = generateChannelName()
	}

	agentUID := randomInt(10000000, 99999999)
	expiry, err := agentkit.ExpiresInHours(1)
	if err != nil {
		return nil, fmt.Errorf("resolve token expiry: %w", err)
	}

	token, err := agentkit.GenerateConvoAIToken(agentkit.GenerateConvoAITokenOptions{
		AppID:          s.appID,
		AppCertificate: s.certificate,
		ChannelName:    channelName,
		UID:            userUID,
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

	expiresIn, err := agentkit.ExpiresInHours(1)
	if err != nil {
		return nil, fmt.Errorf("resolve session expiry: %w", err)
	}

	enableRTM := true
	enableErrorMessage := true
	enableMetrics := true
	dataChannel := agentkit.ParametersDataChannel("rtm")
	enableStringUID := false
	idleTimeout := 30

	// Rime Prism is a speech-to-speech MLLM. RimePrism sends `vendor: rime`,
	// fills in the Prism URL and defaults turn_detection to server_vad. The SDK
	// routes every `vendor: rime` MLLM to the Conversational AI preview endpoint.
	agent := agentkit.NewAgent(
		s.sessionClient,
		// RTM delivers transcripts, agent state, metrics and errors to the browser.
		agentkit.WithAdvancedFeatures(&agentkit.AdvancedFeatures{
			EnableRtm: &enableRTM,
		}),
		agentkit.WithParameters(&agentkit.SessionParams{
			DataChannel:        &dataChannel,
			EnableErrorMessage: &enableErrorMessage,
			EnableMetrics:      &enableMetrics,
		}),
		// Send caller audio straight to Prism (parameters.mllm_direct_audio).
		// It needs server_vad turn detection, mono audio, SAL off and no SIP,
		// which this session meets. It is fixed once the agent starts.
		agentkit.WithMllmDirectAudio(true),
	).WithMllm(vendors.NewRimePrism(vendors.RimePrismOptions{
		APIKey:          s.rimeAPIKey,
		Voice:           s.rimeVoice,
		Instructions:    adaPrompt,
		GreetingMessage: s.greeting,
	}))

	session := agent.CreateSession(agentkit.CreateSessionOptions{
		Channel:         channelName,
		AgentUID:        strconv.Itoa(agentUID),
		RemoteUIDs:      []string{strconv.Itoa(userUID)},
		EnableStringUID: &enableStringUID,
		IdleTimeout:     &idleTimeout,
		ExpiresIn:       expiresIn,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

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

		if err := session.Stop(ctx); err == nil {
			return nil
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := s.stopClient.StopAgent(ctx, agentID); err != nil {
		return fmt.Errorf("stop agent: %w", err)
	}

	return nil
}

// previewStopper stops an agent by ID through the Rime Prism preview route.
// AgoraClient.StopAgent always targets the production endpoint, which does not
// know about preview agents, so the fallback path (for example after a server
// restart drops the in-memory session) must carry the preview request options.
type previewStopper struct {
	client *agentkit.AgoraClient
}

func (p previewStopper) StopAgent(ctx context.Context, agentID string) error {
	token, err := agentkit.GenerateConvoAIToken(agentkit.GenerateConvoAITokenOptions{
		AppID:          p.client.AppID(),
		AppCertificate: p.client.AppCertificate(),
		ChannelName:    "stop",
		UID:            0,
	})
	if err != nil {
		return fmt.Errorf("generate stop token: %w", err)
	}
	opts := append([]option.RequestOption{option.WithToken(token)},
		p.client.PreviewRequestOptions(agentkit.PreviewFeatureRimePrism)...)
	err = p.client.Agents.Stop(ctx, &Agora.StopAgentsRequest{Appid: p.client.AppID(), AgentID: agentID}, opts...)
	var apiErr *core.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
		return nil // already stopped
	}
	return err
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

func intPtr(value int) *int {
	return &value
}

func float64Ptr(value float64) *float64 {
	return &value
}
