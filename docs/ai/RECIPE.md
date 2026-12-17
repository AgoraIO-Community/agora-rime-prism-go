---
recipe_version: 0.1.0
recipe_status: experimental
recipe_slug: agora-rime-prism-go
recipe_name: Agora Rime Prism (Go)
extension_points:
  - id: agent.rime-prism
    name: Rime Prism session (voice, prompt, greeting, direct audio)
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
  - id: agent.rime-preview-route
    summary: the SDK routes every vendor rime MLLM to the preview endpoint, and stop-by-ID uses PreviewRequestOptions(agentkit.PreviewFeatureRimePrism)
  - id: agent.direct-audio
    summary: parameters.mllm_direct_audio is true and needs server_vad turn detection, mono audio, SAL off and no SIP; it is fixed at start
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
    summary: POST /api/startAgent starts a session; POST /api/stopAgent stops it by agentId
  - id: verification.make
    summary: root Make targets are the canonical setup, dev, build, test, and verification interface
---

# Build a Rime Prism voice agent with Agora (Go)

## Goal

Add a voice agent powered by Rime Prism to a Go application. Prism is a speech-to-speech model from Rime: it hears the caller and speaks the reply, with no separate STT, LLM or TTS stage, so Agora's Conversational AI Engine runs it as a single `mllm` stage. A Go backend issues Agora tokens and starts the agent in an Agora channel through the Agora Go Agent SDK. A browser client joins the same channel over RTC, publishes the microphone, and receives transcripts, agent state and metrics over RTM.

This repo is a complete working example: a Gin backend plus a Next.js client. The agent is Ada, an agentic developer advocate from Agora. Rime Prism is a preview model; the SDK routes it to Agora's preview endpoint for you.

## Stack and prerequisites

- Go 1.23 or newer (`server/go.mod` declares `go 1.23.0`).
- Node.js 22 or newer and pnpm for the example client (`packageManager` is `pnpm@10.23.0`). GNU Make.
- Go SDK: `github.com/AgoraIO/agora-agents-go/v2` v2.21.0 or newer, the first release with `RimePrism`. Install it in your own app:

  ```bash
  go get github.com/AgoraIO/agora-agents-go/v2@v2.21.0
  ```

  Until v2.21.0 is published, this repo's `server/go.mod` ends with a `replace` directive that points at a local SDK checkout (`../../../../SDK_workspace/previews/rime-prism/agora-agents-go`, relative to `server/`), and the backend builds only where that checkout exists. Point the `replace` at your own checkout, or, once v2.21.0 is published, delete the `replace` directive and run `go mod tidy`.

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
- [`server/agent.go`](../../server/agent.go): token generation, validation, the Ada prompt, the Rime Prism agent, session start and stop, and the preview stop fallback.
- [`client/next.config.ts`](../../client/next.config.ts): rewrites `/api/*` to `AGENT_BACKEND_URL`.
- [`client/src/services/api.ts`](../../client/src/services/api.ts): browser calls to `/api/*`.
- [`client/src/components/LandingPage.tsx`](../../client/src/components/LandingPage.tsx): bootstrap, RTM login and token renewal.
- [`client/src/components/ConversationComponent.tsx`](../../client/src/components/ConversationComponent.tsx): RTC join, `AgoraVoiceAI`, transcript, metrics and microphone.
- [`client/src/components/QuickstartPreCallCard.tsx`](../../client/src/components/QuickstartPreCallCard.tsx): pre-call card with the **Try saying** openers.
- [`client/src/lib/metric-labels.ts`](../../client/src/lib/metric-labels.ts): the `TTFB` label and tooltip, with unit tests.

Flow:

1. The browser calls `GET /api/get_config`. Go returns `app_id`, a token, the user `uid`, a channel name and an `agent_uid`.
2. The browser calls `POST /api/startAgent` and, at the same time, logs in to RTM with the same token and user UID and subscribes to the channel. Go builds the Rime Prism agent with direct audio and starts a session on the preview endpoint.
3. The conversation view joins RTC with the same token and publishes the microphone.
4. The agent joins the channel. Transcripts, agent state, metrics and errors reach the browser over RTM.
5. On hangup the browser calls `POST /api/stopAgent` with the `agentId`.

## How the agent is configured

### Generate RTC + RTM tokens

One token from `GenerateConvoAIToken` carries both RTC and RTM privileges. The UID must be concrete and non-zero, because RTM login is bound to it ([`server/agent.go`](../../server/agent.go)):

```go
expiry, err := agentkit.ExpiresInHours(1)
token, err := agentkit.GenerateConvoAIToken(agentkit.GenerateConvoAITokenOptions{
	AppID:          s.appID,
	AppCertificate: s.certificate,
	ChannelName:    channelName,
	UID:            userUID,
	TokenExpire:    expiry,
})
```

Create the SDK client once at startup:

```go
agoraClient := agentkit.NewAgoraClient(agentkit.AgoraClientOptions{
	Area:           option.AreaUS,
	AppID:          appID,
	AppCertificate: certificate,
})
```

### Read the Rime settings

`newAgentService` reads `RIME_API_KEY` (required) and `RIME_VOICE` (empty falls back to `vendors.RimePrismDefaultVoice`, `aurora`). If the key is missing it returns `RIME_API_KEY is required: add your Rime API key to server/.env`. `main.go` logs that as a configuration error, keeps the server running, and answers every route with `500` and `{"detail": "Service not configured: ..."}` so the browser shows the cause.

### Build and start the agent

```go
agent := agentkit.NewAgent(
	s.sessionClient,
	// RTM delivers transcripts, agent state, metrics and errors to the browser.
	agentkit.WithAdvancedFeatures(&agentkit.AdvancedFeatures{
		EnableRtm: &enableRTM,
	}),
	agentkit.WithParameters(&agentkit.SessionParams{
		DataChannel:        &dataChannel, // "rtm"
		EnableErrorMessage: &enableErrorMessage,
		EnableMetrics:      &enableMetrics,
	}),
	// Send caller audio straight to Prism (parameters.mllm_direct_audio).
	agentkit.WithMllmDirectAudio(true),
).WithMllm(vendors.NewRimePrism(vendors.RimePrismOptions{
	APIKey:          s.rimeAPIKey,
	Voice:           s.rimeVoice, // default "aurora"
	Instructions:    adaPrompt,
	GreetingMessage: s.greeting,
}))

session := agent.CreateSession(agentkit.CreateSessionOptions{
	Channel:         channelName,
	AgentUID:        strconv.Itoa(agentUID),
	RemoteUIDs:      []string{strconv.Itoa(userUID)},
	EnableStringUID: &enableStringUID, // false
	IdleTimeout:     &idleTimeout,     // 30 seconds
	ExpiresIn:       expiresIn,
})
agentID, err := session.Start(ctx)
```

`enableRTM`, `enableErrorMessage` and `enableMetrics` are `true`, and `dataChannel` is `agentkit.ParametersDataChannel("rtm")`. Keep the returned `agentID`; the client needs it to stop the session. This repo also keeps the `session` in memory, keyed by agent ID.

The resolved `properties.mllm` block:

```json
{
  "vendor": "rime",
  "url": "wss://prism.api.rime.ai/v1/realtime",
  "api_key": "<RIME_API_KEY>",
  "params": { "voice": "aurora" },
  "turn_detection": { "mode": "server_vad" },
  "messages": [{ "role": "system", "content": "<adaPrompt>" }],
  "greeting_message": "Hi there! I'm Ada from Agora. What would you like to know about building voice agents?"
}
```

Print the whole request, including the preview URL and header, without calling Agora: `cd server && go test -run TestDryRunStartBody -v .`

### What the SDK does for you

- It sends `vendor: rime` with the Prism URL `wss://prism.api.rime.ai/v1/realtime`. You do not set it.
- It defaults `turn_detection` to `{mode: server_vad}`.
- `Voice` is sent as `mllm.params.voice`. `Instructions` becomes the first `mllm.messages` entry (role `system`), and `GreetingMessage` is spoken when the agent joins.
- It sets `advanced_features.enable_mllm`.
- It routes every `vendor: rime` MLLM, for the whole session lifecycle, to Agora's preview endpoint (`https://us-west-1-preview.ai.agora.io/...`) with the `agora-feature` header (`agentkit.PreviewFeatureRimePrism`). No headers or extra code are needed for start. Rime TTS (`tts.vendor: rime`) is unrelated and stays on production.
- It never sets `mllm_direct_audio` on its own; the recipe asks for it with `agentkit.WithMllmDirectAudio(true)`.

### Direct audio

`parameters.mllm_direct_audio: true` sends the caller's audio straight to Prism instead of through Agora's audio pipeline. In our tests it cut about 250 to 300 ms from the time between the end of the caller's speech and the agent's first audio. It requires `turn_detection.mode` `server_vad`, mono audio, SAL (selective attention locking) off and no SIP or telephony, all of which this session meets. It is fixed when the agent starts; an update call cannot change it.

### Turn-taking and the prompt

Prism's server VAD ends the caller's turn at short pauses, so a long mid-sentence pause can make it answer early. Short backchannels such as "mm-hm" don't cut its reply; a clear interruption such as "wait, stop" does. The prompt asks Ada to keep replies short when the caller sounds unfinished.

Prism has no tools, internet access or live data. The prompt says so and tells Ada to decline lookups (weather, news, prices, today's date) and offer to talk about Agora voice agents instead. The pre-call card suggests voice-agent questions: "How does an Agora voice agent work?", "What's the difference between speech-to-speech and a cascading pipeline?", "Which vendors can I use?".

### Prompting Prism

The prompt follows Rime's [Prism prompting guide](https://docs.rime.ai/docs/prism/prompting):

- **Speech rules come first.** Everything Ada says is heard, not read, so the prompt opens with how to speak: plain conversational sentences, no markdown, lists or symbols, and short replies.
- **Describe behaviour instead of quoting phrases.** Prism tends to repeat phrases that appear in quotes in its instructions, so the prompt says what Ada should do rather than giving her lines to say.
- **Keep the conversation moving.** Ada does not re-introduce herself or repeat earlier answers, and answers briefly when the caller only reacts. Whenever the caller asks who she is, how she works or how the demo is built, she explains the setup (Rime's Prism speech-to-speech model with direct audio, the Agora Agents SDK server, the Agora channel and RTM transcripts), without volunteering it otherwise. She has no tools or live data, and the prompt says so.

The prompt is where you change the persona: edit `adaPrompt` and `defaultGreeting` in [`server/agent.go`](../../server/agent.go). Keep the speech rules at the top, and describe any new behaviour rather than quoting lines for Ada to say.

### Transcripts and metrics

Caller transcripts arrive once per completed turn. Agent transcripts stream per sentence. The client uses `AgoraVoiceAI.init({ rtcEngine, rtmEngine, renderMode: TranscriptHelperMode.TEXT })` from `agora-agent-client-toolkit`, then listens for `TRANSCRIPT_UPDATED`, `AGENT_STATE_CHANGED`, `AGENT_METRICS`, `MESSAGE_ERROR` and `AGENT_ERROR`, and calls `ai.subscribeMessage(channel)`. Map speakers by the actual UIDs, not heuristics.

The agent publishes a `ttfb` metric (module `mllm`). It is measured inside the agent, so it is not end-to-end latency and can read a few milliseconds. The client shows it as `TTFB <n>ms` on the **Rime Prism** pipeline badge, with a tooltip that says what it measures (`describeMetric` in `client/src/lib/metric-labels.ts`).

### Stop by agent ID

`session.Stop` is tried first. If the in-memory session is gone, for example after a restart, stop by ID. `client.StopAgent` targets production only and does not know preview agents, so call `Agents.Stop` with a ConvoAI token and the preview request options:

```go
token, err := agentkit.GenerateConvoAIToken(agentkit.GenerateConvoAITokenOptions{
	AppID:          p.client.AppID(),
	AppCertificate: p.client.AppCertificate(),
	ChannelName:    "stop",
	UID:            0,
})
opts := append([]option.RequestOption{option.WithToken(token)},
	p.client.PreviewRequestOptions(agentkit.PreviewFeatureRimePrism)...)
err = p.client.Agents.Stop(ctx, &Agora.StopAgentsRequest{Appid: p.client.AppID(), AgentID: agentID}, opts...)
var apiErr *core.APIError
if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
	return nil // already stopped
}
```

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

Validation errors return 400 with `{ "detail": "..." }` (empty `channelName`, `rtcUid` or `userUid` at 0 or less, empty `agentId`). If the server is missing configuration, every route returns 500 with `Service not configured: <error>`. Other start or stop failures return 500 with the error, for example `start agent: ...`.

## Customize

| Change | Where |
| ------ | ----- |
| Voice | `RIME_VOICE` in `server/.env`. |
| Persona and greeting | `adaPrompt` and `defaultGreeting` in `server/agent.go`. Follow [Prompting Prism](#prompting-prism) and keep the "no tools or live data" guidance. |
| Pre-call openers | `OPENERS` in `client/src/components/QuickstartPreCallCard.tsx`. |
| Direct audio | `agentkit.WithMllmDirectAudio(true)` in `server/agent.go`. Remove it if you add SAL, SIP or non-mono audio. |
| RTM, metrics, idle timeout, expiry | `WithParameters`, `WithAdvancedFeatures` and `CreateSessionOptions` in `server/agent.go`. |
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

- Keep the Prism URL and `turn_detection` on the SDK defaults. Routing does not depend on the URL: the SDK routes every `vendor: rime` MLLM to Agora's preview endpoint. Preview routing needs SDK v2.21.0 or later.
- Stop-by-ID must use `PreviewRequestOptions(agentkit.PreviewFeatureRimePrism)` plus a ConvoAI token. `AgoraClient.StopAgent` is production-only and cannot find a preview agent.
- One Rime API key allows one concurrent session. A second start fails (Agora answers with HTTP 429, which this backend returns as `500 start agent: ...`) or the agent fails to join. Stop the other session, or wait about 30 s for it to time out, and retry.
- Direct audio is fixed at start and needs `server_vad`, mono audio, SAL off and no SIP.
- The `ttfb` metric is not latency. Keep the `TTFB` label and tooltip.
- Prism has no tools or live data. A refusal to give the weather or the news is expected.
- Keep `AGORA_APP_CERTIFICATE` and `RIME_API_KEY` on the server. Never put them in `client/` or `NEXT_PUBLIC_*` variables.
- Tokens: the user UID must be non-zero for RTM. Tokens last one hour in this repo; renew RTC and RTM before expiry.
- `idle_timeout` is 30 seconds here (`IdleTimeout` in `CreateSessionOptions`): the agent leaves 30 seconds after the caller leaves the channel, so an abandoned call ends on its own. Raise it if callers reconnect slowly.
- There is no STT, LLM or TTS configuration. Do not add one next to the MLLM.
- Do not add `client/app/api/**/route.ts`. Route handlers shadow the rewrites and `make verify` fails.
- `AGENT_BACKEND_URL` must be set for the client, or every `/api/*` call returns 404.
- CORS allows all origins in this demo. Restrict it before exposing the Go service publicly.
- The `Dockerfile` copies only `server/`, so it cannot use the local SDK `replace`. Remove the `replace` from `server/go.mod` (after v2.21.0 is published) before building the image.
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
