# ADR-008: Filling gaps with Hunter.io, only when the owner asks

**Status:** Accepted in part (2026-12-22). The owner made the choices marked **Owner's choice**.
Everything else is the builder's proposal, and is the owner's to change. Built and merged, except agents seeing where a fact came from (section 6). The
full design, with the two wizards and the retry settings, is in
[the Hunter proposal](../plans/hunter-enrichment.md).

## Context

Many people in a rolodex are missing an email, a role, a company or a location. rolly can show the
gap but cannot fill it. Lookup services can, at a price: to ask about a person, rolly has to send
that service their details. Until now the only way details left the computer was through an agent or
chat app the owner connected.

**What a trial showed.** On 2026-12-22 the owner ran a throwaway script, outside rolly, for 25
people on Hunter's free plan. About a third got an answer. Some got a missing role or a missing
email; no missing company was filled, and phone numbers were rare. The owner checked the answers:
8 of 9 were right. A sample this small shows the direction, not an exact rate.

## Decision

### 1. rolly can ask Hunter.io about a person (**Owner's choice**)

One service, Hunter. It is **off until the owner sets it up**. A lookup sends what Hunter needs to
find the person: an email or LinkedIn profile name, or a name with a company or web domain. Notes,
history, closeness and other marks are never sent. Hidden people, staff and "Do not contact" are
never looked up.

It is built in steps, and each waits for the owner's yes.

### 2. It only fills gaps (**Owner's choice**)

rolly does not check or replace what it already holds, including email addresses. Hunter is one more
layer under the owner's edits (ADR-006), and is never a person's base record. A different answer is
shown for the owner to accept, not applied.

### 3. Sure answers fill by themselves; the rest wait (**Owner's choice**)

An answer the rules count as sure fills an empty box. Every other answer waits in a review list. The
rules for "sure" are in the proposal. Every change is in the journal, and a whole run can be undone.

### 4. The tag is automatic (**Owner's choice**)

A person with Hunter data carries a Hunter tag, worked out from the layer. It cannot be added or
removed by hand, and it goes when the data goes. Hunter is not a "source": sources say how the owner
knows someone.

### 5. The key has its own file (**Owner's choice**)

In the data folder, readable only by the owner, left out of backups. `ROLLY_HUNTER_API_KEY` overrides
it. It never goes into the settings table, the set-up export, the journal or a log. The file is not
encrypted. On Windows rolly cannot yet check who else may open it, so that needs care when built.

### 6. Agents only read (**Owner's choice**)

Agents may only read. Showing them where a fact came from and who has gaps is not built yet. No MCP tool starts a lookup. One
for a single person could be added later, with its own decision.

### 7. Two wizards, and patience with a busy network (**Owner's choice**)

A short wizard sets Hunter up. A second one picks what to fill and who, shows the count and the most
it can cost before anything is sent, runs, and reports. rolly retries with growing waits, within
limits the owner can change, and never past the run's spending cap.

### 8. Order (**Owner's choice**)

The redesign of the set-up screens is merged before Hunter's screens are built. The first release
does not wait for Hunter.

### 9. Safety in the client (builder's proposal)

- One fixed address, `api.hunter.io`, over HTTPS. No redirects followed. The key goes in a header,
  never in the address.
- Hunter's answers are other people's text. They are handed to agents marked as data, never as
  instructions (ADR-003).
- A person who asked Hunter to stop using their data gets nothing stored and is not asked about
  again.
- Tests use a pretend Hunter. They never touch the network.

### 10. Finding colleagues (**Owner's choice**, 2026-12-22)

This widens decisions 1 and 2. From a person's card the owner can ask Hunter for other people at the
same company. Only the web domain and the chosen departments, seniority and job titles are sent. A
search returns 5 people unless the owner asks for more, and never more than 10. Results are held in
memory only, and dropped on sign-out. **Only the people the owner ticks are added.** Each is the
owner's own addition with what Hunter said laid over it, so it carries the Hunter tag and can be
undone. Agents cannot search. See [the design](../plans/hunter-colleagues.md).

These people never gave the owner their details. Under EU privacy law the owner is responsible for
keeping them.

## Consequences

**Good**

- Gaps can be filled for one person or many, and each fact says where it came from.

**Costs**

- rolly now sends other people's details to a company, when the owner asks it to. Under Hunter's
  terms and EU privacy law, the owner is responsible for what they do with what comes back.
- Hunter's answers can be wrong. The trial found one wrong in nine.
- It costs credits, and past the free allowance, money.
- A new outside service to follow: its address, prices and terms can change.
- `AGENTS.md`, `docs/architecture.md` and the README need updating as the parts are built.

## Alternatives considered

- **Exa or Parallel.** Set aside (**Owner's choice**). Both use what is sent to train their models on
  the plans one person would buy, and each has a term that gets in the way of a rolodex. See
  [the comparison](../plans/enrichment-services.md).
- **Let an agent call Hunter's own MCP server.** rolly could not record where a fact came from, fill
  only empty boxes, or undo.
- **Review every answer.** Safest. Not chosen: hundreds of answers to look through.
- **Keep the key only in an environment variable, or in the Mac Keychain.** The first asks people to
  use a terminal. The second is more work and serves one system.
