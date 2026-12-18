# How rolly is put together

> **This is the design, not a description of working software.** Nothing here is built yet. The
> [build plan](plans/build-plan.md) says what gets built in which order, and this page is updated as
> each step lands. The reasons behind each choice are in the [decision records](adr/README.md).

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
| `cmd/rolly` | The commands: `init`, `serve`, `mcp`, `import`, `export`, `backup`, `token`, `meta`, `insights`, `embed`, `doctor` |
| `internal/store` | The SQLite database: tables, upgrades between versions, keyword search |
| `internal/meta` | The definitions of fields, lists, views and settings, and the starter set |
| `internal/core` | The rulebook. Works out what a contact looks like from its layers, applies changes, writes the journal, handles merge and undo |
| `internal/importer` | Brings data in: the rolodex page's data, a LinkedIn connections file, a photos file |
| `internal/export` | Writes the Excel file |
| `internal/web` | The browser screens (built into the program) and the small API they call |
| `internal/mcp` | The MCP server and its tools |
| `internal/auth` | Access tokens, their scopes, and the browser session |
| `internal/insight` | The pattern reports, in SQL |
| `internal/vector` | Meaning-based search behind one interface, with a built-in engine and a RuVector engine |
| `internal/remote` | The opt-in remote door and its sign-in flow |

## Where data lives

One folder holds everything ([ADR-004](adr/ADR-004-data-folder-configurable.md)). By default it is
`.rolly/` beside the code, ignored by git. You can put it anywhere with `rolly init --data-dir`.

```text
.rolly/
  rolly.db      the SQLite database
  photos/       image files
  imports/      files brought in, kept so an import can be re-run
  backups/      dated copies of the database
  vectors/      the optional search index (can always be rebuilt)
```

rolly saves the folder's full path in a small per-user settings file. That way an agent that starts
rolly from some other folder still opens the same database. If rolly cannot find the folder it stops
and says so; it never starts a fresh empty database by surprise.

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

### The tables

Three small pictures, so each stays readable. First, how one person is stored.

```mermaid
erDiagram
  CONTACT ||--o{ RECORD : "has layers"
  CONTACT ||--|| CONTACT_RESOLVED : "is shown as"
  CONTACT ||--o{ MEMBERSHIP : "belongs to"

  CONTACT {
    text id PK
    text merged_into FK
    int hidden
    text created_by
  }
  RECORD {
    text id PK
    text contact_id FK
    text layer "source, edit or mine"
    text source_key
    json data
  }
  CONTACT_RESOLVED {
    text contact_id PK
    json data
    text sort_name
    text search_text
  }
  MEMBERSHIP {
    text contact_id FK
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
  CONTACT ||--o{ PHOTO : "has"
  CONTACT ||--o{ MERGE : "absorbed"

  CONTACT {
    text id PK
  }
  INTERACTION {
    text id PK
    text contact_id FK
    date happened_on
    text type_key
    text body
    text removed_at
  }
  PHOTO {
    text id PK
    text contact_id FK
    text match_key
    text file_path
    text origin "import or mine"
  }
  MERGE {
    text id PK
    text primary_id FK
    text secondary_id FK
    json receipt
  }
```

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
    int remote
  }
  VIEW_DEF {
    text key PK
    text label
    json filter
    text sort
  }
```

Also planned, and left out of the pictures to keep them readable: `SETTING`, `IMPORT_RUN` (a log of
imports), `EMBEDDING` (the built-in vector index), and a keyword-search index.

## Metadata: the part you manage

The lists and fields that were fixed in the old page become things you edit in an admin screen.

| You define | Examples | What reads it |
|---|---|---|
| **Fields** | "Birthday" (date), "Met at" (text), "Tier" (single choice) | The contact card, the edit form, filters, export columns, agent tools |
| **Lists** | Closeness levels, interaction types, outreach statuses, channels, sources | Chips and dropdowns, validation, pattern reports |
| **Views** | "Warm or closer", "No email yet", "Ready to invite" | The filter menu, the `run_view` agent tool |
| **Settings** | Your name, the page title, the invite wording | Screen text and templates |

Each list choice carries its **meaning**, not just a label. A closeness level has a rank. A status can
block newsletter invites. An interaction type can name the channel it implies. The code asks "does
this level count as warm?" and never "is this level called Warm?", so you can rename anything.

## What agents can do

Agents connect over MCP ([ADR-002](adr/ADR-002-mcp-local-first-opt-in-remote.md)) and get a short,
safe set of tools ([ADR-003](adr/ADR-003-agent-writes-tracked-and-reversible.md)).

| Tool (planned name) | Does | Needs |
|---|---|---|
| `describe_schema` | Lists the fields and choices that exist right now | read |
| `search_contacts` | Finds people by words and filters | read |
| `get_contact` | Shows one person, with history | read |
| `list_views`, `run_view` | Lists the saved views and runs one | read |
| `list_interactions` | Recent interactions, for one person or everyone | read |
| `find_duplicates` | Possible duplicate records | read |
| `insights` | Pattern reports: going cold, channel mix, shared sources | read |
| `similar_contacts` | "People like this", when a vector engine is on | read |
| `log_interaction`, `update_interaction`, `remove_interaction` | Keeps the history | write |
| `set_relationship` | Closeness, status, channels | write |
| `add_note` | Adds to the notes | write |
| `add_contact`, `update_contact` | Adds or corrects a person | write |
| `undo_change` | Reverses a change this token made | write |

Not offered to agents at all: merge, hide, import, full export, and anything in the admin screens.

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
  the open browser page picks up an agent's change by watching the journal.
- **Remote is off** until you turn it on, needs a sign-in, and starts read-only.
- **Nothing is fetched from the internet to run rolly.** Fonts are built in, and the Excel file is
  written by rolly itself.

One limit that no design removes: when a cloud AI looks someone up, that person's details go to that
AI's company as part of the chat. Only a model on your own computer keeps a lookup fully private.

## Learning from your contacts

Two tiers ([ADR-005](adr/ADR-005-ruvector-optional-engine.md)).

**Pattern reports** use plain SQL and always work:

- **Going cold:** people you rated warm or closer and have not logged anything with for a while.
- **Channel mix:** where you actually talk to people, overall and per person.
- **Best way to reach:** the channel that has worked most recently with someone.
- **Shared ground:** people who share a source, a company or a place.
- **Rhythm:** how often you are in touch with someone, and who is overdue by their own pattern.
- **Give and take:** how often you helped them and they helped you.

**Meaning-based search** needs an embedding model: "people who do bookkeeping for property firms",
"who is like this person", and grouping people into themes. It works with either a local model server
or RuVector, and says plainly what is missing when neither is set up.

## What rolly borrows

- **sully** (MIT): the SQLite store pattern, the MCP server base, vector storage and search, the
  untrusted-text wrapper, and the shape of this documentation.
- **willy** (MIT): the explainer page style.
- **The rolodex page** it replaces: the screens, the layout, and the feature list in the
  [parity checklist](specs/parity-checklist.md).
