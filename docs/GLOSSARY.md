# Panda Ramen glossary

Panda Ramen names its parts after a ramen shop. The ramen term is **display text only**: CLI help, the TUI
banner, dashboard navigation and headings, and the docs. Config keys, CLI subcommands, tool names, JSON fields,
log lines, and error codes keep the plain term, so an error always names the key you edit (for example
`[agents.glm]`). Source: spec 84 [AC-PRM-025](specs/84-panda-ramen/requirements.md).

| Ramen term | Plain term | Config / code name |
|---|---|---|
| Panda Ramen (the shop) | the product | binary `panda` |
| noren up / noren down | daemon running / stopped | `panda daemon`; stop with Ctrl+C or the service or scheduled task |
| front of house | web dashboard | `[web]` |
| Taishō (head chef) | default agent, the Opus brain | `[agents.default]` |
| kitchen crew | agents | `[agents.*]` |
| line cook | GLM executor agent | `[agents.glm]` |
| ajimi (taster) | Grok judge and reviewer | `[agents.grok]`, guard judge |
| brigade | teams | `[teams.*]` |
| order ticket | subagent task | tools `task`, `task_continue` |
| the pass (expediter) | router | `[router]` |
| set menu | combo (fallback chain) | `[combos.*]` |
| purveyors | providers | `[providers.*]` |
| prep cook | background model | `[router] background_model` |
| recipes | skills | `skills = [...]`, `~/.panda/skills` |
| utensils | tools | `tools = [...]` |
| suppliers | MCP servers | `[mcp.*]` |
| bowl | session | sessions |
| order book | history | History page |
| tables | rooms | rooms |
| service line | workflows | workflows |
| slow cooks | schedules and background jobs | `job_*` tools, Schedules page |
| prep station | workbench | `panda workbench` |
| station | workspace | `workspace` |
| counter / dining room / delivery | channels: CLI / web / Telegram | `[channels.*]` |
| stockpot | knowledge vault | `[knowledge]`, `~/.panda/knowledge` |
| overnight simmer | nightly consolidation | `[knowledge] consolidate_at` |
| delivery dock | knowledge inbox | `~/.panda/knowledge/inbox/` |
| prep notes | journal | `~/.panda/knowledge/journal/` |
| tare (house sauce) | memory | `memory_read`, `memory_write` |
| reduction | compaction | compaction |
| health inspector | guard funnel | `internal/panda/guard` |
| house rules | hardline rules | `tools/permission/hardline.go` |
| chef's sign-off | approvals | `permission`, approval cards |
| calendar | calendar | Calendar page |
