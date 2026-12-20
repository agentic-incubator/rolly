# ADR-007: The remote door: its own port, and a sign-in approved on this computer

**Status:** Accepted in part (2026-12-20). The owner made the three choices marked **Owner's
choice** below. Everything else is the builder's proposal, and is the owner's to change. Not yet
built, and not tried with Claude or ChatGPT.

## Context

[ADR-002](ADR-002-mcp-local-first-opt-in-remote.md) gave rolly three doors. Two are built: `rolly mcp`
and the local address on `rolly serve`. This record designs the third, the remote door, which lets a
hosted chat app (Claude on the web or phone, ChatGPT) reach the rolodex when the owner chooses.

A hosted app does not run on the owner's computer. Its company's servers make the call. So the app
needs a public web address, and the owner has to run a **tunnel**: a program that gives this computer
a public address and passes requests through to rolly. rolly never starts a tunnel itself.

We read the rules on 2026-12-19. What they ask of rolly:

| Rule | Where it comes from |
|---|---|
| The app signs in with OAuth, the standard "this app may act for me" flow. A fixed token is not enough: ChatGPT "cannot present custom API keys" | [ChatGPT sign-in](https://developers.openai.com/apps-sdk/build/auth) |
| The sign-in must use PKCE with the `S256` method, a guard that stops a stolen sign-in code from being used | [MCP authorization, 2026-07-28](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization), both apps' docs |
| rolly must publish two small "where to sign in" files at fixed addresses, and answer an unsigned request with 401 and a pointer to the first | MCP authorization; [Claude sign-in](https://claude.com/docs/connectors/building/authentication.md) |
| A token must be made for this rolly's address and refused anywhere else; rolly must refuse tokens made for anything else | MCP authorization ("MUST validate that access tokens were issued specifically for them") |
| An app introduces itself before signing in, by registering or by pointing at a file about itself | MCP authorization; both apps' docs |
| Claude calls from Anthropic's servers, needs a public HTTPS address, and "can't connect to a URL that specifies another port" than 443 | [Claude custom connectors](https://support.claude.com/en/articles/11175166-getting-started-with-custom-connectors-using-remote-mcp) |
| Claude returns the owner's browser to `https://claude.ai/api/mcp/auth_callback`; ChatGPT to `https://chatgpt.com/connector_platform_oauth_redirect` | Claude sign-in; ChatGPT sign-in |
| ChatGPT treats a tool without the read-only mark as a write and asks before running it | [ChatGPT developer mode](https://developers.openai.com/api/docs/guides/developer-mode) |

**Not confirmed by what we read**, so nobody reads more into this than is there:

- Whether Claude sends the "which server is this token for" value (`resource`). ChatGPT's docs say it
  does. rolly will accept a request without it and still tie the token to its own address.
- Which way of carrying MCP Claude's hosted apps use. rolly offers the one the specification names.
- The last part of ChatGPT's sign-in page came back as a summary, not word for word.
- Nothing here has been tried with Claude or ChatGPT. Until the owner runs a tunnel, every claim is
  "built to the written rules", not "works with".

## The three hard facts

1. **Through a tunnel, a stranger's request looks local.** The tunnel runs on this computer, so its
   requests arrive from `127.0.0.1`, and many tunnels can rewrite the address a request names. No
   check of "where did this come from" can tell the internet from the owner.
2. **rolly has no password.** The owner signs in to the screens with a link that `rolly serve` prints.
   That link must never be typed into a page the internet can reach.
3. **rolly must not fetch things from the internet.** One way for an app to introduce itself has rolly
   download a file from an address the app names. That breaks a standing rule and lets a stranger
   make rolly call addresses of their choosing.

## Decision (proposed)

### 1. A separate port that serves only the remote door

The remote door listens on its own port, still on `127.0.0.1`. The owner points the tunnel at that
port and at nothing else. It serves the sign-in addresses and `/mcp`, and nothing more: no screens,
no set-up, no photos, no local door.

As an extra guard, the main port refuses any request that carries a "forwarded by a proxy" header, so
a tunnel pointed at the wrong port shows an error instead of the screens.

### 2. One setting holds the public address

The owner types the tunnel's address into set-up once, for example `https://rolly.example.com`. It
must be `https`, with no port and no path. Every address rolly publishes is built from this setting,
never from what a request claims. With no address set, the remote door does not open.

### 3. Sign-in is approved on this computer  (**Owner's choice, 2026-12-20**)

The owner was offered three ways: approve in rolly on this computer, type a one-time code, or a
password. They chose the first.

When an app asks to connect, the public page says who is asking and shows a short code. It does not
ask for a password. The owner opens rolly's set-up screens on this computer, sees the same request
with the same code, and presses Approve or Refuse. A request nobody answers ends after five minutes.

The risk to name: someone who learns the tunnel address can start a request of their own. It does
nothing unless the owner approves it, and the code on both pages is how the owner tells their own
request from a stranger's.

### 4. The owner picks what each connection may do  (**Owner's choice, 2026-12-20**)

The owner was offered three ways: read-only with no exceptions (the builder's recommendation),
read-only with a way to raise one later, or the same as local agents. They chose the last: when the
owner approves a connection they pick **look up only**, or **look up and make everyday changes**.

This changes one line of ADR-002 and ADR-003, which said remote access starts read-only. What stays
of it: "look up only" is the choice already selected on the approval screen (a builder's choice).

A remote connection gets what a local agent with the same choice gets, and no more. The heavy tools
stay with the owner (ADR-003). Fields the owner holds back from agents stay held back. Every change
is journalled under the connection's name and can be undone. Read tools are marked read-only, so an
app can ask before it runs any other.

### 5. Tokens of rolly's own, kept as fingerprints

- An approved app gets a short-lived token (one hour) and a renewal token. Both are long random
  text. rolly keeps only a fingerprint of each, as it does for local tokens.
- Each renewal swaps the renewal token for a new one. If an old one is ever used again, rolly ends
  that connection: it means a copy leaked.
- A sign-in code works once, for one minute.
- A connection unused for 30 days ends.
- **The two kinds of token never cross.** A local token is refused at the remote door. A remote
  token is refused at the local door and by `rolly mcp`.

This needs a database upgrade (version 5) and no new dependency.

### 6. Apps introduce themselves by registering, within a fixed list

rolly lets an app register itself, but only if the address it wants the owner's browser sent back to
is one of the known ones for Claude and ChatGPT listed above. Anything else is refused. rolly does
not download a file about the app. The number of registered apps is capped, and unused ones expire.

The newest rules mark this way as on its way out, in favour of the download way, though it stays for
at least a year. Both apps still support it today. This is a trade: a little less future-proof, for
no outbound calls.

### 7. On and off: a switch in set-up  (**Owner's choice, 2026-12-20**)

The owner was offered three ways: a switch in set-up, an extra word each time rolly starts, or both.
They chose the switch.

Off by default. Turning it on takes the public address and the switch, and takes effect the next
time rolly starts. It stays on between runs, and rolly says so each time it starts. Turning it off
refuses every remote request at once and ends every remote connection. Changing the address ends
them too, because each was made for the old one. The set-up screens list each
connection with the app's name, when it was approved and when it was last used, and can end one.

### 8. Guards on the public side

- Every request body is small and capped. Sign-in attempts and registrations are rate-limited.
- Errors say what went wrong without saying whether a token, code or app exists.
- Nothing secret is written to the log: no tokens, no codes.
- The public pages have no scripts from elsewhere and cannot be shown inside another site's page.

## What is checked before it is called finished

All in-process, with nothing listening beyond this computer:

- a wrong return address, a missing or weak PKCE guard, a sign-in code used twice;
- a token made for another address, an expired token, a renewal token used twice;
- each kind of token at the wrong door;
- a write tool asked for with a look-up-only connection, and a heavy tool with any connection;
- the door switched off, and the main port asked through a proxy;
- the 401 answer carries the pointer the rules require.

Then a security review by a fresh reader who is given the code and not the builder's conclusions.

## Consequences

**Good**

- Hosted apps can reach the rolodex when the owner chooses, with what the owner allows each one.
- With the door off, or with no tunnel running, nothing changes: data is reachable only from here.
- No password exists to be guessed, and no secret is typed into a public page.

**Costs**

- The largest and riskiest piece of rolly. A mistake here could show other people's details to a
  stranger.
- A connection allowed to make changes can be talked into making wrong ones by text a hosted app
  read somewhere. Each can be undone, but someone has to notice.
- The owner has to be at this computer to approve a new connection.
- The owner runs and trusts a tunnel. Its company can see the traffic that passes through it.
- When a hosted app looks someone up, that person's details go to that app's company. No design
  removes that.

## Alternatives considered

- **A password typed on the public page.** Works from anywhere. Rejected as the first choice: it can
  be guessed from the internet, and rolly would have to store and guard one.
- **Downloading a file about each app.** The way the newest rules prefer. Not chosen: rolly would
  call out to the internet, and to addresses a stranger picks.
- **A fixed token in a header.** Simplest. Claude accepts it; ChatGPT does not. Not chosen as the
  only way, because it leaves ChatGPT out.
- **Signed tokens that carry their own details (JWT).** Not needed when one program both makes and
  checks the tokens, and it would add a dependency or hand-written cryptography.
