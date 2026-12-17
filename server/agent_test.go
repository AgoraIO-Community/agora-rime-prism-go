package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/AgoraIO/agora-agents-go/v2/agentkit"
	"github.com/AgoraIO/agora-agents-go/v2/option"
)

type recordedRequest struct {
	Method  string
	URL     string
	Feature string
	Body    map[string]interface{}
}

// recordingHTTPClient captures requests (after the SDK's preview gate wrapper
// has set its header) and replies with a canned JSON body.
type recordingHTTPClient struct {
	mu       sync.Mutex
	requests []recordedRequest
	status   int
	response string
}

func (c *recordingHTTPClient) Do(req *http.Request) (*http.Response, error) {
	rec := recordedRequest{
		Method:  req.Method,
		URL:     req.URL.String(),
		Feature: req.Header.Get(agentkit.PreviewFeatureHeader),
	}
	if req.Body != nil {
		raw, _ := io.ReadAll(req.Body)
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &rec.Body)
		}
	}
	c.mu.Lock()
	c.requests = append(c.requests, rec)
	c.mu.Unlock()

	status := c.status
	if status == 0 {
		status = http.StatusOK
	}
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(c.response)),
		Request:    req,
	}, nil
}

func newTestClient(httpClient *recordingHTTPClient) *agentkit.AgoraClient {
	return agentkit.NewAgoraClient(agentkit.AgoraClientOptions{
		Area:           option.AreaUS,
		AppID:          strings.Repeat("a", 32),
		AppCertificate: strings.Repeat("b", 32),
		HTTPClient:     httpClient,
	})
}

func setAgoraEnv(t *testing.T) {
	t.Helper()
	t.Setenv("AGORA_APP_ID", strings.Repeat("a", 32))
	t.Setenv("AGORA_APP_CERTIFICATE", strings.Repeat("b", 32))
}

func setRimeEnv(t *testing.T) {
	t.Helper()
	t.Setenv("RIME_API_KEY", "rime-key")
	t.Setenv("RIME_VOICE", "")
}

func TestNewAgentServiceRequiresRimeKey(t *testing.T) {
	setAgoraEnv(t)
	setRimeEnv(t)
	t.Setenv("RIME_API_KEY", "  ")
	_, err := newAgentService()
	if err == nil || !strings.Contains(err.Error(), "RIME_API_KEY is required") {
		t.Fatalf("expected RIME_API_KEY error, got %v", err)
	}
}

func TestNewAgentServiceRimeVoice(t *testing.T) {
	setAgoraEnv(t)
	setRimeEnv(t)
	svc, err := newAgentService()
	if err != nil {
		t.Fatalf("newAgentService: %v", err)
	}
	if svc.rimeAPIKey != "rime-key" || svc.rimeVoice != "aurora" {
		t.Fatalf("expected key captured and default voice aurora, got voice %q", svc.rimeVoice)
	}

	t.Setenv("RIME_VOICE", " custom ")
	svc, err = newAgentService()
	if err != nil {
		t.Fatalf("newAgentService: %v", err)
	}
	if svc.rimeVoice != "custom" {
		t.Fatalf("expected RIME_VOICE override, got %q", svc.rimeVoice)
	}
}

// startFromEnv starts an agent from a service built by newAgentService and
// returns the start result and the recorded join request.
func startFromEnv(t *testing.T) (*startAgentResult, recordedRequest) {
	t.Helper()
	httpClient := &recordingHTTPClient{response: `{"agent_id":"agent-xyz","create_ts":1,"status":"RUNNING"}`}
	setAgoraEnv(t)
	setRimeEnv(t)
	svc, err := newAgentService()
	if err != nil {
		t.Fatalf("newAgentService: %v", err)
	}
	svc.sessionClient = newTestClient(httpClient)
	result, err := svc.start("room-1", 1234, 5678)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if len(httpClient.requests) != 1 {
		t.Fatalf("expected 1 request, got %d", len(httpClient.requests))
	}
	return result, httpClient.requests[0]
}

func TestStartSendsRimePrismMllmToPreviewEndpoint(t *testing.T) {
	result, req := startFromEnv(t)
	if result.AgentID != "agent-xyz" {
		t.Fatalf("unexpected agent id %q", result.AgentID)
	}

	// Preview route: preview base URL and the Rime Prism gate.
	if !strings.HasPrefix(req.URL, agentkit.PreviewAPIBaseURL) || !strings.HasSuffix(req.URL, "/join") {
		t.Fatalf("expected preview join URL, got %s", req.URL)
	}
	if req.Feature != agentkit.PreviewFeatureRimePrism {
		t.Fatalf("expected agora-feature %q, got %q", agentkit.PreviewFeatureRimePrism, req.Feature)
	}

	props, _ := req.Body["properties"].(map[string]interface{})
	if props == nil {
		t.Fatalf("missing properties in body: %v", req.Body)
	}
	for _, k := range []string{"llm", "tts", "asr"} {
		if _, ok := props[k]; ok {
			t.Fatalf("did not expect %s block in MLLM session", k)
		}
	}
	mllm, _ := props["mllm"].(map[string]interface{})
	if mllm == nil {
		t.Fatalf("missing mllm block: %v", props)
	}
	for k, want := range map[string]string{
		"vendor":           "rime",
		"url":              "wss://prism.api.rime.ai/v1/realtime",
		"api_key":          "rime-key",
		"greeting_message": defaultGreeting,
	} {
		if mllm[k] != want {
			t.Fatalf("mllm.%s = %v, want %q", k, mllm[k], want)
		}
	}
	params, _ := mllm["params"].(map[string]interface{})
	if params["voice"] != "aurora" {
		t.Fatalf("unexpected mllm.params: %v", params)
	}
	td, _ := mllm["turn_detection"].(map[string]interface{})
	if td["mode"] != "server_vad" {
		t.Fatalf("expected turn_detection.mode server_vad, got %v", mllm["turn_detection"])
	}
	msgs, _ := mllm["messages"].([]interface{})
	if len(msgs) != 1 {
		t.Fatalf("expected one system message, got %v", mllm["messages"])
	}
	msg, _ := msgs[0].(map[string]interface{})
	if msg["role"] != "system" || msg["content"] != emmaPrompt {
		t.Fatalf("unexpected system message: %v", msg)
	}
	adv, _ := props["advanced_features"].(map[string]interface{})
	if adv["enable_rtm"] != true || adv["enable_mllm"] != true {
		t.Fatalf("unexpected advanced_features: %v", adv)
	}
	pr, _ := props["parameters"].(map[string]interface{})
	if pr["data_channel"] != "rtm" || pr["enable_error_message"] != true || pr["enable_metrics"] != true {
		t.Fatalf("unexpected parameters: %v", pr)
	}
	if pr["mllm_direct_audio"] != true {
		t.Fatalf("expected parameters.mllm_direct_audio true, got %v", pr)
	}
}

// TestDryRunStartBody prints the resolved start request without calling
// Agora. The API key in the output is the test value. Run it with:
// go test -run TestDryRunStartBody -v
func TestDryRunStartBody(t *testing.T) {
	_, req := startFromEnv(t)
	pretty, err := json.MarshalIndent(req.Body, "", "  ")
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	t.Logf("POST %s\nagora-feature: %s\n%s", req.URL, req.Feature, pretty)
}

func TestPreviewStopperUsesPreviewEndpointAndGate(t *testing.T) {
	httpClient := &recordingHTTPClient{response: `{}`}
	stopper := previewStopper{client: newTestClient(httpClient)}

	if err := stopper.StopAgent(context.Background(), "agent-9"); err != nil {
		t.Fatalf("StopAgent returned error: %v", err)
	}
	if len(httpClient.requests) != 1 {
		t.Fatalf("expected 1 request, got %d", len(httpClient.requests))
	}
	req := httpClient.requests[0]
	if !strings.HasPrefix(req.URL, agentkit.PreviewAPIBaseURL) || !strings.HasSuffix(req.URL, "/agents/agent-9/leave") {
		t.Fatalf("unexpected stop URL %s", req.URL)
	}
	if req.Feature != agentkit.PreviewFeatureRimePrism {
		t.Fatalf("expected agora-feature %q, got %q", agentkit.PreviewFeatureRimePrism, req.Feature)
	}
}

func TestPreviewStopperTreatsNotFoundAsStopped(t *testing.T) {
	httpClient := &recordingHTTPClient{status: http.StatusNotFound, response: `{"reason":"NotFound"}`}
	stopper := previewStopper{client: newTestClient(httpClient)}
	if err := stopper.StopAgent(context.Background(), "gone"); err != nil {
		t.Fatalf("expected 404 to be treated as stopped, got %v", err)
	}
}
