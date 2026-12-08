# API Contract: Panda Ramen hard fork and rebrand

- **Requirements**: [requirements.md](requirements.md)
- **Requirements revision**: 4
- **Requirements status**: Approved
- **Contract revision**: 1
- **Applicability**: `Required`
- **Status**: Approved <!-- Draft | Approved | Not required -->
- **Generated contract**: `Not generated`

Every operation is a rename. No payload, field, status code, or command semantics change. "Old" names
stop working unless the Legacy column says otherwise.

## Operations / Consumed Operations

| Operation ID & Route | Auth / Crypto Lane | Request / Params | Response / Result Codes | Requirements |
|---|---|---|---|---|
| `API-PRM-001` Go module | — | `module github.com/danielpanda/panda-ramen` (was `github.com/ridhomujizat/lana-harness`) | `go list -m` prints the new path | `REQ-PRM-001` |
| `API-PRM-002` Build targets | — | `./cmd/panda` → `panda` / `panda.exe`; `./cmd/panda-eval` → `panda-eval` (was `./cmd/lana`, `./cmd/lana-eval`); `make panda`, `make panda-release` | binary exit codes unchanged | `REQ-PRM-001` |
| `API-PRM-003` `panda --version` | — | — | `panda <v> (fork of lana-harness <upstream>[, commit, date])`; `<v>` ≥ `2.0.0` | `REQ-PRM-001` |
| `API-PRM-004` Environment | — | `PANDA_<X>` for every former `LANA_<X>` (22 names) | Legacy: `LANA_HOME`, `LANA_LOG`, `LANA_SHARE_HISTORY` are read when `PANDA_<X>` is unset or empty, then removed from the process env. `install.sh` reads `LANA_VERSION`, `LANA_INSTALL_DIR`, `LANA_REPO`, `LANA_FROM_DIR` the same way. | `REQ-PRM-003` |
| `API-PRM-005` Home data files | — | `<home>/panda.db{,-wal,-shm}`, `<home>/logs/panda.log`, `<account>/.panda-mcp-mirror-v1`, `<account>/.panda-mcp-displaced.json` | Legacy: `lana.db*` and `logs/lana.log` are renamed once (REQ-PRM-004); the `.lana-` marker names are read when the `.panda-` names are missing, never written | `REQ-PRM-004` |
| `API-PRM-006` Start-up migration refusal | — | any command that opens the store while `lana.db` exists, `panda.db` does not, and `daemon.lock` is held | stderr: `panda: a running daemon still uses the old database in <home>; stop that daemon (Ctrl+C in its window, or its service or scheduled task) and run this again`; exit `1`. `version` and `help` are exempt (panda has no stop command) | `REQ-PRM-004` |
| `API-PRM-007` MCP tool names | Claude Code `--mcp-config`, Cursor CLI MCP config | server name `panda`; tools `mcp__panda__<tool>` (Cursor: `mcp_panda_<tool>`) | was `lana`; no legacy alias | `REQ-PRM-005` |
| `API-PRM-008` Dashboard HTTP headers | existing web auth lanes, unchanged | `X-Panda-CSRF`, `X-Panda-Token`, `X-Panda-Local-Secret`, `x-panda-node`, `x-panda-calendar` (request); `X-Panda-Served-By` (response) | was `X-Lana-*` / `x-lana-*`; no legacy alias; the web UI ships in the same binary | `REQ-PRM-006` |
| `API-PRM-009` Session cookie & browser storage | web sign-in | cookie `panda_session`; storage keys `panda.*` | was `lana_session`, `lana.*`; the old cookie is ignored (sign in once) | `REQ-PRM-006` |
| `API-PRM-010` macOS identifiers | launchd | `dev.panda.daemon`, `dev.panda.daemon.dev`, `dev.panda.menubar{,.dev,.daemon,.test}`; `Panda.app` | install unloads and deletes `dev.lana.daemon` first | `REQ-PRM-007` |
| `API-PRM-011` Release artifacts & installer | — | `panda-<os>-<arch>` (+ `.exe`), checksums file renamed the same way; `install.sh` default repo `danielpanda/panda-ramen` | — | `REQ-PRM-010` |
| `API-PRM-012` `panda update` | — | — | exit `1`; stdout/stderr `brand.SelfUpdateOff` naming `git pull && go build -trimpath -o panda ./cmd/panda` | `REQ-PRM-010` |

## Client & Wire Rules

- Config keys, CLI subcommands and flags, tool names, JSON fields, and error codes are not renamed.
  Ramen terms (REQ-PRM-009) appear in display text only.
- The web UI, the server, and the menu bar app are released together. The contract has no mixed-version
  header negotiation. A remote node on a pre-fork build cannot talk to a 2.x node.
- Scripts must branch on exit codes, never on the text of `API-PRM-006` or `API-PRM-012`.

## Blocking Contract Questions

None.

## Approval

- [x] Requirements are Approved and revision-pinned above.
- [x] Applicability is classified as transport change or `Not required`.
- [x] No business behavior exists only in this file.
- [x] Blocking Contract Questions is `None`.
- **Approved by**: danielpanda
- **Approved at**: 2026-12-08
