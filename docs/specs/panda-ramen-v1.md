# panda-ramen v1: the 1.x surgical fork

> **Historical (pre-2.0 surgical fork).** Since 2.0 panda is a hard fork ([ADR 0024](../adr/0024-hard-fork-panda-ramen.md),
> [spec 84](84-panda-ramen/requirements.md)). The 2.0 rename rewrote the upstream names in this file, so the
> "Upstream wiring points" table and the "kept on purpose" list below no longer describe a merge-clean diff.
> The permission funnel, router setup, Windows port, and brand phases still describe current behavior.

Status: Phase 1 implemented and hardened. The custom ticket/worktree/brief executor loop (`panda panda`) was
removed: panda uses panda's native workflow as-is. Phase 2 (router setup), Phase 3 (native Windows 11 port) and
Phase 4 (panda brand: logo, `~/.panda` home, CLI/TUI/web rebrand, self-update off) implemented.

## Goal

In 1.x, panda was a fork of the upstream project with an overlay on top. The upstream packages stayed as close
to upstream as possible, so `git merge upstream/development` stayed cheap. Panda's own logic lives in
`internal/panda/`, and the upstream code calls it through a few nil-safe hooks.

Panda adds no workflow of its own. Skills, memory, the knowledge vault, subagents, the model router, fallback
chains, the daemon, the web dashboard, and Telegram are panda's, unchanged. Panda adds a permission funnel, a
child-env guard, and a profile.

- **Brain (`[agents.default]`):** Claude Code, `model = "claude-code/claude-opus-5-5"` (the upstream form of the
  deprecated `runtime = "claude-code"`) and `reasoning_effort = "high"`. Upstream already passes these as `--model`
  and `--effort`; panda's tools reach it over `runtime/mcphost`, so the funnel applies to them. It delegates with
  the `task` tool to `subagents = ["glm", "grok"]`.
- **Tool-calling executor (`[agents.glm]`):** GLM Coding Plan (`glm-5.3-flash`, then `glm-5.3`) through the
  router's existing `openai_compat` provider. There is no separate GLM client.
- **Grok 4.7 through the Cursor CLI** (`agent`, formerly `cursor-agent`): the layer-3 permission judge, and the
  read-only router target `cursor/grok-4.7-medium-fast` (`[agents.grok]`, no tools) for reasoning and review.
- **Off by default:** DeepSeek, Command Code, Antigravity.
- **Targets:** Linux, macOS (Intel and Apple silicon), and native Windows 11 (`windows/amd64`, `windows/arm64`)
  with Git Bash as the only shell. The binary is `panda` (`panda.exe`), built from `./cmd/panda`. The Workbench
  stays off on Windows (`pty_other.go` stub), and the Swift menu bar app (`apps/macos`) is not changed.

## Upstream wiring points (the whole upstream diff)

| Upstream file | Change | Why |
|---|---|---|
| `tools/permission/evaluator.go` | `Engine.Funnel *guard.Funnel` field; `Funnel.Block` after the input is parsed; `Funnel.Decide` just before the owner approval | Layer 1 runs before every policy, rule, and grant. Layers 2–3 replace the owner prompt. |
| `tools/permission/module.go` | `var PandaFunnel *guard.Funnel`, passed to each new `Engine` | Lets `cmd/panda` switch the funnel on without changing `core.Boot`. |
| `cmd/panda/main.go` | `permission.PandaFunnel = guard.New()` in `main()` | The funnel is on in the binary. Tests never run `main()`, so upstream tests keep upstream behavior. |
| `cmd/panda/main.go` | `openai.MaxTokensFloor = glm.MaxTokensFloor` in `main()` | The GLM `max_tokens` floor is on in the binary only. |
| `cmd/panda/main.go` | `_ ".../providers/cursorcli"` import | Registers provider kind `cursor_cli` (`router.RegisterKind` in `init()`), so `router/kind.go` is unchanged. |
| `providers/openai/adapter.go` | `var MaxTokensFloor func(name, model string) int`; at the top of `Adapter.Stream`, a request below the floor is raised to it | Background calls with fixed small budgets (titles 48, memory capture 1024) reach GLM with room for its reasoning. Nil (upstream and tests) changes nothing. |
| `config/validate.go` | `"cursor_cli"` added to `providerKinds` | `config.Check` accepts `[providers.<name>] kind = "cursor_cli"`. |
| `runtime/claudecode/process.go` | `base = envguard.Child(base)` at the top of `buildEnv` | Every Claude Code child (turns, prompts, auth, status, usage) gets the privacy switches and no host secrets. |

Phase 3 (native Windows) hooks. Each replaces an inline Unix syscall with the `internal/panda/proc` or
`internal/panda/osfile` helper that does exactly that syscall on Unix, so Unix behavior is unchanged:

| Upstream file | Change |
|---|---|
| `runtime/claudecode/{process,prompt,auth,usage}.go` | `Setpgid` → `proc.Group(cmd)`; `syscall.Kill(-pid, sig)` → `proc.SignalGroup(pid, sig)`; `proc.Track(cmd)` after `Start`; `exec.Command(bin, …)` wrapped in `proc.Shim` |
| `runtime/claudecode/status.go` | `exec.CommandContext(pctx, bin, …)` wrapped in `proc.Shim` |
| `runtime/antigravity/{login,process,prompt,status}.go` | `proc.Group`, `proc.SignalGroup` (compile only; Antigravity stays disabled) |
| `tools/bash.go` | `proc.Shell(exec.Command("sh", …))`, `proc.Group`, `proc.Track`, `proc.SignalGroup` |
| `internal/jobs/jobs.go` | `proc.Shell`, `Setsid` → `proc.Session`, `proc.Track`, `proc.SignalGroup` / `proc.Signal` |
| `internal/toolbox/jobs.go`, `panda_workflow.go` | `proc.Shell(exec.CommandContext(…, "bash", "-c", …))` |
| `store/store.go`, `internal/workbench/claudechat/locate.go` | `kill(pid, 0)` liveness → `proc.Alive` |
| `internal/agenthome/agenthome.go`, `internal/knowledge/vault.go` | `syscall.Flock` → `osfile.Lock` / `osfile.Unlock` |
| `cmd/panda/daemon.go` | daemon.lock `Flock` → `osfile.TryLock` / `osfile.Unlock`; the fcntl bodies of `check` and `setCloseOnExec` → `osfile.CheckFD` / `osfile.SetCloseOnExec` |
| `cmd/panda/restart.go` | `syscall.Exec` → `proc.Exec`; when `!proc.ExecKeepsFDs` (Windows) the lock is released and `PANDA_RESTART_LOCK_FD` dropped first, so the replacement process takes daemon.lock itself |
| `cmd/panda/update_watch.go` | `Setsid` → `proc.Session`; `syscall.Kill` → `proc.Signal`; `kill(pid, 0)` → `proc.Alive`; `Getrlimit` → `osfile.NoFileLimit` |
| `config/secrets.go` | the secrets.env `0600` warning is skipped on Windows (no POSIX modes) |
| `internal/browser/browser.go` | Windows opens URLs with `rundll32.exe url.dll,FileProtocolHandler <url>`; a launcher string may carry fixed arguments |
| `Makefile` | appended `panda` / `panda-release` targets (`panda`, `panda.exe` for windows/amd64 and windows/arm64); upstream targets unchanged |
| tests: `tools/bash_test.go`, `internal/jobs/jobs_test.go`, `runtime/claudecode/auth_test.go`, `panda_router_runtime_test.go` | `syscall.Kill(pid, …)` → `proc.Signal(pid, …)` (the same call on Unix) so they compile on Windows |
| tests: `cmd/panda/update_watch_test.go` | `//go:build unix` (it checks descriptor leaks with `unix.Dup2`) |

Phase 4 (brand) hooks:

| Upstream file | Change |
|---|---|
| `cmd/panda/main.go` | `home.Apply()` first in `main()` (prints the legacy-home notice); `selfUpdateOff = brand.SelfUpdateOff`; `help()` prints `brand.Logo` and `panda …` usage (workbench marked `Unix only` on Windows); `versionString` → `brand.VersionLine` (`panda <v> (base panda <upstream>[, commit, date])`); `config path` prints `PANDA_HOME` |
| `cmd/panda/update.go` | `var selfUpdateOff`; when set, `supported()` is false, `canApply()` returns it, and the status `ManualCommand` is `brand.UpdateCommand` |
| `cmd/panda/update_boot.go` | `cmdUpdate` prints `selfUpdateOff` and exits 1 when set |
| `cmd/panda/daemon.go` | `isDefaultPandaHome` also accepts `~/.panda`; `pandaBinaryPath` falls back to `panda` |
| `cmd/panda/*.go` (agent, chat, claude, daemon, main, mcp, setup, skill, update, update_boot, update_watch, web_agy, web_claude_signin, web_cli, web_reset, workbench*) | user-facing `panda <cmd>` usage, error and status strings say `panda`; matching test expectations updated |
| `channels/cli/tui/logo.go`, `model.go` | `Logo()` is `brand.Mark` (color unless `NO_COLOR`), `logoWidth`/`logoWord` from `brand`; the chat banner says `panda` |
| `web/ui` (`index.html`, `public/manifest.json`, `Sidebar.tsx`, `login.tsx`, `forgot.tsx`, `welcome.tsx`, `channels.tsx` + tests) and rebuilt `web/dist` | title, PWA name, sidebar wordmark `PΛNDΛ`, sign-in and restart texts say panda; `web/{server,remote}_test.go` and `cmd/panda/web_test.go` expect `<title>panda</title>` |

Historical, superseded by spec 84: in 1.x these kept their upstream names on purpose: the Go module path, `cmd/panda`, the root `panda` package, the MCP server name
`runtime/mcphost.ServerName` (tools appear as `mcp__panda__*`: upstream tests assert it, `claude mcp-sync` has
written it into existing Claude Code accounts, and owners' permission rules name it), internal env names
(`PANDA_LOG`, `PANDA_SHARE_HISTORY`, `PANDA_WORKBENCH_*`, `PANDA_RESTART_LOCK_FD`, ...), data file names (`panda.db`,
`logs/panda.log`), and strings returned by deeper upstream packages (`internal/*`, `runtime/*`, `agent/*`, the rest
of `web/ui`).

New file in an upstream package: `tools/permission/panda_funnel_test.go`, the wiring test.
`cmd/panda/panda_brand_test.go` checks the help text, `--version` and the self-update block.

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
  proc/       process helpers for panda and the upstream hooks: Command/Output, Group, Session, Track,
              SignalGroup, Signal, Alive, Exec, Shell, Shim, MaxArgBytes, ExecKeepsFDs.
              proc_unix.go: the original syscalls (Setpgid, Setsid, kill(-pgid), kill(pid, 0), syscall.Exec).
              proc_windows.go: Job Object with JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE (Track), TerminateJobObject or
              taskkill /T /F (SignalGroup), OpenProcess + GetExitCodeProcess (Alive), detached re-spawn (Exec),
              mandatory Git Bash (Shell), .cmd shims run as the program they wrap (Shim).
              winpaths.go: the OS-free Git Bash lookup and shim parser, tested on every OS
  osfile/     Lock, TryLock, Unlock (flock / LockFileEx on one byte far past the data), CheckFD, SetCloseOnExec,
              NoFileLimit
  brand/      Name, Word (P Λ N D Λ), Tagline, Version, VersionLine, SelfUpdateOff/UpdateCommand; Mark/Logo:
              an 18×12 pixel panda head drawn as 6 lines of ANSI 256 half-blocks (each line ends in a reset), or
              a plain silhouette for NO_COLOR / non-terminal output (UseColor)
  home/       Resolve/Apply: $PANDA_HOME, else $PANDA_HOME, else ~/.panda; a legacy ~/.panda is used (with a
              one-line notice) while ~/.panda does not exist. Apply exports the result as PANDA_HOME and
              PANDA_HOME, so every upstream package and child process uses it
configs/panda.example.toml   default profile (Opus 5.5 High brain, GLM executor, Grok reviewer, ask policy,
                             max_tokens floor, Antigravity disabled)
```

Import direction: `cursorcli` -> `guard`, `envguard`, `proc`. `guard` -> `envguard`, `proc`. `proc`, `osfile`,
and `glm` import no panda package (`proc` and `osfile` use only the standard library and `golang.org/x/sys`).

`internal/panda` code may import only `core` and `internal/*` (`internal/archtest`); tests may also import
`config`, `providers/*`, and the root `panda` package. It must not import `tools/permission`: `tools/permission` imports `guard`, so that would be an import cycle.

## Permission funnel

The funnel runs inside `Engine.Handle`, in this order:

1. **Layer 1: Block.** Deterministic. It costs no tokens and nothing overrides it, not even `trust`. It covers:
   - `bash`: `rm` with recursive and force flags; `git push --force`, `-f`, `--force-with-lease`, or a `+refspec`;
     `git reset --hard`; `git clean -f`; `mkfs*`; `dd`.
   - Any word that names a secret: `.env*` (but not `*.example`, `*.sample`, or `*.template`), `.secrets*`,
     `*.pem`, `*.key`, or anything under `.ssh`, `.aws`, or `.gnupg`. Globs like `.e?v` are matched against those
     names.
   - Any path that leaves the workspace: absolute paths, `~`, `$HOME`, or `..` segments. `/dev/null`,
     `/dev/stdout`, `/dev/stderr` and `/dev/stdin` are allowed. So are `$PANDA_HOME/spill`, `~/.panda/spill`
     and the spill folder of a legacy pre-2.0 home: panda saves large tool outputs there and tells the model
     to read them back.
   - On Windows, a drive path (`C:/x`, `C:\x`, a bare `D:`) and a Git Bash drive folder (`/c/x`) are absolute
     paths, for bash words and file tools alike. The drive letter is compared upper-case, and `/c/x` is
     `C:/x`, so a path inside the workspace in any of these forms passes. Before the fix, `sed -i … C:/…`
     passed while `edit_file` on the same path was blocked (2026-12-08).
   - A bash word with `$NAME` or `${NAME}` is checked as bash expands it. The value comes from a
     `NAME=value` set earlier in the same command (including `export` and nested `bash -c`), or `PWD` as the
     workspace, or `HOME` as the owner's home, or the environment. An unset name is "". An environment list
     (`PATH`) is not one path, so it is "". `B=C:/x && sed -i … "$B/f"` and `… $USERPROFILE/f` are blocked.
   - `read_file` and `glob` may also use folders in `PANDA_READ_ROOTS` (OS list separator), so the model can
     read the owner's existing Claude Code / Codex / agents skills, agents and MCP config. Symlinks are
     resolved first. Under a read root, `.credentials.json`, `auth.json`, `session-env/` and
     `shell-snapshots/` are blocked as secrets. `grep` (it reads every file under its path), `bash`,
     `write_file` and `edit_file` stay in the workspace. A file tool's leading `~` is the home directory, as
     `tools/guard.go` expands it.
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
   Subagent delegation (`task`, `task_continue`; Claude Code sees them as `mcp__panda__task`, the engine as
   `task`) is allowed too. Upstream marks them `RiskExec`, so under `ask` a one-shot `panda run` (no approver)
   refused them with `approval unavailable`. The subagent runner refuses any agent outside the caller's
   `subagents` list, and every call the child makes goes back through the funnel (layer 1 first), under
   `ChildPolicy`. Read-only tools (`read_file`, `glob`, `grep`, `memory_read`, `knowledge_*` reads, …) are
   `RiskRead`, which the engine allows before the funnel; layer 1 still checks their paths first.
   `web_fetch`/`web_search` (`RiskNetwork`), `job_kill`, `skill_write` and MCP tools still ask the owner, so
   they fail in one-shot `run` under `ask`.
3. **Layer 3: Judge.** Applies to `bash`, `write_file` and `edit_file` calls that layers 1–2 did not decide. One
   read-only `agent -p --trust --mode ask --model $PANDA_JUDGE_MODEL` run receives the call, the workspace, and
   the owner's latest message. It replies `{"allow", "reason"}`, and a rejection reason is passed back to the
   model so it can correct itself. If the judge errors or times out (90 s), the owner is asked, as upstream does.
   Any other tool (MCP, workflow, admin) still asks the owner.

Settings (daemon environment): `PANDA_JUDGE=off`, `PANDA_CURSOR_BIN` (Cursor CLI binary; default `agent`, or
`cursor-agent` when only that is on `PATH`), `PANDA_JUDGE_BIN` (judge-only override),
`PANDA_JUDGE_MODEL` (default `grok-4.7-medium-fast`). `PANDA_ENV_ALLOW=NAME,NAME` keeps named secret-looking
variables in child envs, for example `PANDA_ENV_ALLOW=GH_TOKEN,GITHUB_TOKEN` for `gh`. `PANDA_READ_ROOTS` lists
extra read-only folders for `read_file` and `glob`. Every Cursor CLI run passes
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
  `.cursor/cli.json`. **Host-read risk: VERIFIED / CLOSED** (2026-12-05, live on Windows 11, Cursor CLI
  `2026.12.04-3564be9`, `grok-4.7-medium-fast`). A canary file outside the workspace, read by absolute path,
  came back `BLOCKED` with the deny-all file. The control run, the same prompt without the file, printed the canary.
  So the project file blocks host reads. Re-run the runbook canary test after a Cursor CLI major update.
- `cursor_cli` passes the prompt as one argument, capped at `proc.MaxArgBytes` (120 KiB Unix, 30 KiB Windows).
  Longer conversations lose their oldest text. It reports no token usage.
- A command name built from a variable (`$X -rf`) is not layer 1. It cannot pass layer 2 and goes to the judge.
- Symlinks inside the workspace are not resolved.
- Judge prompt injection: the call text is untrusted. Layer 1 still blocks the catastrophic set whatever the
  judge says.
- Windows: upstream's own hardline and auto policy (`tools/permission/hardline.go`, `auto.go`) test paths with
  `filepath.IsAbs`, which treats `/etc` as relative on Windows, so their `rm` of `/` and system folders rules
  (HL-B-001) and the auto policy's outside-workspace check miss POSIX paths (11 upstream test cases fail natively
  on Windows). Git Bash reads those paths as absolute. Panda layer 1 runs first and blocks them (absolute paths,
  `/c/...` drive paths, `rm -rf`), so the funnel still stops them; upstream's second check does not.
- Windows: a Job Object only holds processes started after `Track`, so a grandchild the leader spawned in the
  first instant can escape the job; `taskkill /T` still ends it while its parent runs. Windows has no graceful
  signal: `SIGTERM` to a group kills it.
- Windows: Claude Code gets panda's added system prompt as a command-line argument (`--append-system-prompt` for
  turns, `--system-prompt` for prompt runs), and a Windows command line holds at most 32767 characters; a larger
  one fails to start the run.
- One-shot `panda run` logs `memory capture stream failed ... context canceled` after the answer. This is
  harmless. Memory capture (`agent/memcapture`) is a background GLM pass that starts when the turn ends. `run`
  exits as soon as the answer prints, which cancels that pass. Only that turn's memory capture is lost. The
  answer and the session are already saved, and the daemon and TUI do not exit early.
- Self-update is off on every OS: panda's updater installs upstream panda releases over the running binary.
  `panda update` and the dashboard's update card print `brand.SelfUpdateOff` (merge `upstream/development`,
  rebuild) instead. On Windows the Workbench terminal is off too.

## Acceptance criteria

### Phase 1 (done)

- AC-P1-1: `go test ./internal/panda/...` passes, with table tests for layer 1 (chained and obfuscated commands,
  `.env` reads), layer 2 (no judge call), layer 3 escalation and rejection, the fallback to the owner, the privacy
  env, and the GLM mock HTTP test.
- AC-P1-2: `tools/permission/panda_funnel_test.go` shows that layer 1 beats `trust`, layer 2 skips the owner under
  `ask`, and layer 3 rejects before the owner is asked. `TestPandaFunnelDelegation` and
  `TestLayer2AllowsDelegation` show that `task`/`task_continue` pass layer 2 under `ask` with no approver. They
  also show that a child session's `.env` read and `cat .env` are still blocked by layer 1.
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
  `cmd/panda/main.go` import, and the new `providers/cursorcli` registration package (`router.RegisterKind` made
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

Live checks (2026-12-05, Windows 11, done): `--output-format text` with Grok returns the plain answer, and the
deny-all `.cursor/cli.json` blocks reads outside the temp workspace (canary `BLOCKED`, control readable; see
Known limits).

Future note, **Option A** (full external runtime `runtime/cursorcli`, modeled on `runtime/claudecode` and
`runtime/antigravity`): it would let Grok edit files as an agent, at the cost of about 14 upstream files. Cursor's
own write and shell tools bypass the funnel, so it is gated on a live test first: with `--mode ask`, does the
Cursor CLI call panda's tools over `runtime/mcphost`? Build it only if that test passes.

### Phase 3: native Windows 11 (done)

- `CGO_ENABLED=0` builds for windows/amd64 and windows/arm64; `GOOS=windows go vet ./...` is clean. The OS parts
  live in `internal/panda/proc` and `internal/panda/osfile` (`_unix.go` / `_windows.go`); the upstream files call
  them through the hooks in the Phase 3 wiring table.
- Process trees: `proc.Track` puts each explicitly started child (Claude Code turns, prompts, auth, usage; the
  bash tool; background jobs; the Cursor CLI) in a Job Object with `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`.
  `SignalGroup` uses `TerminateJobObject`, else `%SystemRoot%\System32\taskkill.exe /T /F /PID`. Children left
  when the leader exits keep running, as in a Unix process group; the job closes when its tree is empty, and if
  panda dies the OS kills every tracked tree.
- Shell: `bash`, background jobs, toolbox jobs, and workflow bash nodes run through Git Bash only:
  `$PANDA_GIT_BASH`, else a `bash` on `PATH` that is not the WSL launcher, else `%ProgramFiles%\Git\bin\bash.exe`
  (and the other usual install folders). Without it the command fails with a clear error; there is no fallback to
  `cmd.exe` or PowerShell.
- Shims: `proc.Shim` runs npm's `claude.cmd` as `node.exe cli.js` and the Cursor CLI's `agent.cmd` (which calls
  PowerShell on `cursor-agent.ps1`) as the newest `versions\<v>\node.exe index.js`, so arguments never pass
  through `cmd.exe` (no `%`/`&` expansion, no prompt cut at the first newline). A shim it cannot read is refused.
  The native `claude.exe` needs no shim.
- Daemon restart on Windows: no exec, so the daemon releases daemon.lock, starts a replacement with the same
  arguments and environment, and exits.
- Binary: `make panda` / `make panda-release`, or `go build -o panda.exe ./cmd/panda`.

Acceptance:

- AC-P3-1: `GOOS=windows GOARCH={amd64,arm64} go vet ./...` and the 6-target `CGO_ENABLED=0` build pass.
- AC-P3-2: native Windows `go test ./internal/panda/... ./providers/cursorcli/` passes, including
  `TestTryLock` (LockFileEx), `TestShellRunsGitBash`, `TestShellFailsFastWithoutGitBash`, and
  `TestTrackAndSignalGroupKillTree` (Job Object kills a `sleep` grandchild).
- AC-P3-3: `TestLayer1Blocks` blocks POSIX absolute paths (`rm /etc/hosts`, `touch /c/Windows/...`,
  `cat /c/Users/me/.ssh/id_rsa`) on every OS.
- AC-P3-4: `TestParseShim` / `TestCursorShim` (every OS) and `TestLiveCursorShim` (`PANDA_LIVE=1`, Windows with
  the Cursor CLI installed) resolve the shims.
- AC-P3-5: the full Linux suite `go test ./...` still passes.

### Phase 4: brand (done)

- AC-P4-1: `internal/panda/brand` tests: the color logo is 6 lines of half-blocks in the 240/255/250/233
  palette, each ending in `\x1b[0m`, with `P Λ N D Λ` on line 3 and the tagline on line 4; the `NO_COLOR` logo has
  no escape codes.
- AC-P4-2: `cmd/panda` `TestPandaHelp`, `TestPandaVersion`, `TestPandaSelfUpdateOff`: help and `--version` say
  `panda` and name no `panda <command>`; `panda update` exits 1 and the updater is unsupported.
- AC-P4-3: `internal/panda/home` tests: `PANDA_HOME` > `~/.panda` > the legacy pre-2.0 home with a notice
  (2.0: the legacy env name is read by `home.Apply`, spec 84).
- AC-P4-4: guard layer 1 allows `~/.panda/spill` and the legacy home's spill and still blocks
  `~/.panda/config.toml`.

### Guard path fix (2026-12-08)

- AC-G-1: `TestLayer1WindowsPaths` (runs on every host through `windowsHost`): `sed -i` and `cd` with
  `C:/…`, `C:\…`, `c:/…`, `/c/…`, or a bare `D:` outside the workspace are blocked, as is `edit_file` with
  those forms; the same forms inside the workspace or the spill folder pass.
- AC-G-2: `TestLayer1ShellVars`: `$NAME`/`${NAME}` set in the command, from the environment, or unset are
  checked after expansion; `$PWD`, positional parameters, and an environment path list pass.

### MCP idle timeout fix (2026-12-08)

Claude Code aborted panda tool calls that sent nothing for 300 s ("MCP server … tool "task" sent no response or
progress for 300s"), which cut long `task` delegations and `mcp_manage add`.

- AC-T-1: the `--mcp-config` from `runtime/mcphost.Host.Open` sets the panda server's `"timeout"` to
  `ToolIdleTimeout` (30 min, in ms); `TestHostRejectsMissingToken` asserts it. A call silent for longer still aborts.

### Later hardening

- Layer 1 resolves symlinks. Recursive `grep`/`rg` gets an implicit secret exclude (today: recursive `grep` goes
  to the judge, and the `rg` flags that skip `.gitignore` are blocked).
- Judge decisions are written to the session log as approval events, so the dashboard shows them.
- Upstream hardline on Windows (see Known limits).
