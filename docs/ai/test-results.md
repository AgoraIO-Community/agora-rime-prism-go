# Test results

Verification record, 2026-12-17. Docs were reviewed against the code on the same date.

- Recipe: `agora-rime-prism-go`
- SDK: Go `github.com/AgoraIO/agora-agents-go/v2` v2.21.0 (pre-release local checkout through the `replace` in `server/go.mod`)

## Automated checks

| Command | Result |
| --- | --- |
| `go vet ./...` (in `server/`) | pass |
| `go test ./...` (in `server/`) | pass |
| `pnpm test` (in `client/`) | pass: 5 tests in `metric-labels.test.ts` |

Other targets (`make typecheck-web`, `make build-backend`, `make verify-web`, `make verify-local-go`, `make verify-web-proxy`) were not recorded in this pass.

`go test -run TestDryRunStartBody -v .` prints the start request: `POST` to the preview base URL (`https://us-west-1-preview.ai.agora.io/...`) with `agora-feature: avatar-actions`, a single `mllm` block (`vendor: rime`, `url: wss://prism.api.rime.ai/v1/realtime`, `params.voice: aurora`, `turn_detection.mode: server_vad`, the Emma prompt as the only `messages` entry, the greeting) and `parameters.mllm_direct_audio: true`. No `asr`, `llm` or `tts` block is sent.

## Live session

Not recorded here: no live Rime Prism session result is part of this record.
