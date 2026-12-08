# Design: Panda Ramen hard fork and rebrand

- **Tracker / Ticket**: `Unassigned`
- **Requirements**: [requirements.md](requirements.md)
- **API contract**: [api-contract.md](api-contract.md)
- **Requirements revision**: 3
- **Contract revision**: 1
- **Requirements status**: Approved
- **Contract status**: Approved
- **Status**: Approved <!-- Draft | Approved -->
- **Design revision**: 2

## Architecture References & Decision Scan

| Topic | Existing authority | Decision location | Action |
|---|---|---|---|
| Fork model | `CLAUDE.md` surgical fork rule; `panda-harness-v1.md` wiring table | [ADR 0024](../../adr/0024-hard-fork-panda-ramen.md) | new ADR: hard fork, cherry-pick only |
| Public contract | `api-contract.md` | spec | update (renames only) |
| Persistence & ownership | `store/module.go:22`, `config/profile.go:27` (`lana.db`) | `internal/panda/home` | local: one-time rename at start-up |
| State & concurrency | `cmd/lana/daemon.go:951-977` (`daemon.lock`), `internal/panda/osfile` | `internal/panda/home` | reuse `osfile.TryLock` / `osfile.Unlock` |
| Security & auth | web auth lanes (headers, cookie) | `web/` | reuse; names change only |
| OS-specific code | `internal/panda/proc`, `internal/panda/osfile` | unchanged | reuse |

## Visual Architecture Check & Feature-Local Views

Start-up order in `cmd/panda/main.go` `main()`:

```mermaid
sequenceDiagram
  participant M as main()
  participant H as home.Apply
  participant G as home.Migrate
  participant C as command
  M->>H: resolve home; copy LANA_HOME/LOG/SHARE_HISTORY to PANDA_* when unset; unset LANA_*
  H-->>M: legacy-home notice or ""
  M->>G: Migrate(home) unless version/help/daemon stop
  G->>G: panda.db exists? -> done (notice if lana.db also exists)
  G->>G: lana.db exists? TryLock(daemon.lock)
  alt lock busy
    G-->>M: ErrDaemonRunning
    M-->>M: print API-PRM-006 notice, exit 1
  else lock free
    G->>G: rename lana.db-wal, lana.db-shm, then lana.db; logs/lana.log
    G->>G: Unlock(daemon.lock)
    G-->>M: notice "moved lana.db to panda.db"
  end
  M->>C: dispatch
```

Rename order (`-wal`, `-shm`, then the main file last) satisfies AC-PRM-012. `panda.db` appears only after
its WAL sits beside it, so SQLite never opens `panda.db` with the WAL still named `lana.db-wal`. After a
crash, `lana.db` still exists and `panda.db` does not, so the next start renames what is left. A missing
file in the list is skipped.

## Proposed Design

### Components / Modules

- **Mechanical sweep (one-off script, not committed):** a Perl pass over every tracked text file, run once
  from the scratchpad.
  1. In `go.mod` and `*.go`: `github.com/ridhomujizat/lana-harness` → `github.com/danielpanda/panda-ramen`.
  2. Everywhere: `lana-harness` and `panda-harness` → `panda-ramen`.
  3. `lana` → `panda` where the previous character is not a letter. Two exceptions count as boundaries:
     `\n`/`\t` escapes and `%XX` URL escapes, as in `"## lana tools\nlana's"` and `%3Dlana`.
  4. `Lana` → `Panda` (case-sensitive) and `LANA` → `PANDA` where the previous character is not an
     uppercase letter. This covers camelCase such as `isDefaultLanaHome`.
  5. Excluded paths: `internal/panda/home/`, `web/dist/` (rebuilt), and binary files (`git grep -I`). Lines
     that hold both `lana` and `panda` before the sweep are listed first and fixed by hand. These are
     legacy pairs such as `{"PANDA_HOME", "LANA_HOME"}` in `internal/panda/guard/paths.go:136` and
     `isDefaultLanaHome`, which accepts both homes; a blind sweep would turn them into duplicates.
  6. Paths: every `git ls-files` path matching `lana` is moved with `git mv` to the path from rules 2–4.
     This includes `cmd/lana` → `cmd/panda`, `cmd/lana-eval` → `cmd/panda-eval`, root `lana_*.go` →
     `panda_*.go`, `apps/macos/LanaMenu` → `PandaMenu`, and the ADR 0020 filename.
  The root `package lana` becomes `package panda`. No `internal/panda/*` package is named `panda`, so
  the name does not collide.
- `internal/panda/home`:
  - `Apply()` keeps its precedence and adds a legacy table `{HOME, LOG, SHARE_HISTORY}`. For each name,
    when `PANDA_<X>` is empty and `LANA_<X>` is set, it sets `PANDA_<X>`, then always unsets `LANA_<X>`.
    `Apply()` no longer sets `LANA_HOME`. These are the only `LANA_*` reads in Go.
  - New `Migrate(dir string) (notice string, err error)` holds the logic from the sequence above. It
    returns `ErrDaemonRunning` when `daemon.lock` is busy. Lock and rename go through `osfile` and `os`;
    there is no OS-specific code in `home`.
- `cmd/panda/main.go`: call `home.Migrate` right after `home.Apply`, except for `version`, `--version`,
  `help`, `-h`, and `daemon stop`. On `ErrDaemonRunning`, print the API-PRM-006 line and exit 1.
- `tools/permission/hardline.go:771`: the protected database prefixes become `panda.db`, `knowledge.db`,
  and the legacy `lana.db`. The legacy name is an allowlisted line, so an agent cannot delete a database
  that has not been migrated yet.
- `internal/claudemcp`: `MarkerName = ".panda-mcp-mirror-v1"` and `DisplacedName =
  ".panda-mcp-displaced.json"`. New unexported `legacyMarker`/`legacyDisplaced` constants hold the
  `.lana-` names. `Mirror` calls `adoptLegacy` under the account lock: when only a legacy file exists, it
  is renamed to the new name. A rename is a read of the legacy name, a write of the new name, and a delete
  of the legacy file in one step, and the adoption check then sees the marker. A failed rename returns an
  error, so the account is left untouched.
- `runtime/mcphost/host.go:35`: `ServerName = "panda"` (from the sweep). The prompt text in
  `agent/external.go:312-324` and guard layer 2's `mcp__panda__task`/`task_continue` follow from the
  sweep. Tests assert the new prefix.
- `internal/panda/brand`:
  - `Base = "lana-harness"` and `Version = "2.0.0"`. `VersionLine` renders `fork of lana-harness <v>`.
  - `UpdateCommand = "git pull && go build -trimpath -o panda ./cmd/panda"`. `SelfUpdateOff` names only
    that command.
  - `Tagline = "ramen-shop coding agent"` (Q-003).
- `internal/panda/brand/legacyname_test.go` (new):
  - `TestNoLegacyName` scans `git ls-files` (tracked files only, so untracked secrets are never read).
    It skips files with a NUL byte in their first 8 KiB and applies the sweep's boundary rule, with any
    backslash escape (`\n`, `\b`, ...) counting as a boundary.
  - The allowlist is a slice of `{path, line substring, reason}`. A hit passes only when its line holds
    the substring. Substring `*` and a folder path ending in `/` are used only for spec 84, ADR 0024,
    and the test file, which describe the rename.
  - `TestNoLegacyNameAllowlist` fails on an entry that matches nothing.
  - The name avoids a camelCase `Lana`, which the rule itself would flag.
- `web/ui`: the sweep renames headers, the cookie, and storage keys. `npm ci && npm run build` in
  `web/ui` regenerates `web/dist`.
- `apps/macos`: the sweep and `git mv` handle the rename. `install-app.sh` step 4 handles the old plist
  (`${label/panda/lana}`):
  - When the old plist exists and no new plist does, it copies the old one to the new name and sets
    `Label`.
  - Then it moves the old plist to the backup folder as `<old>.plist.pre-panda`.
  - The closing hint names `launchctl bootout gui/$uid/<old label>; launchctl bootstrap gui/$uid
    <new plist>`.
  - `--no-launchd` skips all of it.
- `install.sh` and `.github/workflows/release.yml`: the sweep renames them. `install.sh` adds the
  `PANDA_X:-${LANA_X:-default}` fallback for its four variables.
- Docs:
  - The sweep covers all of `docs/`, `README.md`, and `CHANGELOG.md`.
  - `git mv docs/specs/panda-harness-v1.md docs/specs/panda-ramen-v1.md`. Its wiring and keep-list
    sections get a "Historical (pre-2.0 surgical fork)" banner that links here.
  - `CLAUDE.md` is rewritten per AC-PRM-024. The README attribution line goes on the allowlist.
- Ramen display (REQ-PRM-009, blocked on Q-001–Q-003):
  - `docs/GLOSSARY.md` (new).
  - `Sidebar.tsx` labels and page headings.
  - `help()` in `cmd/panda/main.go`, the TUI banner in `channels/cli/tui`, and README section names.
  - No config, CLI, tool, or JSON identifiers change.

### Contract Implementation Map

| Operation | Client / Handler module | Error & retry mapping |
|---|---|---|
| `API-PRM-001` | `go.mod`, every importer (sweep rule 1) | build fails on any missed import |
| `API-PRM-002` | `cmd/panda`, `cmd/panda-eval`, `Makefile`, `flake.nix` | — |
| `API-PRM-003` | `internal/panda/brand.VersionLine` | — |
| `API-PRM-004` | `internal/panda/home.Apply`; `install.sh` | — |
| `API-PRM-005` | `internal/panda/home.Migrate`; `internal/claudemcp` | rename error → returned, command exits 1, nothing deleted |
| `API-PRM-006` | `cmd/panda/main.go` + `home.ErrDaemonRunning` | exit 1, no retry |
| `API-PRM-007` | `runtime/mcphost/host.go`, `agent/external.go`, `internal/panda/guard` | — |
| `API-PRM-008` / `009` | `web/*.go`, `web/ui/src` | missing header → existing 401/403 paths |
| `API-PRM-010` | `apps/macos` install step | old agent missing → ignored |
| `API-PRM-011` | `install.sh`, `.github/workflows/release.yml` | — |
| `API-PRM-012` | `internal/panda/brand`, `cmd/panda/update*.go` | exit 1 |

## Requirement Traceability & Acceptance Verification Map

| Requirement / AC | Design component | Verification method |
|---|---|---|
| `AC-PRM-001`, `002` | sweep + `git mv` | `go list -m`; `go build ./cmd/...`; `git ls-files \| grep -i lana` = allowlisted only |
| `AC-PRM-003` | `brand` | `brand_test.go`, `cmd/panda/panda_brand_test.go` `TestPandaVersion` |
| `AC-PRM-004`, `005` | `legacyname_test.go` | `go test ./internal/panda/brand -run TestNoLegacyName` (red before sweep, green after) |
| `AC-PRM-006` | `web/dist` rebuild | `TestNoLegacyName` covers `web/dist` |
| `AC-PRM-007`, `008`, `009`, `014` | `home.Apply` | `home_test.go` table: PANDA only, LANA only, both, neither; LANA unset after Apply |
| `AC-PRM-010`, `011`, `012` | `home.Migrate` | `home_test.go`: full rename, lock busy, both exist, crash after wal/shm |
| `AC-PRM-013` | `claudemcp` | `claudemcp_test.go`: legacy marker read, new marker written, legacy deleted |
| `AC-PRM-015` | `mcphost`, `agent/external.go`, guard | existing tests updated to `mcp__panda__`; `guard_test.go` layer 2 `mcp__panda__task` |
| `AC-PRM-017`, `018` | `web` | `go test ./web/...`; `npm test` in `web/ui` |
| `AC-PRM-019`, `020` | `apps/macos` | `swift build` + `swift test` on macOS (not runnable on the Windows host; record as pending) |
| `AC-PRM-021`, `022`, `023`, `024` | docs | `TestNoLegacyName`; link check `grep -rn 'lana' docs` = allowlisted only; manual read of `CLAUDE.md` |
| `AC-PRM-025`, `026`, `027` | ramen display | `shell.test.tsx` labels; `TestPandaHelp`; manual dashboard check |
| `AC-PRM-028` | `brand`, `cmd/panda/update*.go` | `TestPandaSelfUpdateOff` |
| `AC-PRM-029` | `install.sh`, `release.yml` | `bash -n install.sh`; `grep panda- release.yml` |

## Risks, Tradeoffs & Blocking Design Questions

- **No upstream merges.** After the sweep, every upstream file differs, so `git merge upstream/development`
  conflicts everywhere. Fixes come in by `git cherry-pick`, a fix of the import path and names, then
  `TestNoLegacyName`. This is accepted in ADR 0024.
- **The sweep can change meaning.** Upstream docs that describe the history of `lana` features now say
  `panda`. This is accepted: the owner chose a full rename. Words with `lana` as a substring
  (`explanation`, `bulanan`, `celana`) are protected by the boundary rule and checked by a dry-run diff
  count before writing.
- **Mixed versions break remote nodes.** A remote node on a pre-fork build cannot talk to a 2.x node
  (API-PRM-008). There is a single owner and both ends are rebuilt together.
- **The macOS app is not verifiable on this host.** The Windows host cannot build Swift, so AC-PRM-019
  and AC-PRM-020 stay `Pending` until a macOS run.
- **The full diff is huge** (~1,240 files). The sweep commit holds only the mechanical change and is
  reviewed by its dry-run report: counts per rule, plus every hand-fixed line. Logic changes come in
  separate commits.

Blocking design questions: none.

## Approval

- [x] Requirements and applicable API contract are Approved and revision-pinned above.
- [x] Architecture Decision Scan and Visual Architecture Check are complete.
- [x] Required ADRs and durable diagrams exist and match.
- [x] Every requirement maps to a design component and every AC has a verification method.
- [x] Blocking Design Questions is `None`, and no observable behavior exists only in design.
- **Approved by**: danielpanda
- **Approved at**: 2026-12-08
