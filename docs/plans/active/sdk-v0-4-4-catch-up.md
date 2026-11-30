# SDK v0.4.4 Catch-up

Catch up `claude-agent-sdk-go` with recent Claude Code CLI and upstream Python/TypeScript SDK wire-protocol and safety fixes (2026-11-28 changelog study).

## Acceptance Criteria

1. **`PermissionUpdate.Destination` defaults to `"session"` (Python #1502).**
   - `PermissionUpdate.MarshalJSON()` always emits `"destination"`. When `Destination == ""`, it emits `"destination": "session"`. When `Destination != ""`, it preserves the explicit value unchanged.
   - Applies to every `PermissionUpdate.Type` variant (`addRules`, `replaceRules`, `removeRules`, `setMode`, `addDirectories`, `removeDirectories`, and unknown types).

2. **`isSynthetic` on outgoing user messages (CLI 2.1.332 / TS 0.3.332).**
   - `wireUserTurn` carries `IsSynthetic bool` tagged `json:"isSynthetic,omitempty"`. Regular `Query`/`QueryWithSession`/`QueryBlocks`/`Prompt` turns omit `"isSynthetic"` from the wire.
   - `Client.QuerySynthetic(ctx, text)` and `Client.QuerySyntheticWithSession(ctx, text, sessionID)` send a user turn with `"isSynthetic": true` at the top level of the wire envelope.

3. **`set_permission_mode` reply returns effective mode (TS 0.3.332).**
   - `Client.SetPermissionModeEffective(ctx, mode) (string, error)` sends the `set_permission_mode` control request, parses `{"mode": "<effective>"}` from the control response (returning `""` when the CLI omits a response body or `mode` field, and `*CLIJSONDecodeError` on malformed JSON), and returns the effective mode.
   - `Client.SetPermissionMode(ctx, mode) error` preserves its existing signature (keeping `smind` compiling without breaking changes) and delegates to `SetPermissionModeEffective`.

4. **`user_message_uuid` / `user_message_uuids` and `cancel_async_message` `message_uuid` (Python #1505, TS 0.3.326).**
   - `AssistantMessage`, `ResultMessage`, and `StreamEvent` expose `UserMessageUUID string` and `UserMessageUUIDs []string`, decoded from top-level `"user_message_uuid"` and `"user_message_uuids"` wire fields (zero values when absent).
   - `CancelAsyncMessageResponse` (`Cancelled bool`, `MessageUUID string`) and `Client.CancelAsyncMessage(ctx, messageUUID) (*CancelAsyncMessageResponse, error)` send control subtype `"cancel_async_message"` with `{"message_uuid": messageUUID}` and decode `{"cancelled": ..., "message_uuid": ...}` from the control response.

5. **`CLAUDE_AGENT_SDK_CLIENT_APP` option (Python #1432).**
   - `WithClientApp(app string) Option` sets `CLAUDE_AGENT_SDK_CLIENT_APP=<app>` on the CLI subprocess environment (including empty string to explicitly opt out), taking precedence over any `CLAUDE_AGENT_SDK_CLIENT_APP` in `WithEnv` or inherited env.
   - Works whether or not `WithEnv` is also passed; preserves `CLAUDE_CODE_ENTRYPOINT=sdk-go` (unless overridden via `WithEnv`) and strips inherited `CLAUDECODE`.

6. **Fail closed on unmergeable sandbox settings (Python #1426).**
   - When `WithSandbox` is set and `WithSettings` cannot be merged into a JSON object — including file paths, malformed JSON, non-object JSON (`[]`, primitives), and JSON `null` (which previously panicked on nil-map assignment in Go) — `New` returns an error instead of panicking or silently continuing with sandbox-only settings.
   - Error messages do not echo the raw `WithSettings` value (which may contain secrets).

## Named Test Scenarios

- **Item 1 (`permission_test.go`):**
  - `TestPermissionUpdateMarshalDestination` (updated: empty `Destination` serializes `"destination": "session"`; explicit values preserved across all variants)
  - `TestPermissionUpdateMarshalRulesVariants` / `TestPermissionUpdateMarshalSetMode` / `TestPermissionUpdateMarshalDirectoriesVariants` (updated: assert `"destination": "session"` when omitted)
- **Item 2 (`synthetic_test.go`):**
  - `TestClient_QuerySyntheticWireShape` (verifies `QuerySynthetic` and `QuerySyntheticWithSession` emit `"isSynthetic": true` and `session_id` when set, while `Query` omits `"isSynthetic"`)
- **Item 3 (`engine_test.go`):**
  - `TestClient_SetPermissionModeEffective` (returns effective `{mode}` from response, handles empty response body, propagates control error, rejects malformed JSON with `*CLIJSONDecodeError`)
- **Item 4 (`messages_test.go`, `engine_test.go`):**
  - `TestDecodeLine_UserMessageUUIDs` (fixture frames for `AssistantMessage`, `ResultMessage`, `StreamEvent` with single `user_message_uuid`, multiple `user_message_uuids`, and absent fields)
  - `TestClient_CancelAsyncMessage` (sends `cancel_async_message` with `message_uuid`, decodes `{cancelled, message_uuid}`, handles empty response and error response)
- **Item 5 (`options_test.go`):**
  - `TestClient_WithClientAppEnv` (sets `CLAUDE_AGENT_SDK_CLIENT_APP` both with and without `WithEnv`, keeps `CLAUDE_CODE_ENTRYPOINT=sdk-go`, overrides `WithEnv` value, supports explicit empty string opt-out)
- **Item 6 (`options_test.go`):**
  - `TestClient_WithSandboxUnmergeableSettingsErrors` (table-driven: file path, malformed JSON, JSON array, JSON `null`, JSON string/number — all return non-nil error without panicking and without echoing secret content from the settings string)

## Decisions

- **Additive `SetPermissionModeEffective` instead of breaking `SetPermissionMode`:** `smind` defines `claudeBackend.SetPermissionMode(ctx context.Context, mode string) error` (`internal/taskrunner/runner.go:65`) and calls it in `internal/taskrunner/live_mode.go:54`. Keeping `SetPermissionMode` unchanged and adding `SetPermissionModeEffective(ctx, mode) (string, error)` keeps `smind` compiling on upgrade and allows a clean follow-up PR in `smind` to adopt the returned effective mode.
- **Additive `QuerySynthetic` / `QuerySyntheticWithSession`:** Matches existing `Query` / `QueryWithSession` naming and keeps `Query` signature unchanged.
- **No derived client app auto-detection in Go:** Python #1432's derived-app logic is gated behind `DERIVED_CLIENT_APP_MINIMUM_CLAUDE_CODE_VERSION = "999.0.0"` (disabled for all released CLIs) and relies on Python package metadata; Go SDK exposes explicit `WithClientApp` only, as requested.

## Progress

- [x] Spec written and committed before code.
- [x] Item 1, 2, 5, 6 implemented (`peer-codex` under the prior Antigravity Lead).
- [x] Item 3, 4 implemented (`peer-glm` under the prior Antigravity Lead).
- [x] Diffs reviewed, integrated, and verified (`go build`, `go test -race`, `go vet`, `gofmt`). GLM Lead re-review added the missing named-test cases (empty/null response body and `*CLIJSONDecodeError` malformed-payload cases for `SetPermissionModeEffective`; empty response body case for `CancelAsyncMessage`) and mutation-checked items 1, 2, and 6 locally (reverting each fix makes its named test fail).
- [x] Fresh wire-compatibility review completed and P1/P2 fixed. Reviewer: `peer-codex` (fresh context, task #911) reviewed `origin/main...HEAD` at 81b1fe6 against the Python/TS SDK refs. Findings: P1 (checkpointing-only `New` changed the subprocess env path — restored the legacy pure-inheritance behavior in `buildSubprocessEnv`), P1 (sandbox unmergeable-settings error dropped the wrapped `*json.SyntaxError`/`*json.UnmarshalTypeError` chain — restored `%w` on the decode branch, kept the `null` guard and the no-secret-echo guarantee, and the test now asserts the chain), P2 none, P3 (effective-mode test couldn't distinguish the decoded response from an echo of the request — the test now requests `default` and expects the CLI's `acceptEdits`).

## Validation

- `go build ./...` — clean.
- `go test -race ./...` — `ok github.com/spacingmind/claude-agent-sdk-go` (all named tests present: `TestPermissionUpdateMarshalDestination` + variant tests, `TestClient_QuerySyntheticWireShape`, `TestClient_SetPermissionModeEffective`, `TestDecodeLine_UserMessageUUIDs`, `TestClient_CancelAsyncMessage`, `TestClient_WithClientAppEnv`, `TestClient_WithSandboxUnmergeableSettingsErrors`, plus `TestClient_CanUseToolRoundTripFields` updated).
- `go vet ./...` — clean. `gofmt -l .` — empty.
- Mutation checks (local, pre-review): removing the `destination` default fails `TestPermissionUpdateMarshalDestination` (7 subtests) and `TestClient_CanUseToolRoundTripFields`; dropping `IsSynthetic: true` fails `TestClient_QuerySyntheticWireShape`; removing the `merged == nil` guard panics in `TestClient_WithSandboxUnmergeableSettingsErrors/null`.
- Post-review re-verify (heads 484498c → eef59fa after a CI-lint round): `go build ./...` clean; `go test -race ./...` → `ok github.com/spacingmind/claude-agent-sdk-go 33.877s`; `go vet ./...` clean; `gofmt -l .` empty; `golangci-lint run ./...` → 0 issues (wsl_v5 blank-line fixes, `errors.New` for the constant null-settings error, and the now-unused `funlen` nolint on `New` removed). `TestClient_WithSandboxUnmergeableSettingsErrors` now asserts the wrapped json error chain (present for decode failures, absent for `null`), and `TestBuildSubprocessEnv` codifies the restored legacy checkpointing-only inheritance.
