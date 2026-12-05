# panda-harness v1: surgical fork of lana-harness

Status: Phase 1 implemented and hardened. The custom ticket/worktree/brief executor loop (`lana panda`) was
removed: panda uses lana's native workflow as-is. Phase 2 (router setup) and Phase 3 (native Windows) are planned.

## Goal

`panda-harness` is a fork of `lana-harness` with an overlay on top. The upstream packages stay as close to
upstream as possible, so `git merge upstream/development` stays cheap. Panda's own logic lives in
`internal/panda/`, and the upstream code calls it through a few nil-safe hooks.

Panda adds no workflow of its own. Skills, memory, the knowledge vault, subagents, the model router, fallback
chains, the daemon, the web dashboard, and Telegram are lana's, unchanged. Panda adds a permission funnel, a
child-env guard, and a profile.

- **Brain (default agent):** Claude Code (`runtime = "claude-code"`) with `model = "claude-opus-5-5"` and
  `reasoning_effort = "high"`. Upstream already passes these as `--model` and `--effort`; lana's tools reach it
  over `runtime/mcphost`, so the funnel applies to them.
- **Tool-calling executor:** GLM Coding Plan (`glm-5.3-flash`, then `glm-5.3`) through the router's existing
  `openai_compat` provider. There is no separate GLM client.
- **Grok 4.7 through the Cursor CLI** (`agent`, formerly `cursor-agent`): the layer-3 permission judge, and
  (Phase 2) a read-only router target for reasoning, review, and fallback.
- **Off by default:** DeepSeek, Command Code, Antigravity.
- **Targets:** Linux, macOS (Intel and Apple silicon), and (Phase 3) native Windows 11 with Git Bash. The Swift
  menu bar app (`apps/macos`) is not changed.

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
  guard/      3-layer funnel: Block (L1), Decide (L2 + L3), CursorJudge (Grok via the Cursor CLI),
              CursorBin (binary resolution), Confine (the path jail)
  glm/        tests only: the panda profile is valid; the GLM wire format against a mock server
configs/panda.example.toml   default profile (GLM executor, ask policy, max_tokens floor, Antigravity disabled)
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
   another program (`--output`, `--pre`, `-exec`, `-toolexec`, `-vettool`, `--ext-diff`, …). A recursive `grep`
   (`-r`, `-R`, `--recursive`, `-d recurse`, …) is never allowed here: it reads `.env` files, so it goes to layer 3.
   Layer 1 has already kept every path inside the workspace, and blocks `rg` flags that skip `.gitignore` (`-u`,
   `--unrestricted`, `--no-ignore*`, `--hidden`, `-.`).
3. **Layer 3: Judge.** Applies to `bash`, `write_file` and `edit_file` calls that layers 1–2 did not decide. One
   read-only `agent -p --trust --mode ask --model $PANDA_JUDGE_MODEL` run receives the call, the workspace, and
   the owner's latest message. It replies `{"allow", "reason"}`, and a rejection reason is passed back to the
   model so it can correct itself. If the judge errors or times out (90 s), the owner is asked, as upstream does.
   Any other tool (MCP, workflow, admin) still asks the owner.

Settings (daemon environment): `PANDA_JUDGE=off`, `PANDA_CURSOR_BIN` (Cursor CLI binary; default `agent`, or
`cursor-agent` when only that is on `PATH`), `PANDA_JUDGE_BIN` (judge-only override),
`PANDA_JUDGE_MODEL` (default `grok-4.7-medium-fast`). `PANDA_ENV_ALLOW=NAME,NAME` keeps named secret-looking
variables in child envs, for example `PANDA_ENV_ALLOW=GH_TOKEN,GITHUB_TOKEN` for `gh`. Every Cursor CLI run passes
`--trust`, so it never waits on the workspace trust prompt.

GLM output budget: `openai_compat` sends the agent's `max_tokens` as `max_tokens` and omits it when it is 0 (the
upstream default), so GLM falls back to its server default. `glm-5.3-flash` always reasons first (it ignores
`thinking: disabled`) and returns empty text with a small budget, so the profile sets `max_tokens = 16384` and
`internal/panda/glm` fails below 8192.

Known limits (Phase 1):

- `rg` without the blocked flags skips git-ignored files, so `.env` is safe only while `.gitignore` lists it.
  A recursive `grep` reaches the judge, which can still allow it. `RIPGREP_CONFIG_PATH` can add flags rg reads
  from a file; layer 1 does not open that file.
- Background calls with a small fixed budget (titles: 48 tokens, memory capture: 1024) can come back empty from
  a reasoning GLM model. The agent `max_tokens` does not reach them.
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

### Phase 2: native router setup (planned)

Decisions (Phase 0 audit, 2026-12-05):

- **Brain:** config only. `[agents.default]` uses `runtime = "claude-code"`, `model = "claude-opus-5-5"`,
  `reasoning_effort = "high"`, `permission = "ask"`. No upstream change.
- **GLM background budget:** a nil-safe per-provider `max_tokens` floor hook in `providers/openai`. A request
  below the floor (titles ask for 48 tokens, memory capture for 1024) is raised to it (16384 for GLM), so the
  reasoning model still leaves room for the reply. One new wiring-table row.
- **Cursor CLI as provider kind `cursor_cli` (Option B):** a text-only router provider (adapter under
  `internal/panda/`) that runs `agent -p --trust --mode ask --model <m>` (default `grok-4.7-medium-fast`, binary
  from `guard.CursorBin()`, env through `envguard.Child`). Read-only, no tool calls, so nothing bypasses the
  funnel. It is a router target for reasoning, review, and fallback; GLM stays the tool-calling executor. About
  3 upstream files: `router/kind.go`, `config/validate.go` (`providerKinds`), `internal/models/kinds.go`.

Future note, **Option A** (full external runtime `runtime/cursorcli`, modeled on `runtime/claudecode` and
`runtime/antigravity`): it would let Grok edit files as an agent, at the cost of about 14 upstream files. Cursor's
own write and shell tools bypass the funnel, so it is gated on a live test first: with `--mode ask`, does the
Cursor CLI call lana's tools over `runtime/mcphost`? Build it only if that test passes.

### Phase 3: native Windows 11 and hardening (planned)

- `windows/amd64` and `windows/arm64` builds with `CGO_ENABLED=0`; shell tools run through Git Bash only (never
  `cmd.exe` or PowerShell). OS-specific code splits into `_unix.go` / `_windows.go` files.
- Layer 1 resolves symlinks. Recursive `grep`/`rg` gets an implicit secret exclude (today: recursive `grep` goes
  to the judge, and the `rg` flags that skip `.gitignore` are blocked).
- Judge decisions are written to the session log as approval events, so the dashboard shows them.
- Build the binary as `panda` / `panda.exe`, keeping `cmd/lana` and the Go module path for merges.
