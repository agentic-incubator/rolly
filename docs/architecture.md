# How rolly is put together

> **This describes rolly as built. What is planned or not yet tried is in the [roadmap](roadmap.md).

rolly is a private rolodex that runs on your own computer. It shows your contacts in a browser, keeps
everything in one folder you choose, and lets AI agents look people up and log what happened, through
a guarded door.

## The big picture

```mermaid
flowchart TB
  you["You, in a browser"]
  local["Agents on this computer<br/>Claude, Codex and others"]
  hosted["Hosted chat apps<br/>only if you turn it on"]

  web["Web app<br/>rolodex and admin screens"]
  mcp["MCP server<br/>stdio and local HTTP"]
  remote["Remote door<br/>sign-in required"]

  core["rolly core<br/>one rulebook for everything"]

  data[("Data folder<br/>SQLite file and photos")]
  journal[("Change journal<br/>who changed what, undo")]
  search["Search and insights<br/>vectors are optional"]

  you --> web
  local --> mcp
  hosted -.-> remote
  web --> core
  mcp --> core
  remote -.-> core
  core --> data
  core --> journal
  core --> search
```

The one idea to hold on to: **every door goes through the same core.** The browser and an agent
cannot follow different rules, because there is only one place where rules live. That is also why
every change, whoever made it, ends up in the same journal and can be undone the same way.

## The parts

rolly is one Go program. Inside, it is split into packages with one job each.

| Part | Job |
|---|---|
| `cmd/rolly` | The commands: `init`, `collections`, `doctor`, `import`, `backup`, `restore`, `serve`, `mcp`, `find`, `show`, `insights`, `enrich`, `embed`, `similar`, `meta`, `demo`, `licenses`, `version` |
| `internal/datadir` | Finds the data folder, reads and writes the settings file, and asks git whether the folder is safe from commits |
| `internal/store` | The SQLite database: tables and upgrades between versions. It opens a database but never makes one by accident |
| `internal/meta` | The definitions of fields, lists, views and settings, and the starter set |
| `internal/core` | The rulebook. Works out what a contact looks like from its layers, applies changes, writes the journal, handles merge and undo, searches, and runs the imports |
| `internal/pagerules` | The rolodex page's text rules, carried over exactly: name sorting, LinkedIn keys and ids, reading a connections file |
| `internal/pagedata` | Reads a folder holding a copy of the page's data, and says which parts are missing |
| `internal/backup` | Saves the database and every photo into one file |
| `internal/intake` | Runs an import safely: a backup first, then the import, then a kept copy of the file |
| `internal/export` | Writes the Excel file |
| `internal/web` | The browser screens (built into the program) and the small API they call |
| `internal/demo` | A practice rolodex of made-up people, for trying rolly and for tests |
| `internal/mcp` | The door for agents: the protocol, the tools, the wrapping of other people's text, and the two ways in |
| `internal/auth` | The sign-in code and the browser session. (Access tokens and their scopes live in `internal/core`, so the rulebook decides what a token may do.) |
| `internal/vector` | Turns text into vectors and compares them, behind one small interface. Its built-in engine asks a model server on this computer and refuses any other address. (The pattern reports and the search itself are part of the rulebook: `insights.go` and `meaning.go` in `internal/core`.) |
| `internal/remote` | The opt-in remote door: the sign-in addresses a hosted chat app needs, and `/mcp` for an app the owner approved. It keeps no rules of its own: what a connection may do is decided in `internal/core` (`remote.go`) |
| `internal/hunter` | Talks to Hunter.io to fill gaps, only when the owner asks (ADR-008). One fixed address, the key in a header and in a file of its own, no redirects, patient retries |

| `internal/enrich` | Who can be looked up with Hunter, what it may cost, the run itself, and finding colleagues |
| `internal/notices`, `licenses.go` | Gathers the licences of everything built in, and builds them into the program |
| `internal/repocheck` | One test: git tracks no personal data |

Every part and command above is built. The first release, 0.1.0, was made on 2026-12-23.

## The browser door

`rolly serve` shows the rolodex at an address on your own computer. Three things had to be true for
that to be safe, because any web page open in your browser can try to call an address on your
computer.

```mermaid
flowchart LR
  ask["A request arrives"]
  a{"Sent to this<br/>computer's address?"}
  b{"Sent by rolly's<br/>own page?"}
  c{"Signed-in<br/>browser?"}
  ok["Answered"]
  no["Refused"]

  ask --> a
  a -- yes --> b
  a -- no --> no
  b -- yes --> c
  b -- no --> no
  c -- yes --> ok
  c -- no --> no
```

- **This computer's address.** rolly listens on `127.0.0.1` only, and refuses a request that names
  any other host. That stops a trick where an outside web address is pointed at your computer.
- **rolly's own page.** A request that another site caused is refused. A change must also say it
  came from rolly's own address.
- **A signed-in browser.** `rolly serve` prints a link that holds a sign-in code, new each time rolly
  starts. Opening it signs that browser in and takes the code out of the address bar. The session lives in memory:
  it ends when you sign out, after twelve idle hours, or when rolly stops. Scripts cannot read the
  session cookie, and other sites cannot send it.

The page itself is built to be boring: no code or styles written into the page, nothing loaded from
anywhere else, and contact text is always placed as text, never as page markup. So a note that
contains code is shown, not run.

**How the page keeps up.** Every two seconds the page asks rolly for one number that moves whenever
the database changes, whoever changed it. When it moves, the list and the open card are read again.
If you are typing in the card, the redraw waits until you are done.

**Lists are worked out in the core.** The browser sends the search words, the filters and the sort,
and gets back the rows to show, 200 at a time. The same code serves `rolly find`, and serves the
agents' tools, so a list means the same thing through every door. Names are sorted in the order a
browser sorts them, using a table built into the program.

## Where data lives

One folder holds a rolodex ([ADR-004](adr/ADR-004-data-folder-configurable.md)). `rolly init`
makes it at `~/.rolly/data/contacts`
([ADR-009](adr/ADR-009-rolly-folder-and-collections.md)). You can put it anywhere with
`rolly init --data-dir`, and point one run elsewhere with `--data-dir` or `ROLLY_DATA_DIR`.

```text
~/.rolly/
  config.toml     which data folder opens by default
  data/
    contacts/     a data folder
      rolly.db      the SQLite database
      photos/       image files
      imports/      files brought in, kept so an import can be re-run
      backups/      backup zips (database and photos), and a .db copy made before each upgrade
      hunter.key    your Hunter key, if you added one; backups leave it out
    ces-2027/     another collection, laid out the same way
```

The settings file holds the folder's full path, so an agent that starts rolly from some other folder
still opens the same database. A **collection** is a data folder under `data/` that `--collection
<name>` opens. Each has its own database, photos, backups, set-up, agent tokens and Hunter key, and
making one does not change the default. A settings file in the older place, `~/.config/rolly/config.toml`, is
still read while there is no newer one. If rolly cannot find the folder it stops and says so; it
never starts a fresh empty database by surprise. `rolly init` keeps to the folder the settings file
already names.

## How a person is stored

A person is a stack of layers, not one row ([ADR-006](adr/ADR-006-layers-metadata-journal.md)).

```mermaid
flowchart LR
  s1["Source layer<br/>member directory"]
  s2["Source layer<br/>LinkedIn export"]
  e["Edit layer<br/>your corrections"]
  m["Mine layer<br/>closeness, status, notes"]
  r["What you see<br/>worked out, cached"]

  s1 --> r
  s2 --> r
  e --> r
  m --> r
```

- **Source layers** hold what each source said. Importers write them.
- **The edit layer** holds your corrections. It wins over the sources.
- **The mine layer** holds what only you know: how close you are, where you have talked, your notes.
- **What you see** is worked out from those and cached, so lists stay fast.

Because nothing is overwritten, "restore original", "unmerge" and "unhide" are always possible, and a
fresh import never wipes your edits.

### How a person is worked out

The order matters, and it is the page's order:

1. Start from the page's own record of the person (or their LinkedIn row, if LinkedIn is all there is).
2. LinkedIn fills gaps. It adds an email, a link and a source, and fills an empty company, role or
   location. It never replaces what was there.
3. Your edit replaces whole fields.
4. Your marks are added: closeness, status, channels, note.
5. Anyone merged into this person is folded in: emails, links, sources and evidence are combined, and
   empty fields are filled. The fold is worked out each time and never stored, which is why an
   unmerge gives both people back exactly as they were.

What Hunter said, if you asked it ([ADR-008](adr/ADR-008-hunter-gap-filling.md)), is one more source
layer. It is laid after your edits and before your marks, fills only boxes that are still empty,
and is never a person's first record. (A person you add from "Find colleagues" is your own
addition with Hunter's facts laid over it.)
A box you emptied stays empty. Removing the layer takes back everything it filled.

### Taking a change back

- **Undo** puts a value back only if it is still what the change left. If something has changed it
  since, the undo is refused and nothing moves, so an old undo can never wipe out newer work.
- **Unmerge** follows the same rule for what the merge added to your marks. A closeness or status you
  changed after the merge stays as you set it.
- **An import is not undone from the journal.** `rolly import` saves a backup first, and that backup
  is the way back: `rolly restore <backup.zip>`. It takes only the database and photos from the file,
  writes only where there are no contacts, and switches off every agent token, chat app and the
  remote door.

### Bringing data in

- **The page's data** is read from a folder: the contact list (`contacts.json`, or the saved page as
  `page.html`), and where present `marks.json`, `linkedin.json` and `photos.json`. A missing part is
  reported, never guessed.
- **Importing again is safe.** Contacts and connections are updated in place. Your marks are brought
  in only for people rolly holds nothing of yours about yet (`--marks first`, the default). The other
  choices are `skip` and `replace`.
- **Labels become list keys.** A label the lists have never seen is added as a new choice and
  reported, so nothing is dropped and nothing fails.
- **A LinkedIn connection finds its person again** when the contact list changes: by email first,
  then by profile link, as the page did. One exception: if you have written notes on a
  LinkedIn-only person who now also appears in the contact list, the two are left as separate people
  for you to merge, so your notes are never stranded.
- **Marks with no home are reported.** If the marks name an id that no contact has, they are counted
  and listed, not imported.

### The tables

Three small pictures, so each stays readable. First, how one person is stored.

```mermaid
erDiagram
  CONTACT ||--o{ RECORD : "has layers"
  CONTACT ||--|| CONTACT_RESOLVED : "is shown as"
  CONTACT ||--o{ MEMBERSHIP : "belongs to"

  CONTACT {
    text id PK
    int seq "order of arrival"
    text merged_into FK
    int hidden
    text created_by
  }
  RECORD {
    int id PK
    text contact_id FK
    text layer "source, edit or mine"
    text source_kind "page, linkedin or hunter"
    text source_key
    json data
  }
  CONTACT_RESOLVED {
    text contact_id PK
    json data
    text sort_first
    text sort_last
    text search_text
    text root_id "who they were merged into"
  }
  MEMBERSHIP {
    text contact_id FK
    int position
    text source_key
    text detail "cohort"
    json seen_in
    int posts
    date last_seen
  }
```

`CONTACT_RESOLVED` and `MEMBERSHIP` are worked out from the layers. They can be deleted and rebuilt at
any time.

Next, what collects around a person over time.

```mermaid
erDiagram
  CONTACT ||--o{ INTERACTION : "has"
  CONTACT }o..o{ PHOTO : "is matched to"
  CONTACT ||--o{ MERGE : "absorbed"

  CONTACT {
    text id PK
  }
  INTERACTION {
    text contact_id PK
    text id PK "unique for that person"
    date happened_on
    text type_key
    text body
    int logged_at
    text from_contact "set by a merge"
    int removed_at
  }
  PHOTO {
    int id PK
    text origin "import or mine"
    text match_key "contact id or LinkedIn name"
    text file
    text mime
  }
  MERGE {
    text primary_id PK
    text secondary_id PK
    int merged_at
    json receipt
  }
```

Two details that differ from what you might expect:

- **A history entry is known by the person and its own id together.** The page's ids are kept, and a
  merge copies an entry onto the main record under the same id, so the id alone is not unique.
- **A photo is filed under a key, not tied to one person.** Your own photo of someone is filed under
  their contact id and always wins. An imported photo is filed under a contact id or a LinkedIn
  profile name, and reaches whoever has that id or that profile link, even if they arrive later.
  Photo files are named after their contents, so the same picture is stored once.

Last, the tables that hold the metadata you manage, the access tokens and the history of changes.

```mermaid
erDiagram
  VOCAB ||--o{ VOCAB_OPTION : "offers"
  FIELD_DEF }o--o| VOCAB : "may use"
  TOKEN ||--o{ CHANGE : "made"

  CHANGE {
    int id PK
    text at
    text actor
    text action
    json before
    json after
    int undone_by
  }
  FIELD_DEF {
    text key PK
    text label
    text type
    text layer
    text vocab_key FK
    text agent_access
    int on_card
    int exported
    int active
  }
  VOCAB {
    text key PK
    text label
  }
  VOCAB_OPTION {
    text vocab_key FK
    text key
    text label
    int rank
    json meaning
  }
  TOKEN {
    text id PK
    text name
    text hash
    text scope
    int created_at
    int last_used_at
    int revoked_at
  }
  VIEW_DEF {
    text key PK
    text label
    json filter
    text sort
    int active
  }
```

Also there, and left out of the pictures to keep them readable: `SETTING`, `IMPORT_RUN` (a log of
imports) and `EMBEDDING` (one vector per person for meaning-based search: a copy that can be thrown
away and made again), and the tables for agents at the remote door and for Hunter runs.

## Metadata: the part you manage

The lists and fields that were fixed in the old page become things you edit in an admin screen.

| You define | Examples | What reads it |
|---|---|---|
| **Fields** | "Birthday" (date), "Met at" (text), "Tier" (single choice) | The contact card, the edit form, filters, export columns, agent tools |
| **Lists** | Closeness levels, interaction types, outreach statuses, channels, sources | Chips and dropdowns, validation, pattern reports |
| **Views** | "Warm or closer", "No email yet", "Ready to invite" | The filter menu, the `run_view` agent tool |
| **Settings** | Your name, the page title, the invite wording | Screen text and templates |

You reach all of this from the sprocket at the right end of the rolodex's row of filters. The browser draws the screens; the rules
live in the program, which tells the browser what each list allows.

```mermaid
flowchart LR
  you["You, in the set-up screens"] --> check["rolly checks the change<br/>(in use? a job only one can hold?)"]
  check -->|allowed| save["Saved whole, and noted in the journal"]
  check -->|not allowed| why["Refused, with the reason in plain words"]
  save --> card["Cards and the edit form"]
  save --> menu["The filter menu"]
  save --> excel["The Excel file"]
```

- **What you make is marked as yours.** Its key starts with `x_`, so a later rolly can add pieces of
  its own without clashing with yours.
- **In use means switch off, not delete.** A choice or field someone already has stays on them and
  is no longer offered. Counts of who uses what are shown beside each one.
- **A view is one to eight conditions, all of which must hold.** Each compares a field (is, contains,
  before, after, at least, at most, has a value, is empty, by the kind of field) or uses one of
  rolly's ready-made tests, such as "ready for the newsletter invite".
- **The settings file** ("Export / import settings") carries settings, lists, fields and views between rolodexes. It holds no
  people and no tokens. Reading one only adds and updates, after a backup.
- **Tokens** are stored only as a fingerprint (a SHA-256 hash). The secret is shown once, when the
  token is made. A revoked token is kept, marked, so the history still says who did what.
- **Upgrades copy first.** When a newer rolly changes the database's shape, it saves a copy in
  `backups/` before it starts and refuses to go on if it cannot.

Each list choice carries its **meaning**, not just a label. A closeness level has a rank. A status can
block newsletter invites. An interaction type can name the channel it implies. The code asks "does
this level count as warm?" and never "is this level called Warm?", so you can rename anything.

## What agents can do

Agents connect over MCP ([ADR-002](adr/ADR-002-mcp-local-first-opt-in-remote.md)) and get a short,
safe set of tools ([ADR-003](adr/ADR-003-agent-writes-tracked-and-reversible.md)).

| Tool | Does | Needs |
|---|---|---|
| `describe_schema` | Lists the fields and choices that exist right now | read |
| `search_contacts` | Finds people by words and filters | read |
| `get_contact` | Shows one person, with history | read |
| `list_views`, `run_view` | Lists the saved views and runs one | read |
| `list_interactions` | Recent interactions, for one person or everyone | read |
| `find_duplicates` | Possible duplicate records | read |
| `insights` | A pattern report: going cold, out of rhythm, where you talk, give and take, shared ground | read |
| `similar_contacts` | People found by meaning: like some words, or like one person. Only when the owner has set up a model and made the index | read |
| `log_interaction`, `update_interaction`, `remove_interaction` | Keeps the history | write |
| `set_relationship` | Closeness, status, channels | write |
| `add_note` | Adds to the notes | write |
| `add_contact`, `update_contact` | Adds or corrects a person | write |
| `undo_change` | Reverses a change this token made | write |

`insights` and `similar_contacts` follow the same sight rules as the rest. A report that would give away a field
the owner holds back from agents is refused or loses that column. `similar_contacts` is refused
while any field the index is built from is held back, because who comes up would give it away.

Not offered to agents at all: merge, hide, import, full export, Hunter lookups and finding colleagues, and anything in the admin
screens.

**Two ways in, one set of rules.** `rolly mcp` talks over standard input and output to an agent that
starts it. `rolly serve` answers agents at `/mcp`. Both hand each request to the same code, and both
need a token on every request, so a revoked token stops working at once.

```mermaid
flowchart LR
  a1["An agent that<br/>starts rolly"] -->|"rolly mcp<br/>token in ROLLY_TOKEN"| d["One dispatcher<br/>internal/mcp"]
  a2["An agent that<br/>calls an address"] -->|"/mcp on rolly serve<br/>bearer token"| g["The address's gate"]
  g --> d
  d -->|"who is asking?"| t["Token check<br/>in the core"]
  d --> tools["The 17 tools"]
  tools --> core["The core:<br/>rules, journal, undo"]
```

What the code does with a request:

- **The tool list is worked out on every request** from the lists, fields and views as they are now.
  A choice you add is offered at once, and a field you hold back from agents is in no tool and no
  answer. A token that may only read is not shown the tools that change things.
- **Answers are capped.** A list gives 25 people at a time and never more than 50. Long text is cut
  and says so. There is no tool that returns everything.
- **Answers are wrapped.** Everything a tool returns sits between two marker lines that say it is
  other people's text. The markers carry an id made fresh each time rolly starts, so a note cannot
  fake the closing line.
- **A refusal says why,** in plain words the agent can act on: a misspelt argument, a choice that
  does not exist, a person it may not see.
- **The log names no one.** It records the method, the tool and the token's name. It never records
  what was asked for or what was answered.

**The address has a gate of its own.** It is not the one the screens use. It answers only when the
request names rolly's own address, did not come from a web page on another site, carries a token and
sends JSON. A signed-in browser's session opens nothing there, and a token opens none of the screens.

rolly speaks two generations of the protocol: the 2026-07-28 revision, where every request stands
alone, and the older revisions back to 2024-11-05 that begin with a handshake. The parts of the
specification the code relies on are quoted beside it in `internal/mcp`.

## The remote door

A hosted chat app (Claude on the web, ChatGPT) runs on its company's computers, so it cannot call an
address on yours. The remote door ([ADR-007](adr/ADR-007-remote-door-sign-in.md)) is how the owner
lets one in. It is built to the published rules for both apps and passes rolly's tests. **It was
tried once, with Claude on the web and a practice rolodex (2026-12-20). It has not been tried with
ChatGPT or with real data.**

```mermaid
sequenceDiagram
  participant App as Chat app (its company's servers)
  participant Br as Your browser
  participant Door as Remote door (its own port)
  participant Setup as Set-up screens (main port)
  Note over App,Door: Everything from outside reaches the door through your tunnel
  Setup->>Door: You press Connect an app (ten minutes start)
  App->>Door: Who signs me in?
  Door-->>App: Two small files with the addresses
  App->>Door: I am an app, and I return to claude.ai
  Br->>Door: This app asks to connect
  Door-->>Br: A page with a short code, no form
  Setup->>Setup: You type that code, pick what it may do, press Approve
  Br->>Door: (the page checks again)
  Door-->>Br: Go back to the app, with a one-time code
  App->>Door: One-time code and my proof
  Door-->>App: A token for one hour, and a renewal token
  App->>Door: Look up Ada Example (with the token)
```

What keeps it safe:

- **A port of its own.** `rolly serve` opens a second port on `127.0.0.1` only when the door is
  switched on. It answers the sign-in addresses and `/mcp`, and "Nothing here" to everything else:
  no screens, no set-up, no photos. The owner points the tunnel at that port.
- **The main port refuses tunnelled requests.** A request that carries a proxy's marks
  (`X-Forwarded-For`, `Forwarded`, `Via` and the like) gets a refusal from the screens and the local
  door alike. This is a second guard, not the first: a tunnel that adds no marks would pass it.
- **One setting holds the public address.** Every address rolly publishes is built from it, never
  from what a request claims.
- **Approval happens here, by typed code.** The public page shows who is asking and a short code.
  It has no form and takes no password. The owner types that code in the set-up screens, which only
  this computer can reach, and picks what the app may do. The set-up screens are never told the
  code, so a request a stranger started cannot be approved by mistake. Only the browser that
  started a sign-in can finish it.
- **Tokens are rolly's own, kept as fingerprints.** One hour for the token; the renewal token is
  swapped each time it is used, and using an old one ends the connection. A token made for one
  address is refused after the address changes. Local and remote tokens never work at each other's
  door.
- **New apps only when the owner asks.** The door takes an app's introduction, or a new sign-in,
  only in the ten minutes after the owner presses "Connect an app" in set-up. It starts closed, a
  restart closes it, and approving a sign-in closes it. Apps already approved are not touched.
- **Only known sites.** An app may introduce itself only if it returns the owner's browser to
  Claude's or ChatGPT's published address. rolly never downloads a file about an app. Any account
  on those sites can ask; the owner's approval decides who gets in.
- **Off means off.** Switching off, or changing the address, ends every connection and deletes every
  remote token.

What it does not stop, said plainly: in the ten minutes after the owner presses "Connect an app",
a stranger who knows the public address and keeps knocking can take the ten waiting places, or
use up the count of introductions for a minute at a time, and so turn the owner's own app away. A
flood of introductions can also push out an app that has introduced itself and is not yet
approved; its sign-in then ends with a plain refusal. And a link that reaches the owner in those minutes can open a
real sign-in page; the page warns against going on. ADR-007 records the security review, what it
found, and what each guard does and does not do.

Sign-ins in progress, and the ten minutes for a new app, are kept in memory, so restarting rolly
drops them. Connections and tokens are
in the database (version 5): `remote_client`, `remote_grant` and `remote_token`.

## Safety

- **Local means local.** The web app and local MCP listen on `127.0.0.1` only.
- **Localhost is not private by itself.** Any web page open in your browser can try to call an address
  on your own computer. So rolly checks where each request came from and asks for a token or a signed-in
  session on every call, including the browser's own.
- **Tokens** are stored as hashes, carry a scope, and can be revoked.
- **Contact text is data.** Notes and profile text written by other people are handed to agents marked
  as untrusted, so an instruction hidden in a headline is not followed.
- **Several programs, one file.** The browser server and each agent's `rolly mcp` share the database.
  SQLite's write-ahead mode and a wait-and-retry rule keep them from tripping over each other, and
  the open browser page picks up an agent's change by asking whether the database has changed.
- **Remote is off** until you turn it on. It has a port of its own, serves only the sign-in and
  `/mcp`, and lets in only an app you approved on this computer. See [The remote door](#the-remote-door).
- **Nothing is fetched from the internet to run rolly.** The page's three typefaces are built in
  (their licences travel with them), and the Excel file is written by rolly itself.

One limit that no design removes: when a cloud AI looks someone up, that person's details go to that
AI's company as part of the chat. Only a model on your own computer keeps a lookup fully private. And if you turn on Hunter, the details a lookup needs go to
Hunter.io.

## Learning from your contacts

Two tiers ([ADR-005](adr/ADR-005-ruvector-optional-engine.md)).

**Pattern reports** are counted from the database and always work, with nothing else installed. They
are on the Patterns screen (`/patterns`), in `rolly insights` and in the `insights` tool for agents:

- **Going cold:** people you rated warm or closer with nothing logged for a while, and how they were
  last reached. "A while" is a setting (90 days to start with).
- **Out of rhythm:** people you are usually in touch with more often than this, by their own pattern.
- **Where you talk:** how many history entries came through each channel, and with how many people.
- **Give and take:** how often you helped someone and how often they helped you.
- **Shared ground:** companies and places that two or more people have in common.

Hidden people and staff are left out of every report.

**Meaning-based search** needs an embedding model: "people who do bookkeeping for property firms",
or "who is like this person". It is on the same screen ("Find by meaning"), in `rolly embed` and
`rolly similar`, and in the `similar_contacts` tool.

```mermaid
flowchart LR
  p["What is known about a person<br/>role, company, place, notes, history"] -->|"text"| m["A model on this computer<br/>(Ollama, LM Studio)"]
  m -->|"a vector"| db[("rolly.db<br/>one small vector per person")]
  q["Your words"] -->|"text"| m
  m -->|"a vector"| c["Compare with every<br/>stored vector"]
  db --> c
  c --> a["The closest people,<br/>best first"]
```

- **It stays on this computer.** The built-in engine refuses any address that is not this computer,
  when the setting is saved, when it connects and if the server tries to send it elsewhere. Only the
  vectors are kept, never the text.
- **Nothing is swapped in.** With no model named, the server not running or no index yet, rolly says
  what is missing and what to do. It never answers with a keyword search instead.
- **The index is a copy.** It is made on request (`rolly embed`, or the button on the screen) and
  can be thrown away and made again. Hidden people are never sent to the model. Someone hidden after
  the index was made is left out of every answer at once, and dropped from the index the next time
  it is made.
- **Not built:** grouping people into themes (parked by the owner). RuVector was tried twice and
  left out; both trial reports are in ADR-005.

## What rolly borrows

- **sully** (MIT): the SQLite store pattern, the MCP server base, vector storage and search
  (`internal/vector`), the untrusted-text wrapper, and the shape of this documentation.
- **willy** (MIT): the explainer page style.
- **The rolodex page** it replaces: the screens, the layout, and the feature list in the
  [parity checklist](specs/parity-checklist.md).

## Filling gaps (ADR-008)

`internal/enrich` decides who can be looked up and what it may cost, and does the run. It reads and
changes the rolodex only through `internal/core`, and talks to Hunter only through `internal/hunter`.
A preview sends nothing about anyone. A run saves a copy of the rolodex first, keeps each person's place as it
goes, and stops at the credit limit. The set-up screen, the steps in `static/fill.js` and
`rolly enrich` are its only callers: no agent can start a lookup.

"Find colleagues" counts for free, then searches a company's web domain for at most 10 people.
Results stay in memory, and only the people the owner ticks are added.
