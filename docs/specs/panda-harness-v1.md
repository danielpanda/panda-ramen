# panda-harness v1: surgical fork of lana-harness

Status: Phase 1 implemented. Phases 2–3 planned.

## Goal

`panda-harness` is a fork of `lana-harness` with an overlay on top. The upstream packages stay as close to
upstream as possible, so `git merge upstream/main` stays cheap. Panda's own logic lives in `internal/panda/`, and
the upstream code calls it through a few nil-safe hooks.

- **Brain:** Grok 4.7 through the Cursor CLI (`cursor-agent`). Phase 1 uses it only as the layer-3 permission
  judge. Phase 2 makes it an agent runtime.
- **Executor:** GLM Coding Plan (`glm-5.3-flash`, then `glm-5.3`) through the router's existing `openai_compat`
  provider. There is no separate GLM client.
- **Off by default:** DeepSeek, Command Code, Antigravity.
- **Targets:** Linux (including WSL2 on Windows 11) and macOS on Intel or Apple silicon. There is no native
  Windows port, and the Swift menu bar app (`apps/macos`) is not changed.

## Upstream wiring points (the whole upstream diff)

| Upstream file | Change | Why |
|---|---|---|
| `tools/permission/evaluator.go` | `Engine.Funnel *guard.Funnel` field; `Funnel.Block` after the input is parsed; `Funnel.Decide` just before the owner approval | Layer 1 runs before every policy, rule, and grant. Layers 2–3 replace the owner prompt. |
| `tools/permission/module.go` | `var PandaFunnel *guard.Funnel`, passed to each new `Engine` | Lets `cmd/lana` switch the funnel on without changing `core.Boot`. |
| `cmd/lana/main.go` | `permission.PandaFunnel = guard.New()` in `main()` | The funnel is on in the binary. Tests never run `main()`, so upstream tests keep upstream behavior. |
| `runtime/claudecode/process.go` | `base = envguard.Child(base)` at the top of `buildEnv` | Every Claude Code child (turns, prompts, auth, status, usage) gets the privacy switches and no host secrets. |

New file in an upstream package: `tools/permission/panda_funnel_test.go`, the wiring test.

Both `*guard.Funnel` methods treat a nil receiver as "no decision", so an `Engine` without a funnel behaves exactly
like upstream.

## Package layout

```
internal/panda/
  envguard/   Child(env): pin DISABLE_TELEMETRY, DO_NOT_TRACK, DISABLE_ERROR_REPORTING,
              CLAUDE_CODE_DISABLE_FEEDBACK_SURVEY; drop secret-looking variables
  guard/      3-layer funnel: Block (L1), Decide (L2 + L3), CursorJudge (Grok via cursor-agent)
  glm/        tests only: the panda profile is valid; the GLM wire format against a mock server
configs/panda.example.toml   default profile (GLM executor, ask policy, Antigravity disabled)
```

`internal/panda` may import `core`, `internal/pattern`, `config`, `providers/*`, and the root `lana` package (tests
only). It must not import `tools/permission`: `tools/permission` imports `guard`, so that would be an import cycle.

## Permission funnel

The funnel runs inside `Engine.Handle`, in this order:

1. **Layer 1: Block.** Deterministic. It costs no tokens and nothing overrides it, not even `trust`. It covers:
   - `bash`: `rm` with recursive and force flags; `git push --force`, `-f`, `--force-with-lease`, or a `+refspec`;
     `git reset --hard`; `git clean -f`; `mkfs*`; `dd`.
   - Any word that names a secret: `.env*` (but not `*.example`, `*.sample`, or `*.template`), `.secrets*`,
     `*.pem`, `*.key`, or anything under `.ssh`, `.aws`, or `.gnupg`. Globs like `.e?v` are matched against those
     names.
   - Any path that leaves the workspace: absolute paths, `~`, `$HOME`, or `..` segments. `/dev/null`,
     `/dev/stdout`, `/dev/stderr` and `/dev/stdin` are allowed. So is `$LANA_HOME/spill` (default
     `~/.lana/spill`): lana saves large tool outputs there and tells the model to read them back.
   - Obfuscated or chained forms are analyzed too: `&&`, `;`, `|`, quotes and backslashes, environment
     assignments, wrappers (`sudo`, `env`, `xargs`, `find -exec`, …), nested `bash -c` / `eval` (up to 3 deep),
     and a regex fallback for `$(...)` and backticks.
   - `read_file`, `write_file`, `edit_file`, `glob`, `grep`: the `path` input gets the same secret and workspace
     checks.
2. **Layer 2: Allow.** Deterministic, no tokens. It only runs where the engine would otherwise ask the owner, so
   under the `ask` policy or for a dangerous call under `auto`. A `bash` call is allowed when every simple command
   is one of: `git status`, `git diff`, `git log`, `ls`, `rg`, `grep`, `go test`, `go vet`, `bun test`,
   `npm test`, `pnpm test`. The command must also have no `$` or backticks, and no flag that writes files or runs
   another program (`--output`, `--pre`, `-exec`, `-toolexec`, `-vettool`, `--ext-diff`, …). Layer 1 has already
   kept every path inside the workspace.
3. **Layer 3: Judge.** Applies to `bash`, `write_file` and `edit_file` calls that layers 1–2 did not decide. One
   read-only `cursor-agent -p --mode ask --model $PANDA_JUDGE_MODEL` run receives the call, the workspace, and
   the owner's latest message. It replies `{"allow", "reason"}`, and a rejection reason is passed back to the
   model so it can correct itself. If the judge errors or times out (90 s), the owner is asked, as upstream does.
   Any other tool (MCP, workflow, admin) still asks the owner.

Settings (daemon environment): `PANDA_JUDGE=off`, `PANDA_JUDGE_BIN` (default `cursor-agent`), `PANDA_JUDGE_MODEL`
(default `grok-4.7-medium-fast`). `PANDA_ENV_ALLOW=NAME,NAME` keeps named secret-looking variables in child envs.

Known limits (Phase 1):

- `grep -r` and `rg` inside the workspace can still read `.env` content by recursion. `rg` skips git-ignored files
  by default; `grep -r` does not.
- A command name built from a variable (`$X -rf`) is not layer 1. It cannot pass layer 2 and goes to the judge.
- Symlinks inside the workspace are not resolved.
- Judge prompt injection: the call text is untrusted. Layer 1 still blocks the catastrophic set whatever the
  judge says.

## Acceptance criteria

### Phase 1 (done)

- AC-P1-1: `go test ./internal/panda/...` passes, with table tests for layer 1 (chained and obfuscated commands,
  `.env` reads), layer 2 (no judge call), layer 3 escalation and rejection, the fallback to the owner, the privacy
  env, and the GLM mock HTTP test.
- AC-P1-2: `tools/permission/panda_funnel_test.go` shows that layer 1 beats `trust`, layer 2 skips the owner under
  `ask`, and layer 3 rejects before the owner is asked.
- AC-P1-3: `CGO_ENABLED=0 go build ./cmd/...` passes for linux/amd64, linux/arm64, darwin/amd64 and darwin/arm64.
- AC-P1-4: the full upstream suite `go test ./...` still passes on Linux.
- AC-P1-5: `configs/panda.example.toml` passes `config.Check` with GLM as the only executor.

### Phase 2: Grok brain runtime

- A `runtime/cursoragent`-style runtime, modeled on `runtime/claudecode`, behind `kind = "cursor-agent"`. Its env
  goes through `envguard.Child`.
- Cursor's own tool calls must reach the funnel. Either run cursor-agent with no tools of its own and lana's tools
  over MCP (as the Claude runtime does with `runtime/mcphost`), or route Cursor hooks into `guard`. Pick one in an
  ADR before building.
- Delegation: the Grok brain sends coding subtasks to GLM subagents (the `task` tool with a GLM agent).

### Phase 3: Hardening and release

- Layer 1 resolves symlinks. Recursive `grep`/`rg` gets an implicit secret exclude.
- Judge decisions are written to the session log as approval events, so the dashboard shows them.
- Rename the binary to `panda` and add a release workflow for the fork, keeping the Go module path for merges.
