# panda-harness

Surgical fork of `lana-harness` (remote `upstream`). Read `docs/specs/panda-harness-v1.md` before changing panda
code.

## Surgical fork rule

- Put panda logic in `internal/panda/<pkg>/`. Upstream packages get thin, nil-safe hooks only.
- Every upstream file panda touches is listed in the spec's "Upstream wiring points" table. A new hook adds a row
  there in the same change.
- Keep the Go module path `github.com/ridhomujizat/lana-harness`, so `git merge upstream/development` stays clean.
- `internal/panda` must not import `tools/permission`. That package imports `guard`, so it would be an import cycle.
- Use the standard library and the modules already in `go.mod`. Justify any new dependency in the spec.
- Use lana's native workflow (skills, memory, subagents, router). Do not add a panda ticket, worktree, or brief
  runner.
- Brain: Claude Code running `claude-opus-5-5` with `reasoning_effort = "high"`. Tool-calling executor: GLM
  through the `openai_compat` provider. Judge and read-only router target: Grok through the Cursor CLI (`agent`).
  Do not enable DeepSeek, Command Code, or Antigravity in `configs/panda.example.toml`.

## Code implementation

The main session writes the code directly. There is no delegated implementer.

## Build and test

Targets: Linux, macOS, and native Windows 11 (Git Bash is the only shell there). OS-specific code goes in
`internal/panda/proc` or `internal/panda/osfile` (`_unix.go` / `_windows.go`); upstream files call those helpers,
never `syscall.Kill`, `Setpgid`, `Setsid`, `Flock`, or `syscall.Exec` directly. The full upstream suite assumes
Unix (`sh`, `/etc`), so run it on Linux:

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
cross-build of `GOOS={linux,darwin,windows} GOARCH={amd64,arm64} go build ./cmd/...`.

## Safety

- Never read or print `.env`, `~/.ssh`, `~/.aws`, `~/.gnupg`, `*.pem`, or `*.key`. Refer to secrets by variable name
  only (`GLM_API_KEY`, `CURSOR_API_KEY`).
- Never run `rm -rf`, `git push --force`, `git reset --hard`, or `git clean -fdx`.
- If a build or test fails 3 times in a row on the same error, stop and report the root cause.
