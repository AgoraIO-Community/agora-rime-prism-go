# agora-rime-prism-go

A voice agent on Rime Prism, a speech-to-speech model from Rime, built with the [Agora Go Agent SDK](https://github.com/AgoraIO/agora-agents-go). A Next.js voice client talks to a Go Gin backend that issues Agora tokens and starts the agent with `vendors.NewRimePrism`. Prism hears the caller's audio and speaks its reply directly, so the agent has a single `mllm` stage and no separate speech recognition, LLM or text-to-speech. The agent is Ada, an agentic developer advocate from Agora. The client shows live transcripts, agent state and the agent's `TTFB` metric over RTM.

Rime Prism is an Early Access (EAP) provider. Each start is an ephemeral session, and the SDK adds the `agora-feature: avatar-actions` header to the start request for you, so no extra code or headers are needed.

This version uses Agora Agents SDK v3. The [`v2`](https://github.com/AgoraIO-Community/agora-rime-prism-go/tree/v2) branch keeps the SDK v2 version of this recipe; see [Direct audio](#direct-audio).

## Pipeline

| Stage | Vendor | Configured with | Key needed |
| ----- | ------ | --------------- | ---------- |
| Speech-to-speech (`mllm`) | Rime Prism, voice `aurora` | `vendors.NewRimePrism`, plus `agentkit.WithInstructions` and `agentkit.WithGreeting` on the agent | `RIME_API_KEY` |

## Prerequisites

- Go 1.23+, Node.js 22+, and [pnpm](https://pnpm.io/).
- The [Agora CLI](https://www.npmjs.com/package/agoraio-cli), for the recommended path.
- An Agora project with an App ID, an App Certificate and Conversational AI enabled ([Agora Console](https://console.agora.io/)).
- A Rime API key.
- `github.com/AgoraIO/agora-agents-go/v3` v3.0.0. See [SDK version](#sdk-version).

## Run with the Agora CLI

```bash
curl -fsSL https://raw.githubusercontent.com/AgoraIO/cli/main/install.sh | sh -s -- --add-to-path
agora login
agora init my-rime-agent --recipe agora-rime-prism-go
cd my-rime-agent
```

`agora init` clones this repository and writes `server/.env` with your Agora App ID and certificate. Add the Rime value to `server/.env`:

```bash
RIME_API_KEY=your_rime_api_key
```

Then install dependencies and start both processes:

```bash
make setup
make dev
```

Open [http://localhost:3000](http://localhost:3000) and click **Start Conversation**. Gin listens on `http://localhost:8000`.

## Run from a manual clone

1. `git clone https://github.com/AgoraIO-Community/agora-rime-prism-go` and `cd agora-rime-prism-go`
2. `cp server/.env.example server/.env`
3. `agora project env write server/.env` (run `agora project use <project>` first, or pass `--project <name-or-id>`), or `agora quickstart env write .`
4. Fill in `RIME_API_KEY` in `server/.env`.

Run `cp` first: `agora project env write` on a clone without an env file writes only the two Agora keys and no Rime lines.

Then run `make setup`, `make doctor-local` and `make dev`.

## Environment variables

Set these in `server/.env` (template: [`server/.env.example`](server/.env.example)).

| Variable | Required | Default | Description |
| -------- | :------: | ------- | ----------- |
| `AGORA_APP_ID` | yes | | Agora App ID. |
| `AGORA_APP_CERTIFICATE` | yes | | Agora App Certificate. Server-side only. |
| `RIME_API_KEY` | yes | | Rime API key. Server-side only. |
| `RIME_VOICE` | no | `aurora` | Rime Prism voice, sent as `mllm.params.voice`. The default comes from `vendors.RimePrismDefaultVoice`. |
| `PORT` | no | `8000` | Go backend port. |

If `RIME_API_KEY` is missing, the server still starts, logs `configuration error: RIME_API_KEY is required: add your Rime API key to server/.env`, and every API route returns `500` with that message.

The client needs `AGENT_BACKEND_URL` so Next rewrites `/api/*` to the Go backend. `make dev` sets it to `http://localhost:8000`. For client-only runs, see `client/.env.local.example`.

## How it works

1. The browser calls `/api/get_config`. Next rewrites it to Go, which returns the app ID, channel, user UID, agent UID and a client token from `agentkit.GenerateClientToken`. The token covers RTC and RTM only and cannot call the Conversational AI REST API. A channel over 64 bytes or a UID over 2147483647 returns `400`.
2. The browser calls `/api/startAgent` while it logs in to RTM and subscribes to the channel. The backend builds the agent with `vendors.NewRimePrism`, puts the prompt and greeting on the agent with `agentkit.WithInstructions` and `agentkit.WithGreeting`, and starts an ephemeral session (`POST /v1/projects/{appid}/sessions/ephemeral`). There is no separate STT, LLM or TTS stage. The response's `agent_id` is the v3 session ID.
3. The conversation view joins RTC and publishes the microphone.
4. Transcripts, agent state, metrics and errors reach the browser over RTM.
5. `/api/stopAgent` ends the session through the in-memory session handle. If the handle is gone, for example after a restart, the backend stops the session by ID with `client.Sessions.Stop` (`POST /v1/projects/{appid}/sessions/{id}:stop`); no feature header is needed after start. `404 TaskNotFound` and `409 TaskNotRunning` or `TaskConflict` count as already stopped.

The `agent` block of the start request looks like this:

```json
{
  "instructions": "<Ada prompt>",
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

`url` and `turn_detection` are SDK defaults. The same request sets `lifecycle` (`idle_timeout_ms` 30000, `max_duration_ms` 3600000) and `transport` (`type: rtc`, the channel, the agent UID as `uid`, the user UID in `subscribe_uids`, `audio_scenario: chorus` and a token).

During the call the pipeline badge shows **Rime Prism** with the agent's `TTFB` metric (module `mllm`). The agent measures it internally, so it is not end-to-end latency and can read only a few milliseconds; the tooltip says so. The label and tooltip live in [`client/src/lib/metric-labels.ts`](./client/src/lib/metric-labels.ts).

See [ARCHITECTURE.md](./ARCHITECTURE.md) for the request flow and [docs/ai/RECIPE.md](./docs/ai/RECIPE.md) for a guide to adding a Rime Prism agent to your own Go app.

## Direct audio

The SDK v2 version of this recipe sent `parameters.mllm_direct_audio: true`, which streams the caller's audio straight to Prism instead of through Agora's audio pipeline. The v3 API has no field for it yet, so this version uses the standard audio path. If you need direct audio, use the [`v2`](https://github.com/AgoraIO-Community/agora-rime-prism-go/tree/v2) branch.

## Early Access routing

The SDK detects Rime Prism in the start request, runs it as an ephemeral session and adds the `agora-feature: avatar-actions` header. Early Access providers run as ephemeral sessions only; the SDK rejects saving them as reusable agents. Rime TTS (`tts.vendor: rime`) in a cascaded pipeline is unrelated.

## Turn-taking and what to say

Prism uses server VAD and ends your turn at short pauses, so a long pause mid-sentence can make it answer early. Short backchannels such as "mm-hm" don't cut its reply; a clear interruption such as "wait, stop" does.

Prism has no tools, internet access or live data, so Ada declines lookups such as the weather, news, prices or today's date, and offers to talk about Agora voice agents. The prompt in [`server/agent.go`](./server/agent.go) says so. Try voice-agent questions instead; the pre-call card lists them under **Try saying**:

- "How does an Agora voice agent work?"
- "What's the difference between speech-to-speech and a cascading pipeline?"
- "Which vendors can I use?"

## Prompting Prism

The prompt follows Rime's [Prism prompting guide](https://docs.rime.ai/docs/prism/prompting):

- **Speech rules come first.** Everything Ada says is heard, not read, so the prompt opens with how to speak: plain conversational sentences, no markdown, lists or symbols, and short replies.
- **Describe behaviour instead of quoting phrases.** Prism tends to repeat phrases that appear in quotes in its instructions, so the prompt says what Ada should do rather than giving her lines to say.
- **Keep the conversation moving.** Ada does not re-introduce herself or repeat earlier answers, and answers briefly when the caller only reacts. Whenever the caller asks who she is, how she works or how the demo is built, she explains the setup (Rime's Prism speech-to-speech model, the Agora Agents SDK server, the Agora channel and RTM transcripts), without volunteering it otherwise. She has no tools or live data, and the prompt says so.

The prompt is where you change the persona: edit `adaPrompt` and `defaultGreeting` in [`server/agent.go`](./server/agent.go). Keep the speech rules at the top, and describe any new behaviour rather than quoting lines for Ada to say.

## Muting

Muting sends about 1.5 s of silence before it releases the microphone, so Prism's VAD hears the pause and ends your turn. Stopping the track instantly leaves the turn open, so the agent never answers if you mute mid-sentence. The delay is `MUTE_RELEASE_DELAY_MS` in [`client/src/components/ConversationComponent.tsx`](./client/src/components/ConversationComponent.tsx).

## Verify

```bash
make fmt
make test              # Go tests and client unit tests
make typecheck-web     # tsc and Biome
make build-backend
make verify-web        # doctor, client tests, API contract check, Next build
make verify-local-go   # Next rewrite to a fake Go server
cd server && go test -run TestDryRunStartBody -v .   # print the resolved start request
```

`TestDryRunStartBody` prints the ephemeral session path, the `agora-feature` header and the full start body without calling Agora: the SDK sends to a local stub. The API key in the output is a test value.

## SDK version

`server/go.mod` requires `github.com/AgoraIO/agora-agents-go/v3` v3.0.0. `make setup` downloads it with the other Go modules. To add it to your own app, run `go get github.com/AgoraIO/agora-agents-go/v3@v3.0.0`. The client uses the global host, `https://agents.api.agora.io`, by default. For the SDK v2 version, see the `v2` branch.

## Deploy

Deploy `client/` and `server/` separately. Set `AGENT_BACKEND_URL` in the Next.js deployment to the public Go backend URL, and keep `AGORA_APP_CERTIFICATE` and `RIME_API_KEY` on the server. A `Dockerfile` for the backend is in the repo root; it copies only `server/`.

## Troubleshooting

- **`make doctor-local` fails:** confirm Go 1.23+ and non-empty values for the three required variables in `server/.env`.
- **`500` with `RIME_API_KEY is required`:** add your Rime API key to `server/.env` and restart the backend.
- **A second session fails to start:** a Rime API key allows one concurrent session, so a second start fails (Agora answers the start with HTTP 429, which the backend returns as a `500` starting with `start agent:`) or the agent fails to join. Stop the other session, or wait about 30 s for it to time out, and retry.
- **Agent does not join:** confirm Conversational AI is enabled on the project and the Rime API key is valid.
- **`400` or `403` on start:** the project may not be entitled to the Early Access feature (`avatar-actions`) that Rime Prism needs.
- **Agent answers before you finish:** Prism's server VAD ends your turn at short pauses. Pause less mid-sentence, or keep the pauses short.
- **Agent won't check the weather or the news:** expected. Prism has no tools or live data.
- **Frontend cannot reach the backend:** confirm the Go service is running and `AGENT_BACKEND_URL` points to it.
- **Still stuck:** run `agora project doctor --deep`.

## License

[MIT](./LICENSE)
