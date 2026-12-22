# ADR-007: The remote door: its own port, and a sign-in approved on this computer

**Status:** Accepted in part (2026-12-20). The owner made the four choices marked **Owner's
choice** below: three before the build, and one after the security review (the "Connect an app"
button). Everything else is the builder's proposal, and is the owner's to change. Built, tested
in-process and reviewed on 2026-12-20; the review changed parts of sections 3, 5, 6 and 8, and each
change is marked. Tried once on 2026-12-20, by the owner's choice: **Claude on the web, a practice
rolodex of made-up people, and a tunnel the owner ran** (see "The trial with Claude on the web").
It is **not tried with ChatGPT, the phone app or real data**. The owner approved build step 8 on
2026-12-21, with those untried parts kept as written limits. That approval is of the step; the
builder's proposals in this record stay the owner's to change.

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
- When this was written, nothing here had been tried with Claude or ChatGPT. The trial on
  2026-12-20 (below) covers Claude on the web only. For ChatGPT every claim is still "built to the
  written rules", not "works with".

## The three hard facts

1. **Through a tunnel, a stranger's request looks local.** The tunnel runs on this computer, so its
   requests arrive from `127.0.0.1`, and many tunnels can rewrite the address a request names. No
   check of "where did this come from" can tell the internet from the owner.
2. **rolly has no password.** The owner signs in to the screens with a link that `rolly serve` prints.
   That link must never be typed into a page the internet can reach.
3. **rolly must not fetch things from the internet.** One way for an app to introduce itself has rolly
   download a file from an address the app names. That breaks a standing rule and lets a stranger
   make rolly call addresses of their choosing.

## Decision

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
ask for a password. The owner opens rolly's set-up screens on this computer, **types that code**,
picks what the app may do, and presses Approve. A request nobody answers ends after five minutes.

**Changed after the security review (a builder's change, not the owner's words).** As first built,
the set-up screens showed each waiting request with its code and an Approve button, and the owner
compared the two codes by eye. The review showed how a stranger could abuse that: anyone who knows
the public address can ask to connect from their own Claude or ChatGPT account, as often as they
like, so the owner's list could hold nine look-alike requests, and the list moved under the pointer
as old ones ran out. One wrong click would have let a stranger in. Now the set-up screens are never
told a request's code. The only place it appears is the page in the browser that started the
sign-in, and typing it is what ties the owner's yes to their own request. A wrong code changes
nothing. The screens still list who is waiting, each with a Refuse button.

The risk that remains: someone can send the owner a link straight to rolly's sign-in page, made for
the sender's own account. The page then opens in the owner's own browser, and its code is a real
one. So the page says, in bold, to go on only if you pressed Connect in the app yourself a moment
ago, and to approve nothing if a link or a message brought you there. Whether the sender's account
would end up connected then depends on a check inside Claude and ChatGPT that rolly cannot see.
The "Connect an app" button, below, shrinks this to the few minutes in which the owner is
connecting an app.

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
- A connection unused for 30 days ends. rolly also ends one that was approved but never collected
  its tokens. (After the review: before, such connections could no longer be used but stayed on the
  owner's list as working.)
- A renewal that arrives twice ends the connection, even when the second is the app trying again
  after a lost answer. The review confirmed this is safe and noted the cost: if an app ever sends
  two renewals at once, the connection ends and must be approved again. Nobody knows yet whether
  Claude or ChatGPT do that. In the trial Claude renewed twice, one at a time, and the connection
  lived. Two renewals are too few to say it never sends two at once.
- **The two kinds of token never cross.** A local token is refused at the remote door. A remote
  token is refused at the local door and by `rolly mcp`.

This needs a database upgrade (version 5) and no new dependency.

### 6. Apps introduce themselves by registering, within a fixed list

rolly lets an app register itself, but only if the address it wants the owner's browser sent back to
is one of the known ones for Claude and ChatGPT listed above. Anything else is refused. rolly does
not download a file about the app. The number of registered apps is capped, and unused ones expire.

This list limits which **sites** the owner's browser can be sent back to. It does not limit **who**
may ask: every account on those two sites uses the same return address. The owner's approval, by
typed code, is what decides who gets in. An app's name is its own words; rolly strips characters
that cannot be seen or that turn text around, and the screens say the name is not checked.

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

- Every request body is small and capped.
- Limits by the minute, and why they are few. Every request arrives from the tunnel, so rolly
  cannot count by caller: any limit is one for everybody, and a stranger can use it up. After the
  review there is **no limit on swapping a code or renewing a token** (a stranger's junk used to be
  able to stop an approved app from collecting its tokens; nothing there can be guessed, since each
  secret is 256 random bits). An app introducing itself is counted only when its return address is
  on the list. Starting a sign-in is counted, and at most 10 may wait and 40 apps may be recorded.
  A full list of apps makes room for a new one by forgetting the oldest with no working connection.
  Outside the ten minutes after the owner presses "Connect an app" none of these can be touched at
  all. **Inside those minutes a stranger who is already knocking can still take the waiting places,
  or use up the count of introductions,** and turn the owner's own app away. About two minutes of
  flooding can also push out an app that has introduced itself and is not yet approved; the owner
  then sees that rolly does not know the app, and starts again. That touches no data and no connection already made, and the owner can
  press the button again.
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

## The security review (2026-12-20)

**Who and how.** A second AI reader, started fresh, was given the code, the tests and this record,
and was told to treat this record as a claim to check. It was not given the builder's conclusions.
It read every file, wrote ten small attack tests of its own, and switched 41 guards off one at a
time to see whether a test noticed. It worked in a copy, with no network. No person has reviewed
the code, and no outside tool was run against a live copy. That is the limit of this review.

**What it could not break.** It found no way to forge a token, to get a sign-in code as anyone but
the browser that started the sign-in, to use a token at the wrong door or after the door is off, to
reach the screens or set-up through the remote port, to send the owner's browser anywhere off the
list, or to give a look-up-only connection a tool that changes things.

**What it found, and what was done.**

| # | Finding | How bad | What was done |
|---|---|---|---|
| 1 | Approval was one click on a list a stranger could fill and shuffle | High if it happened | Fixed: approval is by typing the code from your own browser (section 3) |
| 2 | Limits shared by everybody let a stranger jam the door | Medium | Fixed for approved apps: junk can no longer stop one collecting or renewing tokens. For new sign-ins, narrowed by the "Connect an app" button to the minutes after the owner presses it (section 8) |
| 3 | A link sent to the owner opens a real sign-in page with a real code | Medium, and depends on the hosted app | A bold warning on the page and on the set-up screen, and the "Connect an app" button: such a link now works only in the minutes after the owner presses it. Narrowed, not closed |
| 4 | Connections that could no longer work stayed listed as working | Low | Fixed: they are ended, with the reason shown (section 5) |
| 5 | One lost renewal answer ends the connection | Low | Left as designed, and said plainly (section 5) |
| 6 | An app's name could carry hidden characters | Low | Fixed: they are stripped |
| 7 | Smaller notes | Note | The sign-in cookie can now be set only by this exact site. The screens' name for a waiting request is random. Three strict checks that could have turned a real app away were loosened without opening anything: the word "Bearer" in any case, a slash on the end of the address a token is for, and a code swap that leaves out the return address (the proof is still checked) |

One note was not followed: the review said to delete the short list of sites allowed in the
`Origin` header at `/mcp`, since it does nothing useful. It was kept, with a comment, because it is
not written down whether the hosted apps' own servers send that header, and the review itself
found that the list opens nothing to a web page.

**Tests.** The review listed guards that no test would miss. After the fixes, and again after the
"Connect an app" button was built, the builder switched guards off one at a time on a copy of the
committed code: 48 in the end, and each time at least one test failed.

**The fixes were looked at again** by the same reader, on the committed code. Its answer: typing the
code closes finding 1 and opens nothing new, and the tidy-up of dead connections cannot end a
working one or one still signing in. It found two small leftovers, both fixed since: an
introduction naming no return address was still counted toward the shared limit, and a junk renewal
took the database's one place in line for writing (it is now turned away by reading only).

**Still without a test that would notice it missing**, from the reader's second list: the count of
sign-ins started per minute; the size limits on a token request; the waiting page's own check of a
request's time (the tidy-up runs first and hides it); the mark that stops a request being answered
twice at the same instant; the length limits on the cookie and on a request's id; and the time
limits on a slow connection, set in `rolly serve`. Four more are each backed by a second guard
that is tested: the door-open check when a token is read, the check of a token's first letters, the
refusal of a change at the tool list for a look-up-only connection, and the second look at the
fixed list of return addresses when a sign-in starts.

The two leftovers were fixed after the second look and are covered by tests, but the reader has not
read those two fixes. The picture of a sign-in in `docs/architecture.md` has not been drawn out and
looked at.

## The "Connect an app" button

**Owner's choice (2026-12-20):** build it. The review suggested this guard, and it was put to the
owner as a question because it adds a step to the flow the owner had picked.

The remote door takes an app's introduction, or a new sign-in, only in the **ten minutes after the
owner presses "Connect an app"** in set-up. At every other time it turns both away, first of all:
before anything is read, counted, kept or sent to the browser. A browser that arrives then is shown
a plain page that says what to do, and to close the page if a link or a message brought it there.

- The door starts closed, and the ten minutes are kept in memory, so restarting rolly ends them.
- Only the set-up screens, on the main port, can start them. Nothing on the remote port can.
- Apps already approved are not touched: collecting tokens, renewing them and looking people up
  work as before. A sign-in that started inside the ten minutes can be approved and collected after
  them.
- The ten minutes end early when the address changes, when the door is switched off, when the
  switch is saved, or when the owner presses **Stop**. One small gap: the door notices a change
  made from outside the set-up screens (the command line) only when something next looks. A change
  made and undone from there within the same ten minutes, with nothing looking in between, would
  leave them running. The change itself still ends every connection and forgets every app.

**Builder's choice:** approving a sign-in ends the ten minutes too, so one press is for one app.
It is tighter than what was asked, and costs one more press when two apps are connected in a row.

**What it does and does not do.** The question put to the owner said the button "would close"
findings 2 and 3. That was too strong, and this is the accurate version:

- Outside the ten minutes, both are closed: a stranger cannot start a request, fill a waiting
  place, or send the owner to a sign-in page.
- Inside them, both remain. A stranger who keeps knocking will be inside the ten minutes when the
  owner opens them, and can still fill the ten waiting places. A link that reaches the owner in
  those minutes still opens a real page with a real code, and the typed code and the warning are
  what stand in the way.
- The page a browser sees when the door is closed tells the owner how to open it. So a link sent at
  any time can still lead an owner who follows every instruction to press the button and try again.
  The page puts the warning first and says to start again from inside the chat app, never from the
  page or a link; it cannot stop someone who does otherwise. A lure now needs two deliberate acts on
  this computer inside ten minutes: the press, and the typed code.

**The reader's third look (2026-12-20)** was at this change. Its answer: only the signed-in owner on
the main port can start the ten minutes; the check does come first in both handlers; nothing an
approved app needs is behind it. It also spelled out what a stranger who keeps knocking can still
do, and that is recorded here as a limit, not hidden:

- A knock costs nothing and tells the stranger the moment the owner presses the button.
- Inside the ten minutes the stranger can use up the count of introductions for a minute at a time,
  or take all ten waiting places, and so turn the owner's own app away for as long as they keep at
  it. They cannot be approved, read anything, or touch an app already connected.
- This cannot be fixed without knowing who is calling, and through a tunnel rolly does not.
  **A tunnel address that nobody can guess, and that is not shared, is the real defence.**

Two things were changed after that look. A full list of apps used to turn a new app away for up to
an hour, which outlasted the ten minutes; now it makes room by forgetting the app that introduced
itself longest ago and has no working connection. And the closed page's wording was put in the
order above. The reader has not read these two changes; both have tests, one of them for an app
pushed out while its sign-in waits (it is refused, and no connection is made). The reader's other
suggestion, that refusing a request should free its waiting place at once, was not done.

**What it costs the owner.** One press before adding the connector in the chat app, and again
before reconnecting an app whose connection ended. Whether Claude and ChatGPT introduce themselves
when the connector is added or when Connect is pressed is not written down, so the button goes
first.

## The trial with Claude on the web (2026-12-20)

**Owner's choice (2026-12-20):** try it on practice data first. The owner started the tunnel and
connected the app. rolly started nothing public, and the builder started no tunnel.

**What was used.** A practice rolodex of made-up people (`rolly demo`), a build of this branch in a
folder of its own, a free quick tunnel with a throwaway address, and Claude on the web with a
custom connector. The owner's real rolodex was not opened.

**Checked through the tunnel before any app connected**

- The two "where do I sign in" pages answered, and every address in them was the one from the
  setting.
- `/`, `/admin` and `/api/admin` answered "not found": no screen and no set-up is on that port.
- `/mcp` with no token answered 401 with the pointer the rules require.
- An app introducing itself outside the ten minutes was refused.

**What worked with the real app**

| Step | What was seen |
|---|---|
| Finding the sign-in | Claude's "add connector" box found the sign-in by itself and offered to introduce itself |
| Introducing itself | One app on rolly's list, named Claude, after the owner pressed "Connect an app" |
| Approving | The public page named the app and its site. The owner typed its code into set-up. The connection was made to look people up and make everyday changes |
| The ten minutes ending | Straight after the approval, the door said no new app could connect |
| Looking someone up | Claude answered about a made-up person, through the tunnel |
| Changing something | Claude added a note. The journal showed it under the connection's own name |
| Undo | The owner pressed Undo in set-up. The note was gone, and the journal showed both lines |
| Renewing | Claude swapped its one-hour token for a new one twice, by itself, about 2 hours 20 minutes and 5 hours 20 minutes after the approval. It stayed the same connection, and nobody approved anything again. Six hours after the approval, two more look-ups worked |

So two of the things the documents left open are now seen, for Claude on the web: rolly's way of
carrying MCP works with it, and a renewal token that works once did not end the connection in two
renewals.

**What the trial found in rolly, and what was changed**

1. **Save kept the old form.** On the set-up screen, typing the address and then ticking the switch
   saved only the first of the two, and the screen answered "the remote door is off". The form kept
   a copy of itself from when it was drawn. It now reads what is typed at the moment Save is
   pressed. Checked by hand on the old and the new build with real typing and clicking. There is
   still no automated test for this form.
2. **Three things the owner asked for while trying it.** Room under the two corner buttons on the
   rolodex screen, Agents moved to the last place in the set-up sections, and the door's tick box
   redrawn as an on-off switch with the word On or Off beside it, so its state shows at a glance.
   It is still saved with the Save button, together with the address.

**What the trial showed about this computer, not about the door.** By mistake the first look-up was
typed into a coding agent on this computer, not into the chat app. It did not use the door. It read
the practice folder from disk, and it left a small program in the repo that writes a note into the
practice database as the owner. The journal has that note as the owner's, forty seconds before
Claude's. The door's rules guard the door. A program on this computer that can open the data folder
is not held by them, and the journal cannot tell it from the owner. The program was never
committed.

**The tunnel did not last the night.** The next afternoon Claude's look-up failed. It never reached
rolly: the tunnel's maker no longer knew the tunnel, and the tunnel program on this computer kept
trying and being turned away. The computer had slept in between. rolly was still running, and its
record still had the connection as working. Two lessons for real use. A free quick tunnel is for
trying things, not for leaving on. And because a new tunnel means a new address, and a new address
ends every connection (section 7), real use needs a tunnel whose address stays the same.

**How it was put away.** The owner ended the connection in set-up; rolly deleted its tokens and
wrote the ending in the journal. The owner removed the connector in Claude, switched the door off
and stopped rolly, and the tunnel program was stopped. Nothing was left listening.

**Still not tried, or not shown**

- "End" cutting off a real app. The tunnel was gone before it could be tried, so the app was never
  seen being refused by rolly. rolly's own tests cover it: an ended connection's tokens are refused
  and deleted.
- ChatGPT, Claude's phone app, and the owner's real rolodex.
- Whether Claude sends the "which server" value. rolly writes its own address on every connection
  either way, so its record cannot tell.
- Two renewals at the same moment, and a renewal whose answer is lost. Neither happened. That is
  "not seen in two renewals", not "Claude never does it".
- What made Claude renew when it did. rolly's record has the times, not the reasons.
- The quick tunnel's maker says it does not carry server-sent events
  ([Cloudflare](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/do-more-with-tunnels/trycloudflare/)).
  rolly's `/mcp` answers with plain JSON, so the trial did not need them.
- The second reader has not read the Save fix, or the two changes made after its last look.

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
- The owner has to be at this computer to approve a new connection, and types a six-character code.
- The owner presses "Connect an app" before connecting or reconnecting one.
- Anyone who learns the public address can ask to connect, and can block new sign-ins, only in the
  ten minutes after that press. Neither gets them in.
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
