# Decision records

Each file records one decision: what was decided, why, and what was turned down. A record is not
edited after it is accepted, except to add results it said it was waiting for. A later decision that
changes an earlier one gets a new record that says so.

| # | Decision | Status |
|---|---|---|
| [001](ADR-001-go-single-binary.md) | Go, one program file | Accepted |
| [002](ADR-002-mcp-local-first-opt-in-remote.md) | MCP on this computer first, with an opt-in remote door | Accepted |
| [003](ADR-003-agent-writes-tracked-and-reversible.md) | Agents can read and do everyday writes, tracked and reversible | Accepted |
| [004](ADR-004-data-folder-configurable.md) | One data folder, configurable, `.rolly/` by default | Accepted |
| [005](ADR-005-ruvector-optional-engine.md) | SQLite is the source of truth; vectors are optional; RuVector was tried and left out | Accepted. Two trials ran, and the owner left RuVector out (2026-12-19) |
| [006](ADR-006-layers-metadata-journal.md) | Layers of facts, managed metadata, and one change journal | Accepted |
| [007](ADR-007-remote-door-sign-in.md) | The remote door: its own port, and a sign-in approved on this computer | Accepted in part: the owner made four choices (2026-12-20). Built and reviewed, tried once with Claude on the web on practice data. Build step 8 approved by the owner (2026-12-21) |

Still open, and not yet decided by the owner: the licence. The repo was made private under
`agentic-incubator` on 2026-12-21; whether it becomes public later is not decided. Both are listed
in the [build plan](../plans/build-plan.md#open-questions). Releases are planned as
[step 9](../plans/build-plan.md#step-9-packaging-and-releases).
