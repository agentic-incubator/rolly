# Filling gaps with Hunter.io: proposal

Status: **to be built, in steps** (decided 2026-12-22). All six decisions below are made and recorded
in [ADR-008](../adr/ADR-008-hunter-gap-filling.md). Each step waits for the owner's yes. Step B is built
(2026-12-22) and waits for the owner's review: the set-up wizard, the key file and the Hunter
section. rolly cannot look anyone up yet.
Written on 2026-12-21. Hunter facts were read from its own pages that day (links at the end).
Two other services, Exa and Parallel, are compared in [enrichment-services.md](enrichment-services.md).

## In one minute

- **Situation.** Many people in a rolodex are missing an email, a role or a company. rolly can show
  that, but cannot fix it.
- **Opportunity.** Hunter.io is a paid lookup service. Give it a name and LinkedIn profile, or an
  email, and it may answer with the missing facts. **Enrichment** means adding those facts to a
  person.
- **Impact.** Fuller records, each new fact labelled with where it came from, and each one
  removable. The price is that some details of other people leave this computer.

That last point changes a promise. rolly's README says details stay in a folder on your computer.
A lookup sends a name, an email or a profile name to Hunter. So this must be off until the owner
turns it on, and it needs a decision record (ADR-008) before any code.

## What could be filled

| Gap | Can Hunter help? |
|---|---|
| No role | Yes, for people with an email or a LinkedIn link |
| No company | Yes, same as role |
| No location | Sometimes |
| No email | Yes, with a LinkedIn link, or a name plus a company or web domain |
| No phone | Sometimes |

**Hunter cannot help** a person who has no email, no LinkedIn link and no company. A personal
address (Gmail and the like) may get weaker results.

## The two lookups to use

| Lookup | rolly sends | rolly may get back | Cost |
|---|---|---|---|
| **Enrichment** (`GET /people/find`) | an email, or a LinkedIn profile name | job title, company, location, phone, email | 0.2 credit, charged only if email, full name and position all come back |
| **Email Finder** (`GET /email-finder`) | a LinkedIn profile name, or name + company or domain | email, score, role, company, phone | 1 credit when an email is found. A miss is free |

A **credit** is Hunter's unit of payment. rolly only fills what is missing. **It does not check the
emails you already have** (the owner's choice, 2026-12-22). Also not proposed: Domain Search and
Discover, which find new people.

Cheapest order for each person:

```text
 Has an email?  ── yes ──> Enrichment by email            (0.2)
      │
      no
      v
 LinkedIn link? ── yes ──> Enrichment by profile name     (0.2)
      │                       └─ no answer ─> Email Finder (1)
      no
      v
 Name + company/domain? ── yes ──> Email Finder           (1)
      │
      no ──> skip, and say why
```

### What it might cost

A lookup that finds nothing is mostly free. The free plan gives 50 credits a month, and Hunter's
smallest paid plan 2,000. rolly shows the most a run could cost before anything is sent. Prices are
on Hunter's pricing page, linked below.

## What the trial showed

Run on 2026-12-22 with 25 people on the free plan.

- About a third got an answer.
- Some got a missing role (people with an email) or a missing email (people with only a LinkedIn
  link). No missing company was filled. Phone numbers were rare.
- The owner checked the answers: **8 of 9 were right.**
- It cost far less than the ceilings above.
- One lookup was refused with error 400. The cause is not yet known.

A sample this small shows the direction, not an exact rate.

## How it fits rolly

rolly already keeps a person as a stack of **layers** (ADR-006): what each source said, then your
edits, then your notes. Hunter becomes one more source layer.

```text
   Your notes and marks      <- never touched
   Your edits                <- always win
   ----------------------
   Hunter      (new)         <- fills empty boxes only
   LinkedIn
   Original list
```

- **It never overwrites.** An empty box gets filled. A found email is added beside the old ones.
- **Disagreements are shown, not applied.** "Hunter says: Head of Sales" sits on the card until you
  accept it. Accepting makes it your edit.
- **A box you empty stays empty.** Hunter does not fill it again.
- **It can be removed.** Each lookup is written in the change journal, so it can be undone.
- **It keeps its receipts:** date, lookup used, Hunter's score, and whether the email was **found**
  on a public page or **inferred** (guessed from the company's pattern).

### Code that has to change

| Area | Change |
|---|---|
| Database | Step B took `0006` for the settings and step C `0007` for the `phones` field and the view. Step D adds tables for lookup attempts and bulk runs. New starter fields do not reach an existing database by themselves |
| `resolve.go` | Hunter must never be the base record. Today the first source is the base, so a person you added by hand would lose "added by you" |
| `import.go` | A LinkedIn re-import must not treat a Hunter layer as enough reason to move a record away from a person |
| `core` | New journal actions to add and remove enrichment, with undo |
| New `internal/hunter` | A small client on the standard library. One fixed address, key sent in the `X-API-KEY` header, no redirects, tests against a pretend server |
| `web`, `cmd/rolly` | The screens and commands below |

## The "enriched" tag

A person with a Hunter layer gets a **Hunter** tag in the list and on the card, plus a starter view
"Enriched by Hunter". The tag is worked out from the layer, so removing the data removes the tag.

It is not made a "source", because sources mean the communities you know someone from. They feed the
export and the shared-ground report.

## Two wizards

A **wizard** is a screen that takes you through a job one step at a time. There is one to set Hunter
up and one to fill gaps. Each step says what happens next, has a Back button, and can be left without
harm.

### Set up (once)

Opens from Settings, or from any **Fill gaps** button before Hunter is set up.

```text
 1 What happens        2 Your key                 3 Your limits            Done
 ─────────────────     ──────────────────────     ─────────────────────    ─────────────────
 What is sent: name,   "Get a free key" link      Most credits one run     [ Fill gaps now ]
 email or LinkedIn     [ paste key here      ]    may use     [ 50 ]       [ Later ]
 name, company.        [ Test the key ]           Ask again about a
 Never sent: notes,    ✓ Free plan, 48 credits    miss after  [ 90 ] days
 history.              left, resets 4 January     Never looked up: hidden,
 Each fact can be                                 staff, Do not contact
 removed.
 [ Turn on ]
```

Afterwards a **Hunter** section in Settings shows the same things: on or off, the key (replace or
remove, never shown again), credits left and the limits.

### Fill gaps (each time)

```text
 1 What          2 Who                  3 Check                    4 Run          5 Results
 ────────────    ───────────────────    ───────────────────────    ───────────    ──────────────────
 [x] Role        ( ) Everyone with      214 people chosen          ████░░ 90      41 roles found
 [x] Email           gaps               160 can be looked up       of 160         22 emails found
 [x] Company     ( ) A saved view        54 skipped, and why       [ Stop ]       [ Accept ]
 [ ] Location    (•) The list as        At most 32 credits;                       [ Reject ]
 [ ] Phone           filtered now       48 left                                   [ Undo this run ]
                                        Nothing is sent yet
                                        [ Start ]
```

- **What:** only people missing a ticked item are looked up. Emails you already have are never
  checked.
- **Who:** there is no new search language. The list's own search box, saved views (which can test
  "email is empty" or "company contains X"), source chips and "no email" choose the people.
- **One person:** **Fill gaps** on a card opens at step 3. If there is nothing to match on, it asks
  for a company or web domain.
- **Too few credits:** step 3 says how many people fit, and runs those first.
- A backup is saved before a run. It saves each person as it goes, so a restart can carry on.
- Command line: `rolly enrich --view <view> --dry-run`, and `rolly enrich <id>`.

**Sure answers fill empty boxes by themselves; the rest wait at step 5** (decided). What counts as
sure is the builder's proposal, and is the owner's to change:

| Answer | Sure when |
|---|---|
| Email from Email Finder | Hunter marks it valid and scores it 90 or more |
| Role, company or location from Enrichment | It was matched on the person's own email or LinkedIn link, and the name agrees: the same surname, and the same first name, a short form of it or a common nickname (decided 2026-12-22). The pages read show no score for these |
| Anything that differs from what rolly holds | Never. It is shown for you to accept |

Hunter has no bulk lookup in its API (its bulk tools are upload-a-file screens), so rolly queues
lookups one by one, well under the limit of 15 a second.

## Resilience: retry and backoff

Networks drop and services get busy. rolly waits and tries again, a little longer each time
(**backoff**), and knows when to stop. The settings sit under **Advanced** in the Hunter section, so
the set-up wizard stays three steps.

| Setting | Default | Allowed |
|---|---|---|
| Retries for one request | 3 | 0 to 6 |
| First wait, doubled after each try | 2 seconds | 1 to 30 |
| Longest wait | 60 seconds | 10 to 300 |
| Give up on one request after | 20 seconds | 5 to 60 |
| Requests a second | 5 | 1 to 10 |
| Pause the run after this many failures in a row | 5 people | 2 to 20 |

A **Reset to defaults** button puts them back. Each wait varies a little at random, so retries do not
arrive in step. If Hunter says how long to wait (`Retry-After`), rolly waits that long. If that is
past the longest wait, the run pauses.

| What happens | rolly does |
|---|---|
| No network, timeout, or a Hunter server error (500 and up) | Retry |
| 403, too fast | Retry, and slow down for the rest of the run |
| 429, out of credits | Stop. Waiting will not help |
| 401, bad key | Stop and point to Settings |
| 400, request refused | No retry. Note the person and carry on |
| 451, the person asked to be left alone | No retry. Mark "do not look up" |
| 404, nothing found | Not a failure. Remember the miss |

- **A paused run keeps its place.** **Resume** carries on with the people left, including after
  rolly restarts. People already answered are not asked again.
- **Spending stays capped.** A request that timed out may still have been charged. rolly counts it
  at the most it could cost, and reads the real balance from Hunter at the end. It never goes past
  the run's cap to retry.
- **Nothing fails quietly.** Step 5 lists who failed and why, with **Try these again**.
- Tests use a pretend Hunter and a pretend clock, so no test waits or touches the network.

## Web API

| Call | Does |
|---|---|
| `PUT`, `DELETE /api/admin/hunter` | Save or remove the key and limits |
| `POST /api/admin/hunter/test` | Check the key, show credits |
| `POST /api/people/{id}/enrich` | Look up one person |
| `POST /api/enrich/preview` | Count and cost for a set of list filters |
| `POST /api/enrich/runs`, `GET …/{id}`, `POST …/{id}/stop` | Run, watch, stop |

The list's `GET /api/people` also gains an "enriched" filter.

## Agents (MCP)

A lookup spends money and sends someone's details out, and an agent can be misled by text it reads
(ADR-003). So **agents only read** (decided): they see Hunter facts, where they came from, and who
has gaps. There is no lookup tool. One for a single person could be added later, with its own
approval.

The `phones` field should start as hidden from agents, since a cloud AI passes on what it reads.

## People's rights

A 451 answer means the person asked Hunter to stop using their data. rolly stores nothing, marks
them "do not look up" and tells you. Hunter says you should not process it either. How rolly treats
every other answer is under Resilience above.

Under EU privacy law (GDPR), Hunter's terms make you responsible for what you do with the data you
get. Removing a person's enrichment must be easy, which the layer design gives.

## Order of work, one approval each

| Step | What | Needs |
|---|---|---|
| 0 | A throwaway 25-person trial on the free plan, outside rolly. **Done 2026-12-22** | |
| A | ADR-008 and the README privacy wording | Your yes |
| B | Set-up wizard, key file and the Hunter settings section. **Built 2026-12-22, waiting for review** | The settings redesign merged |
| C | Phone field, Hunter layer, tag, undo. **Built 2026-12-22, waiting for review** | |
| D | Fill-gaps wizard, for one person and for many, and the command line. **Built 2026-12-22, waiting for review.** Tested against a pretend Hunter only | |
| E | Agents can read Hunter facts | |

## Other work in progress

As of 2026-12-22. This branch sits on top of `main`.

- **Settings redesign** (`feat/settings-redesign`): built, not merged. It puts the set-up screens in
  a side menu, and both touch `admin.html` and `admin.js`. It is merged first (decision 6), and
  Hunter becomes one more menu item.
- **Step 8, the remote door:** approved and on `main`. Hunter adds nothing to that door.
- **Step 9, packaging and releases:** started. The licence and notices are on `main`; the release
  set-up is in an open pull request. Hunter needs no new library, so it adds nothing to the notices.
- **Windows:** `main` now builds and tests on Windows. A key file that only you can read needs care
  there, since rolly cannot yet check who else may open a folder on Windows.
- **Migration numbers:** this work uses `0006`, `0007` and `0008`. Whoever merges second renumbers.
- **Build plan:** this is not one of its ten steps. Its own steps are in the table above.

## Decisions to make

Asked one at a time. All are made.

1. May rolly send contact details to Hunter at all? **Decided 2026-12-21:** a 25-person trial first
   (step 0). **Decided 2026-12-22**, after the trial: build it in steps, filling
   gaps only.
2. Where the key is kept. **Decided 2026-12-22:** its own file in the data folder that only the
   owner can read, left out of backups, with `ROLLY_HUNTER_API_KEY` overriding it.
3. How the tag works. **Decided 2026-12-22:** automatic. It is worked out from the Hunter data, so it
   cannot be added or removed by hand.
4. Fill sure results by itself, or review every one. **Decided 2026-12-22:** fill sure ones, review
   the rest.
5. What agents may do. **Decided 2026-12-22:** read only for now. Only the owner runs lookups.
6. Order of work against the settings redesign and step 9. **Decided 2026-12-22:** merge the
   settings redesign first, then build Hunter's screens. Step A does not wait for it, and the first
   release does not wait for Hunter.

## Not checked

- Hit rates come from 25 people only. The cause of the one refused lookup is not known.
- Which paid plans include API access was not shown on the pricing page.
- The last part of Hunter's data processing agreement was not read in full. No rule on keeping API
  results was found.
- Hunter's pages disagree on Domain Search pricing. It is not used here.

## Sources

- [API reference](https://hunter.io/api-documentation/v2)
- [API help article](https://help.hunter.io/en/articles/1970956-hunter-api)
- [Pricing](https://hunter.io/pricing)
- [Terms](https://hunter.io/terms-of-service), [privacy policy](https://hunter.io/privacy-policy),
  [data processing agreement](https://hunter.io/data-processing-agreement),
  [removal requests](https://hunter.io/claim)
- [Hunter's own MCP server](https://hunter.io/mcp): an agent could call it directly, but rolly would
  not record where facts came from, fill only empty boxes, or undo. So it is not proposed.
