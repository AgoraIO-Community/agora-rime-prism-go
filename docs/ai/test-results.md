# Test results

Verification record, 2026-12-17. Docs were reviewed against the code on the same date.

- Recipe: `agora-rime-prism-go`
- SDK: Go `github.com/AgoraIO/agora-agents-go/v2` v2.21.0 (pre-release local checkout through the `replace` in `server/go.mod`)
- Update, 2026-12-17: the recipe now builds against the published `github.com/AgoraIO/agora-agents-go/v2` v2.21.0; the `replace` directive is gone from `server/go.mod`

## Automated checks

| Command | Result |
| --- | --- |
| `gofmt -l *.go cmd/fake-server/*.go` (in `server/`) | pass: no files to format |
| `go vet ./...` (in `server/`) | pass |
| `go test ./...` (in `server/`) | pass: 19 tests |
| `pnpm test` (in `client/`) | pass: 5 tests in `metric-labels.test.ts` |
| `pnpm typecheck` (in `client/`) | pass |
| `pnpm lint` (Biome, in `client/`) | pass |

`make build-backend`, `make verify-web`, `make verify-local-go` and `make verify-web-proxy` were not recorded in this pass.

`go test -run TestDryRunStartBody -v .` prints the start request: `POST` to the preview base URL (`https://us-west-1-preview.ai.agora.io/...`) with the `agora-feature` header from `agentkit.PreviewFeatureRimePrism`, a single `mllm` block (`vendor: rime`, `url: wss://prism.api.rime.ai/v1/realtime`, `params.voice: aurora`, `turn_detection.mode: server_vad`, the Ada prompt as the only `messages` entry, the greeting) and `parameters.mllm_direct_audio: true`. No `asr`, `llm` or `tts` block is sent.

## Live tests

| Check | Result |
| --- | --- |
| Start a session with a real Rime API key, wait for the agent to reach `RUNNING`, then stop it | pass |
| Talk to Ada with a microphone in the browser (`make dev`), 2026-12-17 | pass |

The microphone test ran with the current prompt, which follows Rime's Prism prompting guide.

## Update, 2026-12-22: Agents SDK v3

The recipe moved to `github.com/AgoraIO/agora-agents-go/v3` v3.0.0. The entries above record the SDK v2 version, which the `v2` branch keeps. In v3 each start is an ephemeral session (`POST /v1/projects/{appid}/sessions/ephemeral`) with the `agora-feature: avatar-actions` header, the request no longer carries `parameters.mllm_direct_audio`, and `server/agent_test.go` asserts the v3 requests against a local Platform API stub.
