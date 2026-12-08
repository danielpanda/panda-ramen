# panda-ramen

Panda Ramen: the `panda` coding agent. It is a hard fork of `lana-harness` (remote `upstream`, ADR 0024). Read
`docs/specs/panda-ramen-v1.md` and `docs/specs/84-panda-ramen/` before changing panda code, and
`docs/GLOSSARY.md` for the ramen display terms.

## Fork rules

- Go module `github.com/danielpanda/panda-ramen`; the binary is `panda` (`panda.exe`), built from `./cmd/panda`.
- No `lana` name in code, paths, env, wire names, UI, or docs. `internal/panda/brand` `TestNoLegacyName` enforces it;
  its allowlist holds only the attribution and the read-only legacy fallbacks (spec 84 REQ-PRM-002).
- Upstream fixes come in by `git cherry-pick` from `upstream`, then a fix of the import path and names, then
  `TestNoLegacyName`. Never `git merge upstream/development`.
- Ramen terms are display text only (CLI help, TUI, dashboard labels, docs). Config keys, CLI subcommands, tool
  names, JSON fields, and error codes keep their plain names.
- Panda-specific packages stay in `internal/panda/<pkg>/`. `internal/panda` must not import `tools/permission`:
  that package imports `guard`, so it would be an import cycle.
- Use the standard library and the modules already in `go.mod`. Justify any new dependency in a spec.
- Use panda's native workflow (skills, memory, subagents, router). Do not add a panda ticket, worktree, or brief
  runner.
- Brain: Claude Code running `claude-opus-5-5` with `reasoning_effort = "high"`. Tool-calling executor: GLM
  through the `openai_compat` provider. Judge and read-only router target: Grok through the Cursor CLI (`agent`).
  Do not enable DeepSeek, Command Code, or Antigravity in `configs/panda.example.toml`.

## Code implementation

The main session writes the code directly. There is no delegated implementer.

## Build and test

Targets: Linux, macOS, and native Windows 11 (Git Bash is the only shell there). OS-specific code goes in
`internal/panda/proc` or `internal/panda/osfile` (`_unix.go` / `_windows.go`); other packages call those helpers,
never `syscall.Kill`, `Setpgid`, `Setsid`, `Flock`, or `syscall.Exec` directly. The full suite assumes Unix (`sh`,
`/etc`), so run it on Linux:

```sh
# Linux / macOS / WSL2 (Nix optional: nix develop -c <cmd>)
CGO_ENABLED=0 go test ./internal/panda/... ./providers/cursorcli/ ./tools/permission/
CGO_ENABLED=0 go test ./...
CGO_ENABLED=0 go build ./cmd/...

# Windows host: native panda tests, then the full suite in Docker
CGO_ENABLED=0 go test ./internal/panda/... ./providers/cursorcli/
docker run --rm -v "$PWD:/src" -v panda-gomod:/go/pkg/mod -w /src -e CGO_ENABLED=0 golang:1.26 go test ./...
```

Before a commit, run the panda tests, the full `go test ./...` on Linux, `GOOS=windows go vet ./...`, and a
cross-build of `GOOS={linux,darwin,windows} GOARCH={amd64,arm64} go build ./cmd/...`. After a change under
`web/ui`, run `npm test` and `npm run build` there and commit the rebuilt `web/dist`.

## Safety

- Never read or print `.env`, `~/.ssh`, `~/.aws`, `~/.gnupg`, `*.pem`, or `*.key`. Refer to secrets by variable name
  only (`GLM_API_KEY`, `CURSOR_API_KEY`).
- Never run `rm -rf`, `git push --force`, `git reset --hard`, or `git clean -fdx`.
- If a build or test fails 3 times in a row on the same error, stop and report the root cause.
