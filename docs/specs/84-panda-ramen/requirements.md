# Requirements: Panda Ramen hard fork and rebrand

- **Tracker / Ticket**: `Unassigned`
- **Status**: Approved <!-- Draft | Approved -->
- **Revision**: 4
- **Owner**: `danielpanda / panda-ramen`
- **PRD references**: owner decisions 2026-12-08 (this conversation): full hard fork, module
  `github.com/danielpanda/panda-ramen`, auto-migrate + `LANA_*` fallback, keep `upstream` remote for
  cherry-picks, ramen terms in display text and docs only, glossary approved as listed in REQ-PRM-009.
- **API contract**: [api-contract.md](api-contract.md) — `Required` (CLI build path, env names, MCP tool
  prefix, HTTP headers, cookie and storage keys change)
- **Related ADRs**: [ADR index](../../adr/README.md) — [0024](../../adr/0024-hard-fork-panda-ramen.md)
  (new); supersedes the surgical fork rule of [panda v1](../panda-harness-v1.md)
- **Related diagrams**: [Diagram index](../../diagram/README.md) — none

## Source Material

| Source | Reference | Used for |
|---|---|---|
| Codebase | `CLAUDE.md:1-20` @ `473271a` | Surgical fork rule and module path rule this spec replaces |
| Spec | `docs/specs/panda-harness-v1.md:65-85` @ `473271a` | Phase 4 brand hooks and the "kept as lana on purpose" list |
| Codebase | `go.mod:1`, `cmd/lana/`, `cmd/lana-eval/`, root `lana_*.go` (82 files) | Module path, command dirs, root package name |
| Codebase | `internal/panda/brand/brand.go:14-36` | `Name`, `Base`, `Tagline`, `Version`, `UpdateCommand`, `SelfUpdateOff`, `VersionLine` |
| Codebase | `internal/panda/home/home.go:12-44` | `PANDA_HOME` > `LANA_HOME` > `~/.panda`, legacy `~/.lana` notice |
| Codebase | `runtime/mcphost/host.go:35` | `ServerName = "lana"`, tool prefix `mcp__lana__` |
| Codebase | `runtime/claudecode/process.go:111-154` | MCP server name reaches Claude Code per run through `--strict-mcp-config` + `--mcp-config`; no account file stores it |
| Codebase | `internal/claudemcp/claudemcp.go:35-38` | Marker files `.lana-mcp-mirror-v1`, `.lana-mcp-displaced.json` in Claude Code account dirs |
| Codebase | `git grep` audit @ `473271a` | 6,871 `lana` hits in 1,239 files; 22 `LANA_*` names; `lana.db`, `logs/lana.log`; headers `X-Lana-*`, `x-lana-*`; cookie `lana_session`; storage keys `lana.*`; bundle ids `dev.lana.*`; 198 files with `lana` in the path |
| Codebase | same audit | Words that contain `lana` but are not the name: `explanation(s)`, `bulanan`, `celana` |
| Owner state | `~/.panda/` listing 2026-12-08 | Live `lana.db` (+ `-wal`, `-shm`); `config.toml` names `lana` in comments only; no `logs/lana.log` |
| Codebase | `install.sh:2-25`, `.github/workflows/{ci,release}.yml` | Release artifacts `lana-<os>-<arch>`, `LANA_REPO` default `ridhomujizat/lana-harness` |
| Codebase | `web/ui/src/app/Sidebar.tsx:90-141` | Dashboard navigation labels |
| Codebase | `internal/knowledge/vault.go:1`, `README.md:344-376` | Knowledge vault is a plain Obsidian-compatible folder |

## Purpose

panda stops tracking `lana-harness` as a merge upstream and becomes its own product, **Panda Ramen**. No
`lana` name is left in code, commands, environment, data files, wire names, UI, or docs, except the
attribution to the original project and the read-only fallbacks that keep an existing install working.
User-facing text speaks the language of a ramen shop, while config keys, CLI commands, tool names, and
JSON fields keep their plain names so existing configs and scripts still work.

## Actors & Scope

### Included
- The owner who builds panda from source on Windows 11, macOS, or Linux.
- An existing install: `~/.panda` (or legacy `~/.lana`) with `lana.db` and `LANA_*` variables set.
- Claude Code, the Cursor CLI, and GLM agents that call panda's tools over MCP.
- The web dashboard, the CLI and TUI, Telegram, the macOS menu bar app, and the docs.

### Excluded
- Renaming config keys (`[agents]`, `[router]`, `[knowledge]`, ...), CLI subcommands, tool names
  (`read_file`, `task`, ...), or JSON field names to ramen words.
- Publishing GitHub releases, renaming the GitHub repository, renaming the local checkout folder, and
  changing the `origin` remote. These are owner actions; this spec only states the target names.
- Rewriting git history.
- Fixing the open guard `sed -i` bypass, the MCP `task` timeout, skill activation, or the agent
  conversions from the 2026-12-08 migration report. They get their own specs.
- Translating `docs/USER_GUIDE.md` (Indonesian) into English.

## Business Rules

### REQ-PRM-001: Module and command identity

- `AC-PRM-001`: `go list -m` prints `github.com/danielpanda/panda-ramen`, and no `.go` file imports
  `github.com/ridhomujizat/lana-harness`.
- `AC-PRM-002`: `go build ./cmd/panda` builds the panda binary, and `go build ./cmd/panda-eval` builds the
  eval tool. `cmd/lana` and `cmd/lana-eval` no longer exist. The root package is named `panda`, and no
  tracked file path contains `lana` (case-insensitive) except the legacy-compat files that REQ-PRM-002
  allows.
- `AC-PRM-003`: `panda --version` prints `panda <version> (fork of lana-harness <upstream version>[, ...])`.
  `<version>` is `2.0.0` or later.

### REQ-PRM-002: No lana names

- `AC-PRM-004`: an automated test fails when a tracked text file holds the token `lana`, `Lana`, or `LANA`
  at a name boundary. A boundary is the start of a word, a non-letter, or a camelCase hump. Words where
  `lana` is only a substring, such as `explanation`, `bulanan`, and `celana`, do not count.
- `AC-PRM-005`: the test allows the name only in a fixed allowlist: the attribution line
  (REQ-PRM-008), the legacy fallbacks of REQ-PRM-003 and REQ-PRM-004, and the `upstream` remote URL in the
  fork instructions. Every allowlist entry is a file path plus a reason.
- `AC-PRM-006`: the generated `web/dist` bundle is rebuilt from the renamed sources and passes the same
  test.

### REQ-PRM-003: Environment variables

- `AC-PRM-007`: every environment variable named `LANA_<X>` is now named `PANDA_<X>`. This covers
  `PANDA_HOME`, `PANDA_LOG`, `PANDA_SHARE_HISTORY`, `PANDA_WORKBENCH_*`, `PANDA_RESTART_LOCK_FD`,
  `PANDA_UPDATE_*`, the install script variables, and the test-only variables.
- `AC-PRM-008`: for the owner-set variables, a value in `LANA_<X>` is used when `PANDA_<X>` is unset or
  empty. The owner-set variables are `HOME`, `LOG`, `SHARE_HISTORY`, and the install script's `VERSION`,
  `INSTALL_DIR`, `REPO`, and `FROM_DIR`. `PANDA_<X>` wins when both are set.
- `AC-PRM-009`: panda exports only `PANDA_*` names to child processes. Processes panda starts itself never
  read `LANA_*`.

### REQ-PRM-004: Existing data keeps working

- `AC-PRM-010`: on start, when `<home>/panda.db` does not exist and `<home>/lana.db` does, panda renames
  `lana.db`, `lana.db-wal`, and `lana.db-shm` to the `panda.db` names. It does the same for
  `logs/lana.log` to `logs/panda.log`. Sessions, memory, and history that existed before stay readable.
- `AC-PRM-011`: when another panda process holds `daemon.lock`, panda does not rename any file. It
  prints a one-line notice to stop the running daemon, and the command exits non-zero without opening
  either database. `panda version` and `panda help` still work. (Revision 4: panda has no `daemon stop` command; a daemon stops with Ctrl+C, its service, or its scheduled task.)
- `AC-PRM-012`: a rename that stops halfway, for example after a crash, completes on the next start.
  Either way, panda never opens `panda.db` while a `lana.db-wal` with unapplied frames sits beside
  `lana.db`.
- `AC-PRM-013`: the Claude Code MCP mirror marker files keep working. When `.panda-mcp-mirror-v1` or
  `.panda-mcp-displaced.json` is missing and the legacy `.lana-` name exists, panda reads the legacy name.
  It always writes the `.panda-` name.
- `AC-PRM-014`: the legacy home `~/.lana` and `LANA_HOME` still resolve as described in panda v1
  AC-P4-3, with the same notice.

### REQ-PRM-005: MCP server name

- `AC-PRM-015`: panda's own MCP server is named `panda`. Claude Code and the Cursor CLI see its tools as
  `mcp__panda__<tool>`. The added system prompt and every guard rule that names the server use
  `mcp__panda__`.
- `AC-PRM-016`: withdrawn in revision 1. No owner config names `mcp__lana__` (checked 2026-12-08), so a
  rule with that name simply stops matching. No alias code is added.

### REQ-PRM-006: Web and remote identity

- `AC-PRM-017`: the dashboard and server use the HTTP headers `X-Panda-CSRF`, `X-Panda-Token`,
  `X-Panda-Local-Secret`, `X-Panda-Served-By`, `x-panda-node`, and `x-panda-calendar`. The cookie is
  `panda_session`, and browser storage keys start with `panda.`.
- `AC-PRM-018`: after the upgrade, the owner signs in once more, because the old `lana_session` cookie is
  no longer read. Theme and panel preferences reset to their defaults once. No storage-key migration code
  is added.

### REQ-PRM-007: macOS menu bar app

- `AC-PRM-019`: the Swift package, targets, and app are named `PandaMenu`, `PandaMenuCore`, and
  `Panda.app`. Bundle and launchd identifiers start with `dev.panda.`.
- `AC-PRM-020`: installing or updating the menu bar app moves an existing `dev.lana.daemon` launch agent
  plist to the backup folder, so launchd never starts two daemons. When no `dev.panda.daemon` plist
  exists yet, the old plist seeds it, keeping the owner's settings. The install never stops a running
  daemon (the script's own rule), so it prints the `launchctl bootout` of the old label and the
  `bootstrap` of the new plist. (Revision 3: the install script does not load agents.)

### REQ-PRM-008: Documentation, specs, ADRs, and attribution

- `AC-PRM-021`: `README.md`, `CHANGELOG.md`, `docs/` (all specs, ADRs, diagrams, and the user guide),
  `CLAUDE.md`, `Makefile`, `flake.nix`, `install.sh`, and `.github/workflows` call the product
  `panda`/Panda Ramen. Files whose names contain `lana` are renamed, and every link to them is updated.
- `AC-PRM-022`: `README.md` has one attribution line that names `lana-harness` by
  `ridhomujizat` as the project Panda Ramen was forked from, with its URL.
- `AC-PRM-023`: `docs/specs/panda-harness-v1.md` is renamed to `docs/specs/panda-ramen-v1.md`. Its
  "upstream wiring points" and "kept as lana" sections are marked historical and point to this spec.
- `AC-PRM-024`: the project `CLAUDE.md` describes the hard fork. It drops the rule to keep the module
  path and merge `upstream/development`. It states that upstream fixes come in by cherry-pick from the
  `upstream` remote, followed by a run of the REQ-PRM-002 test.

### REQ-PRM-009: Ramen display language

- `AC-PRM-025`: `docs/GLOSSARY.md` maps every harness term to its ramen term. At least these rows are
  required (approved 2026-12-08):

  | Harness term | Ramen term |
  |---|---|
  | panda-harness (product) | Panda Ramen (the shop) |
  | daemon up / down | noren up / noren down |
  | default agent (Opus brain) | Taishō (head chef) |
  | GLM executor agent | line cook |
  | Grok judge / reviewer | ajimi (taster) |
  | subagent task | order ticket |
  | router | the pass (expediter) |
  | combo (fallback chain) | set menu |
  | `background_model` | prep cook |
  | skills | recipes |
  | tools | utensils |
  | MCP servers | suppliers |
  | session | bowl |
  | channels: CLI / web / Telegram | counter / dining room / delivery |
  | workspace | station |
  | knowledge vault | stockpot |
  | nightly consolidation | overnight simmer |
  | knowledge inbox / journal | delivery dock / prep notes |
  | memory | tare (house sauce) |
  | compaction | reduction |
  | guard funnel | health inspector |
  | approvals | chef's sign-off |
  | web dashboard | front of house |
  | agents | kitchen crew |
  | workflows | service line |
  | teams | brigade |
  | rooms | tables |
  | workbench | prep station |
  | schedules / background jobs | slow cooks |
  | history | order book |
  | providers | purveyors |
  | hardline rules | house rules |
  | calendar | calendar (stays plain) |

- `AC-PRM-026`: CLI help, the TUI banner, the dashboard navigation and page headings, and the README use
  the ramen terms. Dashboard navigation items and page headings show the ramen term first, with the
  plain term as a muted subtitle or tooltip (for example "Recipes", subtitle "skills"). CLI help shows
  `recipes (skills)`. Config keys, CLI subcommands, tool names, JSON fields, log lines, and error codes
  keep their plain names. The brand keeps the `P Λ N D Λ` wordmark and the panda-head logo. `Tagline`
  is `ramen-shop coding agent`.
- `AC-PRM-027`: an error or status message that tells the owner to change a config key names the plain
  key, for example `[agents.glm]`, never only the ramen term.

### REQ-PRM-010: Updating a hard fork

- `AC-PRM-028`: self-update stays off. `panda update` exits 1 and prints the build-from-source command
  `git pull && go build -trimpath -o panda ./cmd/panda` (`-o panda.exe` on Windows). The message no longer
  mentions merging `upstream/development`.
- `AC-PRM-029`: `install.sh` and the release workflow name artifacts `panda-<os>-<arch>` and default to
  the repository `danielpanda/panda-ramen`.

## State Matrix & Failure Cases

| State / Condition | Trigger | Observable behavior |
|---|---|---|
| Fresh install, no home | `panda` start | `~/.panda` with `panda.db`; no notice |
| `~/.panda` has `lana.db`, daemon stopped | `panda` start | files renamed to `panda.db*`; sessions intact; one-line notice |
| `~/.panda` has `lana.db`, old daemon running | `panda daemon start` or `panda chat` | nothing renamed; "stop the running daemon" notice; exit non-zero |
| Both `panda.db` and `lana.db` exist | `panda` start | `panda.db` used; `lana.db` left untouched; notice names the leftover file |
| Rename interrupted (`panda.db-wal` present, `lana.db` present) | next start | rename completes; then the database opens |
| `LANA_HOME=/x` only | any command | home is `/x`; children see `PANDA_HOME=/x` |
| `PANDA_HOME=/a`, `LANA_HOME=/b` | any command | home is `/a` |
| browser holds `lana_session` cookie | open dashboard | sign-in page |
| `~/Library/LaunchAgents/dev.lana.daemon.plist` loaded | install menu bar app | old agent unloaded and removed; `dev.panda.daemon` loaded |

## Scenarios

### SC-001: Owner upgrades an existing Windows install
**Given** `~/.panda` holds `lana.db` with past sessions, and no daemon is running
**When** the owner builds `panda.exe` from `./cmd/panda` and runs `panda.exe daemon start`
**Then** `~/.panda/panda.db` holds the past sessions, `lana.db` is gone, and Claude Code turns call
`mcp__panda__task`

### SC-002: Owner forgets to stop the old daemon
**Given** the pre-fork daemon is running and holds `daemon.lock`
**When** the owner runs the new `panda chat`
**Then** panda prints the notice to stop the daemon, exits non-zero, and every `lana.db*` file is
unchanged

### SC-003: A cherry-picked upstream fix brings back a lana name
**Given** a commit cherry-picked from `upstream` adds the string `"lana daemon"`
**When** the owner runs the test suite
**Then** the no-lana test fails and names the file and line

### SC-004: Owner browses the dashboard
**Given** the daemon is running
**When** the owner opens the web dashboard
**Then** navigation shows the ramen labels in the Q-002 format, and Settings still edits `[agents.*]`
keys by their plain names

## Blocking Open Questions

None.

Resolved in revision 2 (owner, 2026-12-08):

| ID | Question | Resolution |
|---|---|---|
| `Q-001` | Ramen terms for the terms the first glossary missed | Proposal accepted; rows added to AC-PRM-025 |
| `Q-002` | Label format | Ramen term first, with the plain term as a subtitle or tooltip; CLI shows `recipes (skills)` (AC-PRM-026) |
| `Q-003` | Brand constants | Keep the wordmark and the logo; Tagline `ramen-shop coding agent` (AC-PRM-026) |

## Requirement Coverage

| Requirement | Acceptance criteria | Source |
|---|---|---|
| `REQ-PRM-001` | `AC-PRM-001`, `AC-PRM-002`, `AC-PRM-003` | `go.mod:1`, `cmd/lana/`, `brand.go:14-36` |
| `REQ-PRM-002` | `AC-PRM-004`, `AC-PRM-005`, `AC-PRM-006` | `git grep` audit @ `473271a` |
| `REQ-PRM-003` | `AC-PRM-007`, `AC-PRM-008`, `AC-PRM-009` | `home.go:12-44`, `install.sh:15-25`, audit of `LANA_*` |
| `REQ-PRM-004` | `AC-PRM-010`, `AC-PRM-011`, `AC-PRM-012`, `AC-PRM-013`, `AC-PRM-014` | `~/.panda` listing, `claudemcp.go:35-38`, panda v1 AC-P4-3 |
| `REQ-PRM-005` | `AC-PRM-015` (`AC-PRM-016` withdrawn) | `mcphost/host.go:35`, `claudecode/process.go:111-154` |
| `REQ-PRM-006` | `AC-PRM-017`, `AC-PRM-018` | audit of headers, cookie, storage keys |
| `REQ-PRM-007` | `AC-PRM-019`, `AC-PRM-020` | `apps/macos/LanaMenu/`, `apps/macos/dev.lana.daemon.plist.in` |
| `REQ-PRM-008` | `AC-PRM-021`, `AC-PRM-022`, `AC-PRM-023`, `AC-PRM-024` | `CLAUDE.md`, `panda-harness-v1.md:65-85` |
| `REQ-PRM-009` | `AC-PRM-025`, `AC-PRM-026`, `AC-PRM-027` | owner decision 2026-12-08, `Sidebar.tsx:90-141` |
| `REQ-PRM-010` | `AC-PRM-028`, `AC-PRM-029` | `brand.go:30-36`, `install.sh`, `release.yml` |

## Approval

- [x] Scope and exclusions are explicit.
- [x] Success, failure, authorization, and state transitions are measurable.
- [x] Every requirement and acceptance criterion has stable IDs and source coverage.
- [x] API contract applicability is explicit.
- [x] Blocking Open Questions is `None`.
- **Approved by**: danielpanda
- **Approved at**: 2026-12-08
