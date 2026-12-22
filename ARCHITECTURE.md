# Agora Conversational AI Demo — Architecture

The UI stays the same across environments. Next owns the browser-facing `/api/*` paths as rewrites; the Go service owns the backend handlers.

## Local Go-Backed Development

```text
Browser
  ↓
Next.js app on :3000
  ↓
/api/* rewrites through AGENT_BACKEND_URL
  ↓
Gin service on :8000
  ↓
Agora Cloud Services
```

- `client` owns the browser UI and the web-facing routes
- `server` owns token generation and agent lifecycle for local development
- `make dev` starts both services together

## Deployed Rewrite Mode

```text
Browser
  ↓
Next.js app
  ↓
/api/* rewrites through AGENT_BACKEND_URL
  ↓
Reachable Gin service
  ↓
Agora Cloud Services
```

- `client` handles the UI and the rewrite facade
- `server` remains required unless the architecture intentionally adds Next route handlers
- `AGENT_BACKEND_URL` must point to the deployed Go service

## Shared Flow

1. `GET /api/get_config` returns app ID, token, channel, user UID, and agent UID.
2. `POST /api/startAgent` starts an ephemeral Rime Prism session (`POST /v1/projects/{appid}/sessions/ephemeral`; `pipeline.mode: realtime` with a single `mllm` block, no STT/LLM/TTS stages) scoped to the requesting user. `vendors.NewRimePrism` sends `vendor: rime`, the Prism URL, the Rime key as `credential: {mode: byok, fields: {api_key}}` and `params.voice`; the SDK default `pipeline.turn_detection` is `{type: server_vad}`. The Ada prompt and greeting are set on the agent (`agentkit.WithInstructions`, `agentkit.WithGreeting`). Rime Prism is an Early Access provider, so the SDK adds the `agora-feature: avatar-actions` header to the start request. The response's `agent_id` is the v3 session ID.
3. The agent joins RTC, publishes audio, and emits transcript, state, metric (`ttfb`, module `mllm`) and error events over RTM.
4. `POST /api/stopAgent` stops the in-memory session or falls back to stop by session ID with `client.Sessions.Stop` (`POST /v1/projects/{appid}/sessions/{id}:stop`, no feature header). `404 TaskNotFound` and `409 TaskNotRunning`/`TaskConflict` count as already stopped.

## API Contract

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/get_config` | GET | Generate RTC + RTM config |
| `/startAgent` | POST | Start an agent session |
| `/stopAgent` | POST | Stop an agent session |

The frontend always calls `/api/*`. `client/next.config.ts` rewrites those paths to `AGENT_BACKEND_URL`; no `client/app/api/**/route.ts` handlers exist in this repo.

## Authentication

The Go backend uses app credentials mode with the official Agora Agent Server SDK for Go. `/get_config` issues an RTC + RTM client token with `agentkit.GenerateClientToken` from `AGORA_APP_ID` and `AGORA_APP_CERTIFICATE`; that token cannot call the REST API. REST auth is handled by the SDK. The Rime credential (`RIME_API_KEY`, plus optional `RIME_VOICE`) is read by the Go backend only and sent in the `mllm` block. The SDK (`agora-agents-go/v3` v3.0.0) adds the Early Access `agora-feature: avatar-actions` header to the start request automatically.

## References

- [docs/ai/L1/02_architecture.md](./docs/ai/L1/02_architecture.md) — detailed client ↔ server flow
- [docs/ai/L1/03_code_map.md](./docs/ai/L1/03_code_map.md) — where code lives under `client/` and `server/`
- [README.md](./README.md)
