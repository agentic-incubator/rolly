# Build plan

Nine steps. Each one ends with a local commit and a stop for the owner's yes before the next begins.
An approval covers the step it was given for, not the one after.

Standing rules for every step:

- Local commits only. No pushes, no GitHub repo, no pull requests, until the owner says so.
- Real contact data never enters git. Tests use made-up people.
- Nothing binds beyond this computer while building or testing.
- `go vet`, the tests and the linter pass before each commit.

| # | Step | Status |
|---|---|---|
| 1 | Repo and write-up | Committed, waiting for the owner's read |
| 2 | Storage, metadata and importers | Next |
| 3 | Bring the owner's data over | Waiting |
| 4 | Web app | Waiting |
| 5 | Admin screens | Waiting |
| 6 | Local MCP | Waiting |
| 7 | Insights and vectors | Waiting |
| 8 | Remote door | Waiting |
| 9 | Explainer and docs | Waiting |

## Step 1: Repo and write-up

The folder, a local git repo, the [decision records](../adr/README.md), the
[architecture page](../architecture.md), the [parity checklist](../specs/parity-checklist.md) and
this plan.

**Done means:** the documents are committed and the owner has read them.

## Step 2: Storage, metadata and importers

The foundation, with no screens yet.

- The Go module, the toolchain pinned in the project, lint and test set-up, and a CI workflow file.
- The data folder: `rolly init`, the lookup order, the full-path settings file, `rolly doctor`.
- The database: tables, upgrades between versions, write-ahead mode, keyword search.
- Metadata: fields, lists, views and settings, with the starter set that matches the page.
- The core: layers, the resolver and its cache, the change journal and undo, merge and unmerge.
- Importers for the page's data, a LinkedIn connections file and a photos file.
- `rolly backup`, and the check that `.rolly/` is never tracked by git.

**Done means:** the tests pass on made-up data, including import, edit and restore, merge and
unmerge, and re-import without losing edits.

## Step 3: Bring the owner's data over

- Pull the page's contact list and its saved store (marks, LinkedIn rows, photos) into
  `.rolly/imports/`.
- Run the importers and compare counts with the page: people, marks, interactions, merges, photos.

**Done means:** the counts match and a spot check of a few people looks right.
**Asks first:** yes. This is the first time real data is touched, so it needs its own go-ahead.

## Step 4: Web app

- `rolly serve`: the two-pane rolodex, served from the program, with a signed-in browser session.
- Every line of the [parity checklist](../specs/parity-checklist.md).
- Fonts built in. The Excel file written by rolly itself.
- Live updates when something changes elsewhere.

**Done means:** every parity line is ticked in a real browser, with screenshots taken on made-up
data.

## Step 5: Admin screens

- Fields, lists, views and settings, with guard rails (a choice in use can be switched off, not
  deleted).
- Tokens: make, scope, revoke.
- Export and import of the metadata as a file.

**Done means:** a new field and a new choice, added in the admin screen, show up in the card, the
filters and the export with no code change.

## Step 6: Local MCP

- `rolly mcp` (stdio) and MCP over local HTTP.
- The read and write tools, scopes, per-field agent access, result caps, untrusted-text marking.
- An activity page listing what agents changed, with undo.
- Set-up notes for each agent on the owner's list, checked against that agent's own documentation.

**Done means:** a protocol test suite passes, and at least two different local agents have looked
someone up and logged an interaction on made-up data.

## Step 7: Insights and vectors

- Pattern reports in SQL, in the app and as an agent tool.
- The vector interface and the built-in engine.
- The RuVector trial on made-up contacts, with a short report: what it adds, what it costs to set up,
  how fast it is.

**Done means:** the reports run with nothing extra installed, and the owner has the trial report.
**Asks first:** yes, before RuVector downloads its model, and again on how far to take it.

## Step 8: Remote door

- Its own decision record first: the sign-in flow, what a remote token may do, how it is switched on
  and off.
- The sign-in flow that hosted clients need, tested in-process.
- A security review before it is called finished.

**Done means:** tests pass with nothing exposed, the review is written up, and the owner has decided
whether to try it with a tunnel they run.
**Asks first:** yes, before anything listens beyond this computer.

## Step 9: Explainer and docs

- The explainer page in willy's style.
- The README, install and privacy guides, and agent skills.
- An honesty pass: every claim in the docs checked against what the code does.

**Done means:** a new reader can install rolly and connect an agent from the docs alone.

## Open questions

Not decided yet. Each will be put to the owner when its step needs it.

- **Licence.** willy and sully are MIT.
- **Public or private repo,** and when to create it on GitHub under `pacphi`.
- **Release tooling** (tagged releases, Homebrew). Left out until there is a repo to release from.
- **Links between contacts** ("introduced by", "works with"). Useful for learning from the network.
  Not in the page today, so not in the first nine steps.

Two choices were made in the design and accepted with it, and are easy to change if the owner
prefers otherwise:

- **Settings use TOML,** like willy and sully. The engineering standards prefer YAML.
- **The data folder is saved as a full path,** so agents started elsewhere find the same database.
