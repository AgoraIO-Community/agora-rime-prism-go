> **When to Read This:** Load this document when you are changing the agent's prompt, voice, session options, or the Rime Prism MLLM and its Early Access session on the Go side.

# Agent Config (Rime Prism MLLM)

## Where It Lives

All agent configuration is in `server/agent.go`. The browser sends `{ channelName, rtcUid, userUid }` to `POST /startAgent`, which calls `agentService.start(...)`. That function validates the request, builds the agent with `s.agent()` and starts an ephemeral session.

## The Agent Builder Chain

`agentkit.NewAgent` takes the `AgoraClient` and functional options. The prompt and greeting are options on the agent (`WithInstructions`, `WithGreeting`), not on the vendor. The agent is a single speech-to-speech MLLM in a `pipeline.mode: realtime` pipeline; there are no STT, LLM, or TTS settings.

```go
return agentkit.NewAgent(
	s.sessionClient,
	agentkit.WithInstructions(adaPrompt),
	agentkit.WithGreeting(s.greeting),
).WithMllm(vendors.NewRimePrism(vendors.RimePrismOptions{
	APIKey: s.rimeAPIKey,
	Voice:  s.rimeVoice,
}))
```

`RimePrism` sends `vendor: rime`, defaults the URL to `wss://prism.api.rime.ai/v1/realtime` and `pipeline.turn_detection` to `{type: server_vad}`, sends `APIKey` (`RIME_API_KEY`) as `credential: {mode: byok, fields: {api_key}}` and the voice (`RIME_VOICE`, default `vendors.RimePrismDefaultVoice`, `aurora`) as `params.voice`. `WithInstructions` sets `agent.instructions` and `WithGreeting` sets `agent.greeting`. Rime Prism is an Early Access provider: the SDK runs it as an ephemeral session (`POST /v1/projects/{appid}/sessions/ephemeral`) and adds the `agora-feature: avatar-actions` header to the start request. EAP providers run as ephemeral sessions only; the SDK rejects saving them as reusable agents. Rime TTS (`tts.vendor: rime`) is a different integration. `server/go.mod` requires `agora-agents-go/v3` v3.0.0.

### Direct audio

The SDK v2 version set `parameters.mllm_direct_audio: true`, so the caller's audio went straight to Prism. The v3 API has no field for it yet, so this version uses the standard audio path. The `v2` branch keeps direct audio.

## Session Options

`CreateSession` takes the session options struct. `session.Start(ctx)` is called separately and returns the session ID, which `/startAgent` returns as `agent_id`.

```go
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
```

| Option          | Effect                                                                      |
| --------------- | --------------------------------------------------------------------------- |
| `Channel`       | The RTC channel the agent joins (`transport.channel`, at most 64 bytes).    |
| `AgentUID`      | UID the agent occupies (`transport.uid`); the backend returns this as `agent_uid` for the web client. |
| `RemoteUIDs`    | Restricts the agent to the requester's UID (`transport.subscribe_uids`); prevents cross-channel sniping. |
| `IdleTimeout`   | Seconds the agent stays after the caller leaves the channel (`lifecycle.idle_timeout_ms` 30000). |
| `MaxDuration`   | Hard ceiling on session length in seconds, mirrors the 1-hour token (`lifecycle.max_duration_ms` 3600000). |
| `AudioScenario` | `chorus`, sent as `transport.audio_scenario`.                               |

The SDK sends `transport` as `{type: rtc, channel, uid, subscribe_uids, token}` plus `audio_scenario`. `start` rejects a channel over 64 bytes and UIDs over 2147483647 with `400` before calling Agora.

## Editing Each Surface

### Change the prompt

Edit the `adaPrompt` string constant at the top of `agent.go`; it is passed to `agentkit.WithInstructions` and sent as `agent.instructions`. It follows Rime's [Prism prompting guide](https://docs.rime.ai/docs/prism/prompting): speech rules come first, behaviour is described rather than quoted (Prism tends to repeat quoted phrases), Ada does not re-introduce herself or repeat earlier answers, and she explains what she is only if asked, once. Prism has no tools, internet access or live data, so the prompt tells Ada to decline lookups (weather, news, prices, today's date) and offer to talk about Agora voice agents. Keep that if you change the persona.

### Change the greeting

Change `defaultGreeting` in `server/agent.go`; it is passed to `agentkit.WithGreeting`.

### Change the voice

Set `RIME_VOICE` in `server/.env`. Leave it unset to use `vendors.RimePrismDefaultVoice` (`aurora`).

### Turn detection

Keep `pipeline.turn_detection` on the SDK default (`{type: server_vad}`); Prism needs it. Server VAD ends the caller's turn at short pauses.

### Session-Level Tuning

- Lower `IdleTimeout` (e.g. 15) for short demos. It is a pointer field (`&idleTimeout`).
- Change `MaxDuration` (seconds, pointer field) to raise or lower the hard stop; keep it in line with the one-hour token.

## Response Contract

`startAgent` returns:

```json
{
  "code": 0,
  "msg": "success",
  "data": {
    "agent_id": "string (v3 session ID)",
    "channel_name": "string",
    "status": "started"
  }
}
```

The client stores `agent_id` in `agoraData` and later passes it to `/api/stopAgent`.

Stop is best-effort from the browser perspective: `LandingPage` catches and logs stop failures. On the server, `agentService.stop` tries `session.Stop(ctx)` on the in-memory session first (mutex-protected), then falls back to `v3SessionStopper`, which calls `client.Sessions.Stop` (`POST /v1/projects/{appid}/sessions/{id}:stop`). No feature header is needed after start. `sessionAlreadyStopped` treats `404 TaskNotFound` and `409 TaskNotRunning`/`TaskConflict` as already stopped, on both paths.

## Verification

`server/main_test.go` exercises:

- `newAgentService` env requirement (error when `AGORA_APP_ID` or `AGORA_APP_CERTIFICATE` is missing).
- `generateConfig` UID generation behavior.
- `start` / `stop` validation behavior.

`server/agent_test.go` runs the real SDK against a local Platform API stub (an `httptest` server set through `AGORA_AGENTS_V3_BASE_URL`) to assert:

- `RIME_API_KEY` is required and `RIME_VOICE` defaults to `aurora`.
- The start is `POST .../sessions/ephemeral` with `agora-feature: avatar-actions`.
- The body: `agent.instructions` and `agent.greeting`; `pipeline.mode: realtime` with no `stt`, `llm` or `tts`; `mllm` with `vendor: rime`, the Prism URL, `credential: {mode: byok, fields: {api_key}}` and `params.voice`; `pipeline.turn_detection: {type: server_vad}`; `lifecycle` (30000 / 3600000 ms); `transport` (`rtc`, channel, agent `uid`, `subscribe_uids`, `audio_scenario: chorus`); and no v2-only fields, including `mllm_direct_audio`.
- Stop calls `POST .../sessions/{id}:stop` through the handle, by ID, and for an already stopped session (409 `TaskNotRunning`); `sessionAlreadyStopped` covers 404 and 409 reasons; a 500 stop failure is returned.
- Channel and UID values over the v3 limits return validation errors.

`TestDryRunStartBody` prints the full resolved request (path, `agora-feature` header and body) without calling Agora:

```bash
cd server && go test -run TestDryRunStartBody -v .
```

After editing `agent.go`, run `make fmt && make verify-backend`.

## Failure Modes

| Symptom                                              | Cause                                                                  |
| ---------------------------------------------------- | ---------------------------------------------------------------------- |
| `500 Service not configured: RIME_API_KEY is required: ...` | `RIME_API_KEY` missing in `server/.env` (the Agora values give a similar message). |
| Second start fails (HTTP 429 from Agora, returned as `500 start agent: ...`) or the agent never joins | Another session is using the same Rime API key; Rime allows one concurrent session per key. Stop it or wait about 30 s. |
| Agent joins but never speaks                         | Wrong `RIME_API_KEY`.                                                  |
| Agent answers before the caller finishes             | Server VAD ended the turn at a mid-sentence pause.                     |
| Agent state stuck in `IDLE`                          | RTM subscribed before login.                                           |
| Metrics events missing                               | The service did not emit metrics.                                      |
| `400` or `403` on start                              | The project is not entitled to the Early Access feature (`avatar-actions`). |
| Build fails: `undefined` symbol or `unknown field`   | Code written for SDK v2; this repo requires `agora-agents-go/v3` v3.0.0 (`server/go.mod`). |

## See Also

- [Back to Architecture](../02_architecture.md)
- [Back to Workflows](../05_workflows.md)
- [Session Lifecycle](session_lifecycle.md)
