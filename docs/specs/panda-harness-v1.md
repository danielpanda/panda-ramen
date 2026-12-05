# panda-harness v1: surgical fork of lana-harness

Status: Phase 1 implemented and hardened. The custom ticket/worktree/brief executor loop (`lana panda`) was
removed: panda uses lana's native workflow as-is. Phase 2 (router setup) implemented. Phase 3 (native Windows)
planned.

## Goal

`panda-harness` is a fork of `lana-harness` with an overlay on top. The upstream packages stay as close to
upstream as possible, so `git merge upstream/development` stays cheap. Panda's own logic lives in
`internal/panda/`, and the upstream code calls it through a few nil-safe hooks.

Panda adds no workflow of its own. Skills, memory, the knowledge vault, subagents, the model router, fallback
chains, the daemon, the web dashboard, and Telegram are lana's, unchanged. Panda adds a permission funnel, a
child-env guard, and a profile.

- **Brain (`[agents.default]`):** Claude Code, `model = "claude-code/claude-opus-5-5"` (the upstream form of the
  deprecated `runtime = "claude-code"`) and `reasoning_effort = "high"`. Upstream already passes these as `--model`
  and `--effort`; lana's tools reach it over `runtime/mcphost`, so the funnel applies to them. It delegates with
  the `task` tool to `subagents = ["glm", "grok"]`.
- **Tool-calling executor (`[agents.glm]`):** GLM Coding Plan (`glm-5.3-flash`, then `glm-5.3`) through the
  router's existing `openai_compat` provider. There is no separate GLM client.
- **Grok 4.7 through the Cursor CLI** (`agent`, formerly `cursor-agent`): the layer-3 permission judge, and the
  read-only router target `cursor/grok-4.7-medium-fast` (`[agents.grok]`, no tools) for reasoning and review.
- **Off by default:** DeepSeek, Command Code, Antigravity.
- **Targets:** Linux, macOS (Intel and Apple silicon), and (Phase 3) native Windows 11 with Git Bash. The Swift
  menu bar app (`apps/macos`) is not changed.

## Upstream wiring points (the whole upstream diff)

| Upstream file | Change | Why |
|---|---|---|
| `tools/permission/evaluator.go` | `Engine.Funnel *guard.Funnel` field; `Funnel.Block` after the input is parsed; `Funnel.Decide` just before the owner approval | Layer 1 runs before every policy, rule, and grant. Layers 2–3 replace the owner prompt. |
| `tools/permission/module.go` | `var PandaFunnel *guard.Funnel`, passed to each new `Engine` | Lets `cmd/lana` switch the funnel on without changing `core.Boot`. |
| `cmd/lana/main.go` | `permission.PandaFunnel = guard.New()` in `main()` | The funnel is on in the binary. Tests never run `main()`, so upstream tests keep upstream behavior. |
| `cmd/lana/main.go` | `openai.MaxTokensFloor = glm.MaxTokensFloor` in `main()` | The GLM `max_tokens` floor is on in the binary only. |
| `cmd/lana/main.go` | `_ ".../providers/cursorcli"` import | Registers provider kind `cursor_cli` (`router.RegisterKind` in `init()`), so `router/kind.go` is unchanged. |
| `providers/openai/adapter.go` | `var MaxTokensFloor func(name, model string) int`; at the top of `Adapter.Stream`, a request below the floor is raised to it | Background calls with fixed small budgets (titles 48, memory capture 1024) reach GLM with room for its reasoning. Nil (upstream and tests) changes nothing. |
| `config/validate.go` | `"cursor_cli"` added to `providerKinds` | `config.Check` accepts `[providers.<name>] kind = "cursor_cli"`. |
| `runtime/claudecode/process.go` | `base = envguard.Child(base)` at the top of `buildEnv` | Every Claude Code child (turns, prompts, auth, status, usage) gets the privacy switches and no host secrets. |

New file in an upstream package: `tools/permission/panda_funnel_test.go`, the wiring test.

New package in the upstream tree: `providers/cursorcli` (about 30 lines), which adapts
`internal/panda/cursorcli.Provider` to `router.Adapter` and registers kind `cursor_cli`. It exists because the
upstream architecture test (`internal/archtest`, ADR 0019) lets only `providers/*` import `router`; `internal/*`
may import only `core` and `internal/*`.

Both `*guard.Funnel` methods treat a nil receiver as "no decision", so an `Engine` without a funnel behaves exactly
like upstream.

## Package layout

```
internal/panda/
  envguard/   Child(env): pin DISABLE_TELEMETRY, DO_NOT_TRACK, DISABLE_ERROR_REPORTING,
              CLAUDE_CODE_DISABLE_FEEDBACK_SURVEY; drop secret-looking variables
  guard/      3-layer funnel: Block (L1), Decide (L2 + L3), CursorJudge (Grok via the Cursor CLI),
              CursorBin (binary resolution), Confine (the path jail)
  glm/        MaxTokensFloor (16384 for "glm-*" models); tests: the panda profile is valid, the GLM wire format
              and the floor against a mock server
  cursorcli/  Provider for kind cursor_cli (registered by providers/cursorcli): one
              `agent -p --mode ask --trust --output-format text --model <m>` run
              per call, in an empty temp dir with a deny-all .cursor/cli.json and an envguard.Child env; Prompt
              renders system + transcript (oldest text cut first) within proc.MaxArgBytes
  proc/       Command(ctx, bin, args...): child in its own process group, the group killed on cancel.
              proc_unix.go (Setpgid + kill(-pgid)) and proc_windows.go (Phase 3: Job Object) hold the OS parts
configs/panda.example.toml   default profile (Opus 5.5 High brain, GLM executor, Grok reviewer, ask policy,
                             max_tokens floor, Antigravity disabled)
```

Import direction: `cursorcli` -> `guard`, `envguard`, `proc`. `guard` -> `envguard`. `proc` and `glm` import no
panda package.

`internal/panda` code may import only `core` and `internal/*` (`internal/archtest`); tests may also import
`config`, `providers/*`, and the root `lana` package. It must not import `tools/permission`: `tools/permission` imports `guard`, so that would be an import cycle.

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
`internal/panda/glm` fails below 8192. In the panda binary, `openai.MaxTokensFloor = glm.MaxTokensFloor` also
raises every request to a `glm-*` model (any provider, `vendor/` prefix ignored) below 16384, including 0, to
16384. That covers the background calls whose budget is fixed in code (titles 48, memory capture 1024).

Known limits:

- `rg` without the blocked flags skips git-ignored files, so `.env` is safe only while `.gitignore` lists it.
  A recursive `grep` reaches the judge, which can still allow it. `RIPGREP_CONFIG_PATH` can add flags rg reads
  from a file; layer 1 does not open that file.
- The `max_tokens` floor makes every GLM title and memory-capture call budget 16384 tokens. GLM bills the
  tokens it uses, not the budget, but a long reasoning pass on a title costs more than 48 tokens.
- `cursor_cli`: the Cursor CLI's own read tools do not pass through the funnel. Its confinement is `--mode ask`
  (no edits), an empty temp workspace, the scrubbed env, the preamble ("no tools"), and a deny-all
  `.cursor/cli.json`. Whether that project file actually blocks reads outside the workspace (absolute paths,
  `~`) is not verified against a live CLI yet; until it is, treat a prompt-injected transcript as able to make
  Grok read a host file the daemon user can read.
- `cursor_cli` passes the prompt as one argument, capped at `proc.MaxArgBytes` (120 KiB Unix, 30 KiB Windows).
  Longer conversations lose their oldest text. It reports no token usage.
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
- AC-P1-5: `configs/panda.example.toml` passes `config.Check` with GLM as the only executor (superseded by
  AC-P2-1).

### Phase 2: native router setup (done)

Decisions (Phase 0 audit, 2026-12-05) and what was built:

- **Brain:** config only. `[agents.default]` uses `model = "claude-code/claude-opus-5-5"`,
  `reasoning_effort = "high"`, `permission = "ask"`, `subagents = ["glm", "grok"]`, `fallback = ["glm/glm-5.3"]`.
  No upstream change.
- **GLM background budget:** the nil-safe `openai.MaxTokensFloor` hook (wiring table) with
  `glm.MaxTokensFloor` as panda's rule.
- **Cursor CLI as provider kind `cursor_cli` (Option B):** `internal/panda/cursorcli`, a text-only router
  provider. It ignores `Tools`, returns one text delta and `end_turn`, and maps failures to router classes so
  the chain moves on: binary missing `not_found`, login `auth`, usage limit `rate_limit`, crash or timeout
  `server`; a cancel by the caller is returned as is. Upstream touch: `config/validate.go`, the
  `cmd/lana/main.go` import, and the new `providers/cursorcli` registration package (`router.RegisterKind` made
  `router/kind.go` and `internal/models/kinds.go` changes unnecessary).
- **Process seam for Phase 3:** `internal/panda/proc` starts the CLI; only `proc_windows.go` changes in Phase 3.

Acceptance:

- AC-P2-1: `configs/panda.example.toml` passes `config.Check`: Opus 5.5 high brain with GLM and Grok subagents,
  GLM executor with `max_tokens >= 8192`, `cursor` provider of kind `cursor_cli`, Grok agent with no tools
  (`TestExampleProfile`).
- AC-P2-2: with the hook set, a 48-token request to `glm-5.3-flash` is sent as 16384 and a `gpt-5-mini` request
  is unchanged (`TestFloorRaisesSmallGLMBudget`).
- AC-P2-3: `cursor_cli` runs `-p --mode ask --trust --output-format text --model <m> <prompt>` in a removed-after
  temp dir with the deny-all file and no secret env, and classifies failures (`internal/panda/cursorcli` tests).
- AC-P2-4: `proc.Command` kills the whole process group on cancel (`TestCommandKillsGroup`, Unix).
- AC-P2-5: full `go test ./...` and the linux/darwin cross-build pass.

Live checks still open (need a real `agent` login): the reply format of `--output-format text` with Grok, and
whether the deny-all `.cursor/cli.json` blocks reads outside the temp workspace.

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
