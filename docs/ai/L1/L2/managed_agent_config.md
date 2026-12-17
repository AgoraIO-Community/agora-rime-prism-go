> **When to Read This:** Load this document when you are changing the agent's prompt, voice, session options, direct audio, or the Rime Prism MLLM and preview routing on the Go side.

# Agent Config (Rime Prism MLLM)

## Where It Lives

All agent configuration is in `server/agent.go`. The browser sends `{ channelName, rtcUid, userUid }` to `POST /startAgent`, which calls `agentService.start(...)`. That function builds an SDK-driven agent and starts a session.

## The Agent Builder Chain

`agentkit.NewAgent` takes the `AgoraClient` and functional options. `AdvancedFeatures`, `Parameters` and direct audio are options on the agent, not on the session. The agent is a single speech-to-speech MLLM; there are no STT, LLM, or TTS settings.

```go
agent := agentkit.NewAgent(
    s.sessionClient,
    agentkit.WithAdvancedFeatures(&agentkit.AdvancedFeatures{
        EnableRtm: &enableRTM, // true
    }),
    agentkit.WithParameters(&agentkit.SessionParams{
        DataChannel:        &dataChannel,        // "rtm"
        EnableErrorMessage: &enableErrorMessage, // true
        EnableMetrics:      &enableMetrics,      // true
    }),
    agentkit.WithMllmDirectAudio(true), // parameters.mllm_direct_audio: true
).WithMllm(vendors.NewRimePrism(vendors.RimePrismOptions{
    APIKey:          s.rimeAPIKey, // RIME_API_KEY
    Voice:           s.rimeVoice,  // RIME_VOICE, default vendors.RimePrismDefaultVoice ("aurora")
    Instructions:    adaPrompt,
    GreetingMessage: s.greeting,
}))
```

`RimePrism` sends `vendor: rime`, defaults the URL to `wss://prism.api.rime.ai/v1/realtime` and `turn_detection` to `{mode: server_vad}`, and sends the voice as `params.voice`. `Instructions` becomes the first `mllm.messages` entry with role `system`. The SDK sends every `vendor: rime` MLLM to Agora's preview endpoint (`https://us-west-1-preview.ai.agora.io/...`) with the `agora-feature` header set to `agentkit.PreviewFeatureRimePrism`; the URL plays no part in routing. Rime TTS (`tts.vendor: rime`) is a different integration and stays on production. This support ships in `agora-agents-go/v2` v2.21.0, which `server/go.mod` requires (through a local `replace` until v2.21.0 is published).

### Direct audio

`agentkit.WithMllmDirectAudio(true)` sets `parameters.mllm_direct_audio: true`, so the caller's audio goes straight to Prism instead of through Agora's audio pipeline. In our tests this cut about 250 to 300 ms between the end of the caller's speech and the agent's first audio. It requires `turn_detection.mode` `server_vad`, mono audio, SAL (selective attention locking) off and no SIP or telephony. It is fixed when the agent starts; an update call cannot change it. The SDK never sets it on its own.

## Session Options

`CreateSession` takes the session options struct. `session.Start(ctx)` is called separately and returns the `agentID`.

```go
session := agent.CreateSession(agentkit.CreateSessionOptions{
    Channel:         channelName,
    AgentUID:        strconv.Itoa(agentUID),
    RemoteUIDs:      []string{strconv.Itoa(userUID)},
    EnableStringUID: &enableStringUID,  // false
    IdleTimeout:     &idleTimeout,      // 30
    ExpiresIn:       expiresIn,
})

agentID, err := session.Start(ctx)
```

| Option            | Effect                                                                      |
| ----------------- | --------------------------------------------------------------------------- |
| `Channel`         | The RTC channel the agent joins.                                            |
| `AgentUID`        | UID the agent occupies; the backend returns this as `agent_uid` for the web client. |
| `RemoteUIDs`      | Restricts the agent to the requester's UID; prevents cross-channel sniping. |
| `EnableStringUID` | `false` keeps UIDs numeric for both RTC and RTM.                            |
| `IdleTimeout`     | Seconds the agent stays after the caller leaves the channel.                |
| `ExpiresIn`       | Hard ceiling on session length, mirrors the 1-hour token.                   |

`DataChannel`, `EnableRtm`, and `EnableErrorMessage` are **not** session options — they live on the agent via `agentkit.WithAdvancedFeatures` and `agentkit.WithParameters`.

## Editing Each Surface

### Change the prompt

Edit the `adaPrompt` string constant at the top of `agent.go`; it is sent as the MLLM system message. It follows Rime's [Prism prompting guide](https://docs.rime.ai/docs/prism/prompting): speech rules come first, behaviour is described rather than quoted (Prism tends to repeat quoted phrases), Ada does not re-introduce herself or repeat earlier answers, and she explains what she is only if asked, once. Prism has no tools, internet access or live data, so the prompt tells Ada to decline lookups (weather, news, prices, today's date) and offer to talk about Agora voice agents. Keep that if you change the persona.

### Change the greeting

Change `defaultGreeting` in `server/agent.go`.

### Change the voice

Set `RIME_VOICE` in `server/.env`. Leave it unset to use `vendors.RimePrismDefaultVoice` (`aurora`).

### Turn detection and direct audio

Keep `turn_detection` on the SDK default (`server_vad`) while direct audio is on. Server VAD ends the caller's turn at short pauses. If you add SAL or a SIP leg, remove `agentkit.WithMllmDirectAudio(true)`.

### Session-Level Tuning

- Lower `IdleTimeout` (e.g. 15) for short demos. It is a pointer field (`&idleTimeout`).
- `DataChannel`, `EnableErrorMessage`, and `EnableMetrics` are set via `agentkit.WithParameters(&agentkit.SessionParams{...})` on the agent, not in `CreateSessionOptions`.
- Switch `DataChannel` to `"sct"` only if you are not relying on RTM transcripts or the current RTM event handlers.

## Response Contract

`startAgent` returns:

```json
{
  "code": 0,
  "msg": "success",
  "data": {
    "agent_id": "string",
    "channel_name": "string",
    "status": "started"
  }
}
```

The client stores `agent_id` in `agoraData` and later passes it to `/api/stopAgent`.

Stop is best-effort from the browser perspective: `LandingPage` catches and logs stop failures. On the server, `agentService.stop` tries `session.Stop(ctx)` on the in-memory session first (mutex-protected), then falls back to `previewStopper`, which calls `Agents.Stop` with `PreviewRequestOptions(agentkit.PreviewFeatureRimePrism)` and a ConvoAI token (`AgoraClient.StopAgent` is production-only and cannot stop preview agents). A 404 is treated as already stopped.

## Verification

`server/main_test.go` exercises:

- `newAgentService` env requirement (error when `AGORA_APP_ID` or `AGORA_APP_CERTIFICATE` is missing).
- `generateConfig` UID generation behavior.
- `start` / `stop` validation behavior.

`server/agent_test.go` uses a recording HTTP client to assert:

- `RIME_API_KEY` is required and `RIME_VOICE` defaults to `aurora`.
- The start goes to the preview base URL with `agora-feature` set to `agentkit.PreviewFeatureRimePrism`.
- The `mllm` body: `vendor: rime`, the Prism URL, `api_key`, `params.voice`, `turn_detection.mode: server_vad`, one system message, the greeting; no `asr`, `llm` or `tts` block; `advanced_features.enable_mllm` and `enable_rtm`; `parameters.mllm_direct_audio: true`.
- `previewStopper` stops through the preview endpoint with the same header and treats 404 as stopped.

`TestDryRunStartBody` prints the full resolved request without calling Agora:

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
| Agent state stuck in `IDLE`                          | `EnableRtm` is `false` in `WithAdvancedFeatures`, or RTM subscribed before login. |
| Metrics events missing                               | `EnableMetrics` is not true, `DataChannel` is not `"rtm"`, or the service did not emit metrics. |
| Build fails: `undefined: vendors.NewRimePrism` or `unknown field` | SDK older than v2.21.0, or the local `replace` path is missing; check `server/go.mod`. |

## See Also

- [Back to Architecture](../02_architecture.md)
- [Back to Workflows](../05_workflows.md)
- [Session Lifecycle](session_lifecycle.md)
