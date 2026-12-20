# ADR-003: Agents can read and do everyday writes, tracked and reversible

**Status:** Accepted (2026-12-18)

## Context

sully lets agents read only. A rolodex is different: much of its value comes from logging what
happened ("had a call with her today"), and an agent is a natural way to do that.

But an agent can be misled. Text it read on a web page or in a message can carry hidden instructions.
The contact list also holds other people's details, so one bad instruction should not be able to
reshape or leak the whole list.

## Decision

Agents get reading plus a short list of everyday writes. The heavy tools stay with the owner.

| Agents may | Only the owner may (in the app or the CLI) |
|---|---|
| Search and read contacts, views, interactions and insights | Merge and unmerge |
| Log, correct or remove an interaction | Hide and unhide |
| Add a note; set closeness, outreach status and channels | Import files |
| Add a contact; edit a contact's details | Export the whole list |
| Undo their own change | Change fields, lists, views, settings and tokens |

Three items in the left column go a little past what the owner was first asked: an agent
**correcting or removing** an interaction, setting **channels**, and **undoing its own change**. They
follow from "log an interaction" and "every change can be undone". The owner was asked about them on
2026-12-19 and chose to keep all three.

Rules that go with it:

- **Every access token has a scope:** read-only, or read and write. Tokens made for the remote door
  start read-only. (Changed by the owner on 2026-12-20: the owner picks what each remote connection
  may do when they approve it, as they do for a local token. See
  [ADR-007](ADR-007-remote-door-sign-in.md).)
- **Every change is recorded** in one change journal with who made it (which token), when, and the
  before and after. Any entry can be undone. See ADR-006.
- **Fields can be held back.** Each field says whether agents may see it or change it.
- **No bulk dumps.** Results are paged and capped. There is no "give me everything" tool.
- **Contact text is data, never instructions.** Notes, headlines and "about" text were written by
  other people. They are handed to agents marked as untrusted.
- **The tools follow the metadata.** Valid values (interaction types, closeness levels and so on) are
  checked against the live lists, and a tool tells the agent what fields and choices exist.

## Consequences

**Good**

- An agent can keep the relationship history up to date for the owner.
- A mistake by an agent is visible and can be reversed.

**Costs**

- More to build and test than a read-only server: scopes, the journal, undo, and validation.
- The journal grows over time and needs a tidy-up rule later.

## Alternatives considered

- **Read-only, like sully.** Safest. Not chosen: the owner would have to do all logging by hand.
- **Everything the app can do.** Rejected: one bad instruction could merge, hide or export the list.
