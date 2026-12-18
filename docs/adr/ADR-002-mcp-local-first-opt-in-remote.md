# ADR-002: MCP on this computer first, with an opt-in remote door

**Status:** Accepted (2026-12-18)

## Context

MCP (Model Context Protocol) is the standard way an AI agent asks a tool for data or asks it to do
something. The owner wants many agents to reach rolly: Claude, Codex, ChatGPT, Antigravity, OpenCode,
Grok and Hermes.

These agents connect in two different ways. We checked each one's own documentation on 2026-12-18:

| Agent | How it connects | Works with a server on this computer only? |
|---|---|---|
| Claude desktop app | Starts a local program (stdio) | Yes |
| Claude Code | Local program (stdio), or an HTTP address with a token header | Yes |
| Codex | Local program, or an address such as `http://localhost:…` | Yes |
| OpenCode, Antigravity, Hermes | Starts a local program (stdio) | Yes |
| Claude on the web or phone | From Anthropic's servers, to a public address on port 443 | No |
| ChatGPT | A public HTTPS address, or OpenAI's own tunnel | No |
| Grok (developer API) | A web address only; no local program | Probably not (see below) |

What the docs did **not** say, so nobody reads more into the table than is there:

- **HTTP on `localhost`.** Only Codex shows a `localhost` address as an example. For the others the
  stdio door is the confirmed one. Step 6 tests the local HTTP door with each agent before its set-up
  notes claim it works.
- **Grok.** Its docs say only web transports are supported and to use HTTPS. They do not say in so
  many words that the address must be public. "Probably not" is our reading, not their statement.

Sign-in differs too. Claude's connectors accept a fixed token, OAuth, or no sign-in. ChatGPT accepts
OAuth or no sign-in, and cannot send a fixed key.

Sources: [Claude local servers](https://support.claude.com/en/articles/10949351-getting-started-with-local-mcp-servers-on-claude-desktop),
[Claude Code](https://code.claude.com/docs/en/mcp),
[Claude custom connectors](https://support.claude.com/en/articles/11175166-getting-started-with-custom-connectors-using-remote-mcp),
[Claude connector sign-in](https://claude.com/docs/connectors/building/authentication.md),
[Codex](https://learn.chatgpt.com/docs/extend/mcp?surface=cli),
[ChatGPT developer mode](https://developers.openai.com/api/docs/guides/developer-mode),
[ChatGPT sign-in](https://developers.openai.com/apps-sdk/build/auth),
[Grok](https://docs.grok.com/docs/guides/tools/remote-mcp-tools),
[OpenCode](https://opencode.ai/docs/mcp-servers/),
[Antigravity](https://antigravity.google/docs/mcp),
[Hermes](https://hermesagent.com/docs/user-guide/features/mcp),
[MCP transports](https://modelcontextprotocol.io/specification/draft/basic/transports).

## Decision

rolly has three doors. Two are local and always there. One is remote and off until the owner turns it
on.

1. **stdio.** `rolly mcp` speaks MCP on standard input and output, for agents that start rolly
   themselves.
2. **Local HTTP.** `rolly serve` offers MCP at an address on `127.0.0.1` only, and it needs a token.
   It checks the `Origin` of every request, which the MCP specification requires, and the `Host` as
   well, which is our own extra guard.
3. **Remote door, opt-in.** A mode the owner switches on for hosted chat apps. It needs a sign-in
   (OAuth with PKCE, which both Claude and ChatGPT accept), and remote access starts read-only. rolly
   does not open a public address itself: the owner runs the tunnel, so nothing is exposed by accident.

The remote door is the last build step. While building and testing it, nothing binds beyond this
computer; tests use an in-process test server.

## Consequences

**Good**

- Every agent on the owner's list can connect one way or another.
- With the remote door off, contact data is reachable only from this computer.

**Costs**

- The remote door is the largest single piece of work: an OAuth sign-in flow, written to the MCP
  authorization rules.
- Remote mode adds real risk. A wrong setting could expose other people's details. It needs its own
  review before it ships.

**A limit to be honest about:** "stored on this computer" is not the same as "never leaves". When a
cloud AI looks someone up, that person's details go to that AI's company as part of the chat. That is
true through any door. Only a model running on the owner's computer keeps a lookup fully private.

## Alternatives considered

- **This computer only.** Lowest cost and risk. Not chosen: the owner wants hosted chat apps to be
  able to connect when they choose.
- **Remote from day one.** Rejected: highest cost and risk, and it works against keeping data local.
