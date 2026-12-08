# 0024. Hard-fork lana-harness as Panda Ramen and port upstream fixes by cherry-pick

- **Status**: Accepted
- **Date**: 2026-12-08
- **Deciders**: danielpanda
- **Related ADRs**: none superseded in this folder; replaces the surgical fork rule of
  [panda v1](../specs/panda-ramen-v1.md) and the project `CLAUDE.md`
- **Spec**: [84](../specs/84-panda-ramen/requirements.md)

## Context

panda started as a surgical fork. All panda logic lived in `internal/panda/`. Upstream files got thin,
nil-safe hooks listed in a wiring table, and the Go module path, `cmd/lana`, `LANA_*` env names,
`lana.db`, and the `mcp__lana__` tool prefix stayed upstream names, so `git merge upstream/development`
stayed clean.

The owner now wants a product of their own, **Panda Ramen**, with no `lana` name left in code, commands,
env, data files, wire names, UI, or docs, and with ramen-shop language in user-facing text. About 6,900
occurrences in about 1,240 files make that incompatible with merge-based upstream tracking.

### Scope Boundary & Non-Goals

- In scope: names, paths, the module path, wire names, display text, and the fork workflow.
- Not in scope: behavior changes, config key or CLI command renames, and git history rewrites.

## Decision

1. The Go module becomes `github.com/danielpanda/panda-ramen`. The binary stays `panda` and is built from
   `./cmd/panda`.
2. Every `lana` name becomes `panda`. The exceptions are one attribution line, read-only legacy
   fallbacks (`LANA_HOME`/`LOG`/`SHARE_HISTORY`, `~/.lana`, a one-time `lana.db` → `panda.db` rename,
   and `.lana-` MCP mirror markers), and the `upstream` remote URL in the fork instructions.
3. The `upstream` remote stays for reference. Upstream fixes are ported by `git cherry-pick`, followed by
   a fix of the names and a run of `TestNoLegacyName`. `git merge upstream/development` is no longer supported.
4. `TestNoLegacyName` (`internal/panda/brand`) enforces rule 2 with an allowlist of `{path, line substring,
   reason}` entries.
5. The surgical-fork wiring table and the "kept as lana" list in panda v1 become historical.
   `internal/panda/` stays where it is; there is no need to move it.

## Consequences

### Positive (Benefits)
- One name everywhere. `mcp__panda__*` tools, `PANDA_*` env, and `panda.db` match the binary and the docs.
- The brand and ramen display language can change freely without merge cost.

### Negative & Tradeoffs (Costs)
- Upstream improvements need a manual cherry-pick and rename. Large upstream refactors may not port.
- One forced re-sign-in on the dashboard. A remote node on a pre-fork build cannot talk to a 2.x node.
- The sweep commit touches about 1,240 files, so it is reviewed by its dry-run report, not line by line.

## Alternatives Rejected

- **Rename only the user-visible surface (keep the module path, env, DB, MCP name):** this keeps merges
  cheap, but the owner explicitly rejected it on 2026-12-08.
- **Alias layer (accept both `lana` and `panda` everywhere):** it doubles every name and is ongoing code
  to maintain for a single-owner install. Only the four legacy reads in Decision 2 are kept.

## Rollout & Migration Plan

1. Land spec 84 tasks T-001 to T-010 on `panda/main`. Each logic change is its own commit, and the sweep
   is one mechanical commit.
2. The owner stops the running daemon, builds `./cmd/panda`, and starts it. `home.Migrate` renames
   `lana.db*`.
3. Owner actions outside the repo: rename the GitHub repository to `panda-ramen`, update `origin`, and
   optionally rename the local checkout folder.
4. Rollback: check out the commit before the sweep and rename `panda.db*` back to `lana.db*` by hand.
   Session data is not rewritten, only renamed.
