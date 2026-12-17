# 06 Interfaces

> Boundary contracts: Gin routes, Next rewrites, environment variables, and agent payload.

## Go Backend Routes

`server/main.go` registers these on a Gin router:

| Path           | Method | Request                                                         | Success (200)                                                                                | Errors                                                  |
| -------------- | ------ | --------------------------------------------------------------- | -------------------------------------------------------------------------------------------- | ------------------------------------------------------- |
| `/get_config`  | GET    | Query: optional `channel`, optional `uid`                       | `{ "code": 0, "msg": "success", "data": { app_id, token, uid, channel_name, agent_uid } }`   | `400` invalid uid; `500` `service == nil`; `toHTTPError` |
| `/startAgent`  | POST   | JSON `{ channelName, rtcUid, userUid }` (`startAgentRequest`)   | `{ "code": 0, "msg": "success", "data": { agent_id, channel_name, status } }`                | `400` invalid JSON or validation error; `500` other service errors |
| `/stopAgent`   | POST   | JSON `{ agentId }` (`stopAgentRequest`)                          | `{ "code": 0, "msg": "success" }`                                                            | `400` invalid JSON or validation error; `500` other service errors |

All routes go through `cors.New(...)` with `AllowAllOrigins: true` and methods `GET`/`POST`/`OPTIONS`.

`generateConfig` treats missing, zero, and negative UIDs as "generate a random user UID" and returns the generated value. This keeps the single RTC+RTM token usable for RTM, where `0` is not a valid login subject.

Error responses use `{ "detail": "..." }`, not the success envelope.

## Next.js Rewrites

`client/next.config.ts` registers these only when `AGENT_BACKEND_URL` is set:

| Source              | Destination                                  |
| ------------------- | -------------------------------------------- |
| `/api/get_config`   | `${AGENT_BACKEND_URL}/get_config`             |
| `/api/startAgent`   | `${AGENT_BACKEND_URL}/startAgent`             |
| `/api/stopAgent`    | `${AGENT_BACKEND_URL}/stopAgent`              |

`verify-api-contracts.ts` asserts that no `client/app/api/**/route.ts` files exist. Adding one would create a competing handler in front of the rewrite — don't.

## Environment Variables

| Scope                | Variable                                  |
| -------------------- | ----------------------------------------- |
| Go server (required) | `AGORA_APP_ID`, `AGORA_APP_CERTIFICATE`, `RIME_API_KEY` |
| Go server (optional) | `RIME_VOICE` (`aurora`), `PORT` (`8000`)  |
| Next build           | `AGENT_BACKEND_URL`                       |
| Browser              | `NEXT_PUBLIC_AGENT_UID` (optional override) |

`AGENT_BACKEND_URL` is a Next **server**-time env var (used inside `next.config.ts`), not a `NEXT_PUBLIC_*` value — do not prefix it.

## Token Shape

`generateConfig` returns:

```json
{
  "app_id": "string",
  "token": "string",                // built by agentkit.GenerateConvoAIToken
  "uid": "string",                  // serialized number
  "channel_name": "string",
  "agent_uid": "string"
}
```

Token expiry is `agentkit.ExpiresInHours(1)`. The same token grants RTC and RTM privileges.

If `RIME_API_KEY` (or an Agora value) is missing, the server still starts and every route returns `500` with `{"detail": "Service not configured: <error>"}`, for example `RIME_API_KEY is required: add your Rime API key to server/.env`.

## Agent Payload (Rime Prism MLLM)

The SDK sends `vendor: rime` and routes every `vendor: rime` MLLM to Agora's preview endpoint with the `agora-feature` header (`agentkit.PreviewFeatureRimePrism`). The Go server does not POST a hand-written JSON payload to Agora — it uses the SDK builder chain in `server/agent.go`:

```go
agent := agentkit.NewAgent(
    /* RTM advanced feature + parameters; prompt and greeting live on the MLLM options */
    agentkit.WithAdvancedFeatures(&agentkit.AdvancedFeatures{
        EnableRtm: &enableRTM,
    }),
    agentkit.WithParameters(&agentkit.SessionParams{
        DataChannel:        &dataChannel,        // "rtm"
        EnableErrorMessage: &enableErrorMessage, // true
        EnableMetrics:      &enableMetrics,      // true
    }),
    agentkit.WithMllmDirectAudio(true), // parameters.mllm_direct_audio: true
).
    WithMllm(vendors.NewRimePrism(vendors.RimePrismOptions{
        APIKey:          rimeAPIKey, // RIME_API_KEY
        Voice:           rimeVoice,  // RIME_VOICE, default vendors.RimePrismDefaultVoice ("aurora")
        Instructions:    adaPrompt, // sent as the first mllm.messages entry (role system)
        GreetingMessage: greeting,
    }))

session := agent.CreateSession(agentkit.CreateSessionOptions{
    Channel:         channelName,
    AgentUID:        strconv.Itoa(agentUID),
    RemoteUIDs:      []string{strconv.Itoa(userUID)},
    EnableStringUID: &enableStringUID,
    IdleTimeout:     &idleTimeout,
    ExpiresIn:       expiresIn,
})
agentID, err := session.Start(ctx)
```

Resolved `properties.mllm` and `properties.parameters` (print the full body with `cd server && go test -run TestDryRunStartBody -v .`):

```json
{
  "mllm": {
    "vendor": "rime",
    "url": "wss://prism.api.rime.ai/v1/realtime",
    "api_key": "...",
    "params": { "voice": "aurora" },
    "turn_detection": { "mode": "server_vad" },
    "messages": [{ "role": "system", "content": "You are Ada, ..." }],
    "greeting_message": "Hi there! I'm Ada from Agora. What would you like to know about building voice agents?"
  },
  "parameters": {
    "data_channel": "rtm",
    "enable_error_message": true,
    "enable_metrics": true,
    "mllm_direct_audio": true
  }
}
```

`url` and `turn_detection` are SDK defaults. No `asr`, `llm` or `tts` block is sent.

## Metrics (Client-Side)

`AGENT_METRICS` events with `type` `mllm` (or `llm`) feed the single **Rime Prism** badge in `QuickstartPipelineMetrics.tsx`. `describeMetric` in `client/src/lib/metric-labels.ts` renders `ttfb` as `TTFB <n>ms` with a tooltip that says it is measured inside the agent and is not end-to-end latency. It can read a few milliseconds. Do not relabel it as latency.

## RTM Event Shapes (Client-Side)

`AgoraVoiceAI` emits these toolkit events:

- `TRANSCRIPT_UPDATED` — `{ uid, text, status, timestamp }[]`
- `AGENT_STATE_CHANGED` — `AgentState`
- `AGENT_METRICS` — `{ type, name, value, timestamp }`
- `MESSAGE_ERROR` — `{ module, code, message, send_ts }`
- `MESSAGE_SAL_STATUS` — `{ status, timestamp }`
- `AGENT_ERROR` — SDK error info

`ConversationComponent.tsx` also attaches a raw RTM `message` listener as a fallback for the same `message.error` / `message.sal_status` JSON payloads.

## Internal Types

| Type                          | Lives in                                       | Notes                                            |
| ----------------------------- | ---------------------------------------------- | ------------------------------------------------ |
| `startAgentRequest`           | `server/main.go`                               | `channelName`, `rtcUid`, `userUid`               |
| `stopAgentRequest`            | `server/main.go`                               | `agentId`                                        |
| `configData`                  | `server/agent.go`                              | snake_case JSON tags                              |
| `startAgentResult`            | `server/agent.go`                              | `agent_id`, `channel_name`, `status`             |
| `AgoraTokenData`              | `client/src/types/conversation.ts`             | Used by `LandingPage` + `ConversationComponent`  |
| `AgoraRenewalTokens`          | `client/src/types/conversation.ts`             | Renewal handler payload                          |
| `ConversationComponentProps`  | `client/src/types/conversation.ts`             | Includes RTM client + data                        |

## Related Deep Dives

- [Managed Agent Config](L2/managed_agent_config.md) — Detailed field reference.
- [Verification Scripts](L2/verification_scripts.md) — How the contracts above are enforced in CI.
