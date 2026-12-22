---
recipe_version: 0.1.0
recipe_status: experimental
recipe_slug: agora-rime-prism-go
recipe_name: Agora Rime Prism (Go)
extension_points:
  - id: agent.rime-prism
    name: Rime Prism session (voice, prompt, greeting, session options)
  - id: api.routes
    name: Go backend routes exposed through Next rewrites
  - id: ui.conversation
    name: pre-call openers, conversation, transcript, TTFB metric, and microphone UI
  - id: verification.contracts
    name: API, proxy, local Go, backend, and client unit verification harnesses
invariants:
  - id: api.browser-paths
    summary: browser code calls /api/* and never the Go backend URL directly
  - id: routing.rewrite-only
    summary: Next rewrites proxy /api/* to Go; no client/app/api route handlers exist
  - id: secrets.server-only
    summary: AGORA_APP_CERTIFICATE and RIME_API_KEY stay on the Go server
  - id: uid.concrete-rtm
    summary: RTM login and renewal use concrete non-zero UIDs
  - id: agent.rime-eap-session
    summary: each start is an ephemeral v3 session; the SDK adds the agora-feature avatar-actions header to the start request, and stop-by-ID uses client.Sessions.Stop with no feature header
  - id: agent.standard-audio
    summary: the v3 API has no mllm_direct_audio field, so this version uses the standard audio path; the v2 branch keeps direct audio
  - id: metrics.ttfb-not-latency
    summary: the mllm ttfb metric is labelled TTFB with a tooltip and is never presented as end-to-end latency
  - id: audio.mute-sends-silence
    summary: muting sends silence before releasing the mic so Prism's server VAD hears the end of the user's turn
stable_contracts:
  - id: env.required
    summary: AGORA_APP_ID, AGORA_APP_CERTIFICATE and RIME_API_KEY are required by the Go server; RIME_VOICE (default aurora) and PORT are optional
  - id: api.config
    summary: GET /api/get_config returns app_id, token, uid, channel_name, and agent_uid
  - id: api.lifecycle
    summary: POST /api/startAgent starts a session and returns its v3 session ID as agent_id; POST /api/stopAgent stops it by agentId
  - id: verification.make
    summary: root Make targets are the canonical setup, dev, build, test, and verification interface
---

# Build a Rime Prism voice agent with Agora (Go)

## Goal

Add a voice agent powered by Rime Prism to a Go application. Prism is a speech-to-speech model from Rime: it hears the caller and speaks the reply, with no separate STT, LLM or TTS stage, so Agora's Conversational AI Engine runs it as a single `mllm` stage in a `realtime` pipeline. A Go backend issues Agora tokens and starts the agent in an Agora channel through the Agora Go Agent SDK. A browser client joins the same channel over RTC, publishes the microphone, and receives transcripts, agent state and metrics over RTM.

This repo is a complete working example: a Gin backend plus a Next.js client. The agent is Ada, an agentic developer advocate from Agora. Rime Prism is an Early Access (EAP) provider: each start is an ephemeral session, and the SDK adds the `agora-feature: avatar-actions` header for you. The `v2` branch keeps the SDK v2 version of this recipe.

## Stack and prerequisites

- Go 1.23 or newer (`server/go.mod` declares `go 1.23.0`).
- Node.js 22 or newer and pnpm for the example client (`packageManager` is `pnpm@10.23.0`). GNU Make.
- Go SDK: `github.com/AgoraIO/agora-agents-go/v3` v3.0.0. Install it in your own app:

  ```bash
  go get github.com/AgoraIO/agora-agents-go/v3@v3.0.0
  ```

- An Agora project with an App ID, an App Certificate and Conversational AI enabled ([Agora Console](https://console.agora.io/)).
- A Rime API key. One key allows one concurrent session.

## Quick start

Run the example:

```bash
agora init my-rime-agent --recipe agora-rime-prism-go
cd my-rime-agent
# add RIME_API_KEY to server/.env
make setup
make dev
```

`agora init` writes `server/.env` with the Agora App ID and certificate. Without `agora init`, clone `https://github.com/AgoraIO-Community/agora-rime-prism-go`, `cp server/.env.example server/.env`, then run `agora project env write server/.env` (or `agora quickstart env write .`) and fill in `RIME_API_KEY`.

| Variable | Required | Description |
| -------- | -------- | ----------- |
| `AGORA_APP_ID` | yes | Agora App ID. |
| `AGORA_APP_CERTIFICATE` | yes | Agora App Certificate. Server-side only. |
| `RIME_API_KEY` | yes | Rime API key. Server-side only. |
| `RIME_VOICE` | no | Rime Prism voice, sent as `mllm.params.voice`. Defaults to `aurora` (`vendors.RimePrismDefaultVoice`). |
| `PORT` | no | Go backend port. Defaults to `8000`. |

The client needs `AGENT_BACKEND_URL` so Next can rewrite `/api/*` to Go; `make dev` sets it to `http://localhost:8000`. Open `http://localhost:3000` and start a conversation.

## Architecture

- [`server/main.go`](../../server/main.go): Gin routes `GET /get_config`, `POST /startAgent`, `POST /stopAgent`, CORS, `.env` loading, and the `500` responses when configuration is missing.
- [`server/agent.go`](../../server/agent.go): token generation, validation, the Ada prompt, the Rime Prism agent, session start and stop, and the stop-by-session-ID fallback.
- [`client/next.config.ts`](../../client/next.config.ts): rewrites `/api/*` to `AGENT_BACKEND_URL`.
- [`client/src/services/api.ts`](../../client/src/services/api.ts): browser calls to `/api/*`.
- [`client/src/components/LandingPage.tsx`](../../client/src/components/LandingPage.tsx): bootstrap, RTM login and token renewal.
- [`client/src/components/ConversationComponent.tsx`](../../client/src/components/ConversationComponent.tsx): RTC join, `AgoraVoiceAI`, transcript, metrics and microphone.
- [`client/src/components/QuickstartPreCallCard.tsx`](../../client/src/components/QuickstartPreCallCard.tsx): pre-call card with the **Try saying** openers.
- [`client/src/lib/metric-labels.ts`](../../client/src/lib/metric-labels.ts): the `TTFB` label and tooltip, with unit tests.

Flow:

1. The browser calls `GET /api/get_config`. Go returns `app_id`, a token, the user `uid`, a channel name and an `agent_uid`.
2. The browser calls `POST /api/startAgent` and, at the same time, logs in to RTM with the same token and user UID and subscribes to the channel. Go builds the Rime Prism agent and starts an ephemeral session (`POST /v1/projects/{appid}/sessions/ephemeral`) with the `agora-feature: avatar-actions` header.
3. The conversation view joins RTC with the same token and publishes the microphone.
4. The agent joins the channel. Transcripts, agent state, metrics and errors reach the browser over RTM.
5. On hangup the browser calls `POST /api/stopAgent` with the `agentId`.

## How the agent is configured

### Generate RTC + RTM tokens

One client token from `GenerateClientToken` carries both RTC and RTM privileges; it cannot call the Conversational AI REST API. The UID must be concrete and non-zero, because RTM login is bound to it ([`server/agent.go`](../../server/agent.go)):

```go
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
```

Create the SDK client once at startup:

```go
// Area is optional. The default uses the global host, https://agents.api.agora.io.
agoraClient := agentkit.NewAgoraClient(agentkit.AgoraClientOptions{
	AppID:          appID,
	AppCertificate: certificate,
})
```

### Read the Rime settings

`newAgentService` reads `RIME_API_KEY` (required) and `RIME_VOICE` (empty falls back to `vendors.RimePrismDefaultVoice`, `aurora`). If the key is missing it returns `RIME_API_KEY is required: add your Rime API key to server/.env`. `main.go` logs that as a configuration error, keeps the server running, and answers every route with `500` and `{"detail": "Service not configured: ..."}` so the browser shows the cause.

### Build and start the agent

`agent()` builds the speech-to-speech agent. The prompt and greeting live on the agent, not on the vendor options:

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

`start` validates the request, then creates and starts an ephemeral session:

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

Keep the returned session ID; `/startAgent` returns it as `agent_id` and the client needs it to stop the session. This repo also keeps the `session` in memory, keyed by that ID.

The resolved `agent` block of `POST /v1/projects/{appid}/sessions/ephemeral`:

```json
{
  "instructions": "<adaPrompt>",
  "greeting": { "mode": "text", "text": "Hi there! I'm Ada from Agora. What would you like to know about building voice agents?" },
  "pipeline": {
    "mode": "realtime",
    "mllm": {
      "vendor": "rime",
      "url": "wss://prism.api.rime.ai/v1/realtime",
      "credential": { "mode": "byok", "fields": { "api_key": "<RIME_API_KEY>" } },
      "params": { "voice": "aurora" }
    },
    "turn_detection": { "type": "server_vad" }
  }
}
```

The same request carries `lifecycle: { idle_timeout_ms: 30000, max_duration_ms: 3600000 }` and `transport: { type: rtc, channel, uid (agent UID), subscribe_uids: [user UID], audio_scenario: chorus, token }`.

Print the whole request, including the ephemeral session path and the `agora-feature` header, without calling Agora (the SDK sends to a local stub): `cd server && go test -run TestDryRunStartBody -v .`

### What the SDK does for you

- It sends `vendor: rime` with the Prism URL `wss://prism.api.rime.ai/v1/realtime`. You do not set it.
- It defaults `pipeline.turn_detection` to `{type: server_vad}`.
- `APIKey` is sent as `mllm.credential: {mode: byok, fields: {api_key}}` and `Voice` as `mllm.params.voice`. `WithInstructions` sets `agent.instructions`, and `WithGreeting` sets the greeting spoken when the agent joins.
- It detects Rime Prism as an Early Access provider, runs it as an ephemeral session and adds the `agora-feature: avatar-actions` header to the start request. No headers or extra code are needed. EAP providers run as ephemeral sessions only; the SDK rejects saving them as reusable agents. Rime TTS (`tts.vendor: rime`) in a cascaded pipeline is unrelated.
- It converts `IdleTimeout` and `MaxDuration` (seconds) to `lifecycle.idle_timeout_ms` and `lifecycle.max_duration_ms`, and `AudioScenario` to `transport.audio_scenario`.

### Direct audio

The SDK v2 version of this recipe sent `parameters.mllm_direct_audio: true`, which streams the caller's audio straight to Prism. The v3 API has no field for it yet, so this version uses the standard audio path. The `v2` branch keeps direct audio.

### Turn-taking and the prompt

Prism's server VAD ends the caller's turn at short pauses, so a long mid-sentence pause can make it answer early. Short backchannels such as "mm-hm" don't cut its reply; a clear interruption such as "wait, stop" does. The prompt asks Ada to keep replies short when the caller sounds unfinished.

Prism has no tools, internet access or live data. The prompt says so and tells Ada to decline lookups (weather, news, prices, today's date) and offer to talk about Agora voice agents instead. The pre-call card suggests voice-agent questions: "How does an Agora voice agent work?", "What's the difference between speech-to-speech and a cascading pipeline?", "Which vendors can I use?".

### Prompting Prism

The prompt follows Rime's [Prism prompting guide](https://docs.rime.ai/docs/prism/prompting):

- **Speech rules come first.** Everything Ada says is heard, not read, so the prompt opens with how to speak: plain conversational sentences, no markdown, lists or symbols, and short replies.
- **Describe behaviour instead of quoting phrases.** Prism tends to repeat phrases that appear in quotes in its instructions, so the prompt says what Ada should do rather than giving her lines to say.
- **Keep the conversation moving.** Ada does not re-introduce herself or repeat earlier answers, and answers briefly when the caller only reacts. Whenever the caller asks who she is, how she works or how the demo is built, she explains the setup (Rime's Prism speech-to-speech model, the Agora Agents SDK server, the Agora channel and RTM transcripts), without volunteering it otherwise. She has no tools or live data, and the prompt says so.

The prompt is where you change the persona: edit `adaPrompt` and `defaultGreeting` in [`server/agent.go`](../../server/agent.go). Keep the speech rules at the top, and describe any new behaviour rather than quoting lines for Ada to say.

### Transcripts and metrics

Caller transcripts arrive once per completed turn. Agent transcripts stream per sentence. The client uses `AgoraVoiceAI.init({ rtcEngine, rtmEngine, renderMode: TranscriptHelperMode.TEXT })` from `agora-agent-client-toolkit`, then listens for `TRANSCRIPT_UPDATED`, `AGENT_STATE_CHANGED`, `AGENT_METRICS`, `MESSAGE_ERROR` and `AGENT_ERROR`, and calls `ai.subscribeMessage(channel)`. Map speakers by the actual UIDs, not heuristics.

The agent publishes a `ttfb` metric (module `mllm`). It is measured inside the agent, so it is not end-to-end latency and can read a few milliseconds. The client shows it as `TTFB <n>ms` on the **Rime Prism** pipeline badge, with a tooltip that says what it measures (`describeMetric` in `client/src/lib/metric-labels.ts`).

### Stop by session ID

`session.Stop` is tried first. If the in-memory session is gone, for example after a restart, stop by session ID with `client.Sessions.Stop` (`POST /v1/projects/{appid}/sessions/{id}:stop`). No feature header is needed after start:

```go
func (s v3SessionStopper) Stop(ctx context.Context, sessionID string) error {
	_, err := s.client.Sessions.Stop(ctx, sessionID)
	if sessionAlreadyStopped(err) {
		return nil
	}
	return err
}
```

`sessionAlreadyStopped` treats `404 TaskNotFound` and `409 TaskNotRunning` or `TaskConflict` as already stopped, on both the handle and the by-ID path.

### Client side

1. Fetch `/api/get_config`.
2. Call `/api/startAgent` and, in parallel, create `new AgoraRTM.RTM(appId, uid)`, `login({ token })`, wait for the connection and `subscribe(channel)`.
3. Create the RTC client (`mode: "rtc"`), join with the token, channel and `uid`, and publish the microphone track. Mute by sending silence first, then releasing the mic (see Gotchas).
4. Initialize `AgoraVoiceAI` with the RTC and RTM clients and subscribe to the channel.
5. Renew both tokens on `token-privilege-will-expire` with separate RTC and RTM token requests.
6. On hangup, unsubscribe from `AgoraVoiceAI`, leave the channel, and call `/api/stopAgent` with the `agentId`.

## API contract

The browser calls these through Next at `/api/*`. Go serves them without the `/api` prefix.

| Endpoint | Request | Response |
| -------- | ------- | -------- |
| `GET /api/get_config?channel=&uid=` | Both optional. A missing channel gets a generated name; a `uid` of 0 or less gets a random UID. | `{ code, msg, data: { app_id, token, uid, channel_name, agent_uid } }` |
| `POST /api/startAgent` | `{ channelName, rtcUid, userUid }` | `{ code, msg, data: { agent_id, channel_name, status } }` |
| `POST /api/stopAgent` | `{ agentId }` | `{ code, msg }` |

Validation errors return 400 with `{ "detail": "..." }` (empty `channelName`, `rtcUid` or `userUid` at 0 or less, empty `agentId`, a channel over 64 bytes, or a UID over 2147483647, on both `get_config` and `startAgent`). If the server is missing configuration, every route returns 500 with `Service not configured: <error>`. Other start or stop failures return 500 with the error, for example `start agent: ...`.

## Customize

| Change | Where |
| ------ | ----- |
| Voice | `RIME_VOICE` in `server/.env`. |
| Persona and greeting | `adaPrompt` and `defaultGreeting` in `server/agent.go`. Follow [Prompting Prism](#prompting-prism) and keep the "no tools or live data" guidance. |
| Pre-call openers | `OPENERS` in `client/src/components/QuickstartPreCallCard.tsx`. |
| Idle timeout, max duration, audio scenario | `CreateSessionOptions` in `server/agent.go`. |
| Metric labels | `client/src/lib/metric-labels.ts` and its test. |
| Request or response fields | `server/main.go`, `client/src/services/api.ts` and `client/scripts/verify-api-contracts.ts`. Change all three together. |
| UI | `client/src/components/`, `client/src/lib/conversation.ts`, `client/src/types/conversation.ts`. |

Update `server/agent_test.go` and `server/main_test.go` when you change validation or the agent options.

## Verify

```bash
make fmt
make test              # Go tests and client unit tests
make typecheck-web     # tsc and Biome
make build-backend
make verify-web        # doctor, client tests, API contract checks, Next build
cd server && go test -run TestDryRunStartBody -v .   # print the resolved start request
```

These need no live credentials. For a live check, put real values in `server/.env`, run `make dev`, open the client, allow the microphone and speak. Ada greets you in the chosen voice, the transcript shows your turns and her replies, the pipeline badge shows `TTFB`, and ending the call stops the agent.

## Gotchas

- Keep the Prism URL and `turn_detection` on the SDK defaults. The SDK adds the `agora-feature: avatar-actions` header to the start request; a `400` or `403` on start points at the project not being entitled to that Early Access feature.
- Stop-by-ID uses `client.Sessions.Stop` with no feature header. `/startAgent`'s `agent_id` is the v3 session ID.
- One Rime API key allows one concurrent session. A second start fails (Agora answers with HTTP 429, which this backend returns as `500 start agent: ...`) or the agent fails to join. Stop the other session, or wait about 30 s for it to time out, and retry.
- No direct audio: the v3 API has no `mllm_direct_audio` field yet, so this version uses the standard audio path. Use the `v2` branch if you need direct audio.
- The `ttfb` metric is not latency. Keep the `TTFB` label and tooltip.
- Prism has no tools or live data. A refusal to give the weather or the news is expected.
- Keep `AGORA_APP_CERTIFICATE` and `RIME_API_KEY` on the server. Never put them in `client/` or `NEXT_PUBLIC_*` variables.
- Tokens: the user UID must be non-zero for RTM. Tokens last one hour in this repo; renew RTC and RTM before expiry.
- The idle timeout is 30 seconds here (`IdleTimeout` in `CreateSessionOptions`, sent as `lifecycle.idle_timeout_ms` 30000): the agent leaves 30 seconds after the caller leaves the channel, so an abandoned call ends on its own. Raise it if callers reconnect slowly.
- There is no STT, LLM or TTS configuration. Do not add one next to the MLLM.
- Do not add `client/app/api/**/route.ts`. Route handlers shadow the rewrites and `make verify` fails.
- `AGENT_BACKEND_URL` must be set for the client, or every `/api/*` call returns 404.
- CORS allows all origins in this demo. Restrict it before exposing the Go service publicly.
- Prism's server VAD ends the user's turn when it hears a pause, so a mute control must not stop or unpublish the mic track immediately. Send silence first (`track.setVolume(0)` for about 1.5 s), then call `track.setEnabled(false)` to release the device. Otherwise the user's turn never ends if they mute mid-sentence, because the VAD never hears the silence. Clear the pending release timer on unmute and on unmount. Do not unpublish to mute. See `client/src/components/ConversationComponent.tsx`:

```ts
const MUTE_RELEASE_DELAY_MS = 1500

// mute
track.setVolume(0) // still published, so silence is sent
muteReleaseTimer.current = setTimeout(() => {
  muteReleaseTimer.current = null
  track.setEnabled(false).catch((error) => {
    console.error('Failed to release microphone:', error)
  })
}, MUTE_RELEASE_DELAY_MS)

// unmute (also clear any pending release timer first)
await track.setEnabled(true)
track.setVolume(100)
```

## Related docs

- [L0 repo card](L0_repo_card.md)
- [Setup and commands](L1/01_setup.md)
- [Architecture](L1/02_architecture.md)
- [Code map](L1/03_code_map.md)
- [Conventions](L1/04_conventions.md)
- [Common workflows](L1/05_workflows.md)
- [Interfaces and events](L1/06_interfaces.md)
- [Gotchas](L1/07_gotchas.md)
- [Security](L1/08_security.md)
- [Managed agent config](L1/L2/managed_agent_config.md)
- [Session lifecycle](L1/L2/session_lifecycle.md)
- [Verification scripts](L1/L2/verification_scripts.md)
- [From-scratch bootstrap](L1/L2/from_scratch_bootstrap.md)
