# ADR-001: Go, one program file

**Status:** Accepted (2026-12-18)

## Context

rolly is the third tool in a family. willy (WhatsApp briefs) and sully (mail) are both single Go
programs with a SQLite file beside them. rolly has to do four jobs from one install: serve the rolodex
screens, keep the data, answer agents over MCP, and import and export files.

One more thing shaped the choice. RuVector, the vector tool we want to try for learning from contacts,
ships for Node and Rust. It has no Go version.

## Decision

rolly is written in Go and ships as one program file, the same way willy and sully do.

- Standard library first. Two dependencies to start, both already used by sully:
  `modernc.org/sqlite` (pure Go, so no C compiler is needed) and `BurntSushi/toml`.
- The web screens are plain HTML, CSS and JavaScript, built into the program. No build step, no Node.
- RuVector, when used, is a separate helper program that rolly calls. See ADR-005.

## Consequences

**Good**

- One file to install. No runtime to set up first.
- sully's SQLite store, MCP base, vector maths and explainer page can be copied and adapted.
- The same tests, lint rules and release steps as the sibling tools.

**Costs**

- RuVector cannot run inside rolly. It is one step removed, and rolly must work without it.
- Things other stacks get from a library (a spreadsheet writer, an OAuth server) are written by hand or
  need an approved new dependency.

## Alternatives considered

- **Node and TypeScript.** RuVector would run inside the app. Rejected: nothing carries over from
  willy or sully, every user needs Node, and RuVector's native part must load on each machine.
- **Rust.** One file, with RuVector's Rust core built in. Rejected: the slowest route, with no sibling
  to copy from, and RuVector's crates would need proving first.
