# Agora Agent Service

Gin-based Agora Conversational AI backend using the official Go SDK: `github.com/AgoraIO/agora-agents-go/v3`.

## Quick Start

Recommended from the repo root.

Repo setup:

```bash
make setup
```

Setup preserves a configured `server/.env` and copies a legacy `server/.env.local` when needed. The completion message reflects the credential state. Setup and `doctor-local` replace an untouched example file with configured legacy credentials.

Agora credentials (copy the example first so the Rime lines are kept):

```bash
cp server/.env.example server/.env
agora project env write server/.env   # or: agora quickstart env write .
```

Run the app:

```bash
make dev
```

This assumes the Agora CLI is installed and logged in. The command uses the project selected in your Agora CLI context, which is usually your default account project.

`make setup` installs or refreshes both the Go backend dependencies and the frontend workspace dependencies. `make dev` runs the Gin backend and the Next.js frontend together, with the frontend proxying `/api/*` requests to the backend.

If you are not using the Agora CLI, edit `server/.env` and fill in the three required values by hand.

Backend-only workflow from `server/`:

```bash
cp .env.example .env
go mod tidy
gofmt -w *.go cmd/fake-server/*.go
go test ./...
go build -o ./bin/agora-rime-prism-go .
go run .
```

Backend-only Agora CLI env write from `server/`:

```bash
agora quickstart env write ..
```

Required env vars:

- `AGORA_APP_ID`
- `AGORA_APP_CERTIFICATE`
- `RIME_API_KEY`

Optional:

- `RIME_VOICE` (default `aurora`)
- `PORT`

Example:

```bash
AGORA_APP_ID=your_agora_app_id
AGORA_APP_CERTIFICATE=your_agora_app_certificate
RIME_API_KEY=your_rime_api_key
PORT=8000
```

`.env.example` is only the reference template. The recommended setup flow is to let the Agora CLI write the real values into `.env`.

If you still need to authenticate with the CLI:

```bash
agora login
```

To select a specific existing project before writing env values, run this from the repo root:

```bash
agora project use <project-id-or-name>
agora quickstart env write .
```

To create a new project instead of using your default project:

```bash
agora project create my-first-voice-agent --feature rtc --feature convoai
agora project use my-first-voice-agent
agora quickstart env write .
```

## API Endpoints

- `GET /get_config`
- `POST /startAgent`
- `POST /stopAgent`

`/get_config` returns a one-hour RTC + RTM client token from `agentkit.GenerateClientToken`; it cannot call the REST API. A channel over 64 bytes or a UID over 2147483647 returns `400`. `/startAgent` starts an ephemeral session (`POST /v1/projects/{appid}/sessions/ephemeral`) with a single-MLLM `realtime` pipeline on Rime Prism: `vendors.NewRimePrism` sends `vendor: rime`, defaults the URL to `wss://prism.api.rime.ai/v1/realtime` and `pipeline.turn_detection` to `{type: server_vad}`, sends `RIME_API_KEY` as `credential: {mode: byok, fields: {api_key}}` and the voice from `RIME_VOICE` (default `aurora`, `vendors.RimePrismDefaultVoice`) as `params.voice`. The Ada prompt and greeting are set on the agent with `agentkit.WithInstructions` and `agentkit.WithGreeting`. Rime Prism is an Early Access provider, so the SDK adds the `agora-feature: avatar-actions` header to the start request. The response's `agent_id` is the v3 session ID. `/stopAgent` uses the live session when known, otherwise `client.Sessions.Stop` (`POST /v1/projects/{appid}/sessions/{id}:stop`); `404 TaskNotFound` and `409 TaskNotRunning`/`TaskConflict` count as already stopped.

If `RIME_API_KEY` is missing, the server logs `configuration error: RIME_API_KEY is required: add your Rime API key to server/.env` at startup and every route returns `500` with that message.

To print the start request the backend would send, without calling Agora:

```bash
go test -run TestDryRunStartBody -v .
```

### Turn detection and direct audio

Prism's server VAD ends the caller's turn at short pauses. The v2 version also sent `parameters.mllm_direct_audio`; the v3 API has no field for it yet, so this version uses the standard audio path. The `v2` branch keeps direct audio.

### SDK version

`go.mod` requires `github.com/AgoraIO/agora-agents-go/v3` v3.0.0. `go mod download` (or `make setup`) fetches it. The client uses the global host, `https://agents.api.agora.io`, by default.

Manual checks:

```bash
curl 'http://127.0.0.1:8000/get_config?uid=1234&channel=manual-check'
curl -X POST 'http://127.0.0.1:8000/startAgent' \
  -H 'Content-Type: application/json' \
  -d '{"channelName":"manual-check","rtcUid":9999,"userUid":1234}'
curl -X POST 'http://127.0.0.1:8000/stopAgent' \
  -H 'Content-Type: application/json' \
  -d '{"agentId":"fake-agent-9999"}'
```

## Verification

```bash
gofmt -w *.go cmd/fake-server/*.go
go test ./...
go build -o ./bin/agora-rime-prism-go .
make verify-backend
```

From the repo root, the real local smoke check is:

```bash
make doctor-local
make verify-local-go
```

## Repo Fit

- Local full-stack mode: Next rewrites proxy here through `AGENT_BACKEND_URL`
- Deployment mode: deploy this service separately and point the Next app's `AGENT_BACKEND_URL` at it
- This backend uses Gin plus the official Go Agent Server SDK, not a hand-written direct REST client
