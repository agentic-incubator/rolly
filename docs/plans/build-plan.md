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
| 1 | Repo and write-up | Done |
| 2 | Storage, metadata and importers | Done |
| 3 | Bring the owner's data over | Done |
| 4 | Web app | Built, two checklist lines open, waiting for the owner's read |
| 5 | Admin screens | Next |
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

**How it went:** built as planned, on made-up data only. Left for later steps, on purpose:

- **CI has never run.** `.github/workflows/ci.yml` is written, but there is no GitHub repo to run it
  in yet. The same checks pass on this computer.
- **Keyword search is a plain scan** of each person's search text. It is fast enough for a few
  thousand people; a search index can be added if it is ever needed.
- **Views are stored and checked but not yet worked out.** Filters, sorting and the duplicate finder
  come with the web app (step 4).
- **Putting a backup back takes two steps by hand:** unzip it into an empty folder, then run
  `rolly init --data-dir <that folder>`. A test does exactly this. A one-step `rolly restore` command
  can come with the admin screens (step 5).
- **The file of page-rule examples cannot be remade from the repo.** It was made by running the
  page's own code, which is private, on made-up input. The script that did it is kept out of the
  repo for that reason.
- **Removed photos stay on disk** so a removal can be undone. Clearing out photo files nothing points
  at comes with the admin screens (step 5).
- **macOS and Linux only so far.** Windows has not been built or tested.
- **The pre-commit check is not switched on.** `.githooks/pre-commit` refuses a commit that would add
  data files. Turning it on changes this clone's git settings (`git config core.hooksPath .githooks`),
  so it is left for the owner to run. The same rules run as a test either way.

## Step 3: Bring the owner's data over

- Pull the page's contact list and its saved store (marks, LinkedIn rows, photos) into a folder as
  `contacts.json` (or the saved page as `page.html`), `marks.json`, `linkedin.json` and `photos.json`.
- `rolly init`, then `rolly import page <folder>`.
- Give the owner's sources their short labels and "core" flags, and fill in the settings (owner name,
  newsletter name, sign-up link). These are data, so they go into the database, never into the repo.
- Run the importers and compare counts with the page: people, marks, interactions, merges, photos.

**Done means:** the counts match and a spot check of a few people looks right.
**Asks first:** yes. This is the first time real data is touched, so it needs its own go-ahead.

**How it went:** the owner's data is in `.rolly/`, and none of it is in git.

- **Rehearsed first.** The import was run in a throwaway folder before the real one, because marks
  are only taken once by default.
- **Checked against the page itself.** The saved page's own code was run outside a browser to work
  out every person, and that was compared with rolly person by person: every field, source, flag,
  photo, history entry and merge receipt. Everyone matched. So did a sample of searches, and the
  page's counts for the filters rolly can already work out (shown, staff, hidden, edited, marked,
  logged, with or without email, evidence level, each core source, and two or more core sources).
- **Not checked yet, because rolly cannot work them out yet:** the duplicate finder, the "close" and
  "known" filters, the ready-for-newsletter filters and the invite text. They come with the web app
  (step 4), and the same check can be run again then.
- **One difference, already known:** the default list holds the same people, but not always in the
  same order. The page sorts names the way a browser does; rolly's sort is simpler. Matching it is
  part of the web app (step 4).
- **Three small commands were added to do this through the rulebook, not by hand:**
  `rolly meta source` (a source's short label and core flag), `rolly meta set` (a setting) and
  `rolly show` (one person's card). `rolly find` gained `--offset`.
- **One reader fix.** The page keeps a note of its last LinkedIn import beside the connections. The
  reader now skips it instead of reading it as a person.
- **The checking scripts are not in the repo.** They load the owner's private page. Whether a
  parity-checking tool belongs in the repo is a question for step 4.

## Step 4: Web app

- `rolly serve`: the two-pane rolodex, served from the program, with a signed-in browser session.
- Every line of the [parity checklist](../specs/parity-checklist.md).
- Fonts built in. The Excel file written by rolly itself.
- Live updates when something changes elsewhere.

**Done means:** every parity line is ticked in a real browser, with screenshots taken on made-up
data.

**How it went:** the rolodex opens in a browser and does what the page does. Two checklist lines
are still open, and they are named below.

- **What was built.** `rolly serve` (the two-pane rolodex, a sign-in link, live updates), the Excel
  file, imports from the browser, and `rolly demo`, which makes a practice rolodex of made-up
  people. The list rules (views, filters, sorting, the duplicate finder, counters) moved into the
  core, so `rolly find` lists people exactly as the screen does.
- **The duplicate finder has a test for each of its three rules,** and the list comparison was run
  again on the final build.
- **Checked three ways,** and the [parity checklist](../specs/parity-checklist.md) says which check
  covers each line: in a real browser on made-up people; by automated tests; and against the page's
  own code on a practice copy of the owner's data. That last check compared every view, every sort
  in both directions, the source chips, a sample of searches, every row and counter, every record's
  score, the suggested main record for a merge, who is ready for an invite and the invite text, and
  every cell of the Contacts, Interactions and Sources sheets. All of it matched, apart from the
  wording differences listed below.
- **Sorting like a browser, with no new dependency.** The page sorts names the way a browser does.
  rolly now does the same with a table built into the program. `internal/pagerules/gen/tables.mjs`
  remakes that table; it needs Node, but building rolly does not.
- **The typefaces are built in.** The owner said yes to all alphabets on 2026-12-18. Sixteen font
  files, about 400 KB together, sit in `internal/web/static/fonts/` with each typeface's open font
  licence, and [FONTS.md](../../internal/web/FONTS.md) records where every file came from. In a
  browser the page read its fonts from rolly alone, and fetched another alphabet's file only when
  text in that alphabet appeared.
- **Still open, two lines: the two Copy buttons.** The buttons and their fallback were seen, but the
  browser used for checking does not let a page write to the clipboard. One click in the owner's
  own browser settles it.
- **Checked less than fully, said plainly:**
  - The Excel file was read back by a test, by a second reader and by the Mac's file preview. It has
    not been opened in Excel or Numbers.
  - Reduced motion: the rule is in the stylesheet, but the computer's setting was not switched on to
    watch it.
  - The web app has not been opened on the owner's real folder by anyone but the owner. The
    browser checks used made-up people, and the comparisons read the data from the command line.
- **Different from the page on purpose:**
  - A sign-in screen and a "Sign out" link are new. Signing out also clears every person off the
    page.
  - The chat-handle label comes from the field's own label, on the card and as an export column
    name, where the page has one chat app's name fixed in.
  - Until a sign-up link is set, the invite says "[your sign-up link]" and names no mailing service.
  - The screens say "sources" where the page says "programs".
  - Initials use whole characters, so a name that starts with an emoji or an accented letter gets a
    clean badge.
  - The line about tidy-ups made before import no longer tells the reader to ask an assistant.
  - Import and export results have a line of their own, and the photo import reports this file's
    counts without a running total.
  - A file that is not a connections file is turned away before any backup is made.
- **The owner's own source list now matches the page.** The page lists LinkedIn last among the
  sources; the owner's database had it first, which changed the order of chips and tags. With the
  owner's yes, a backup was saved and one command moved it (`rolly meta source linkedin --position
  <last place>`). After that, the same list comparison was run on the owner's real folder, reading
  only, and everything matched the page.
- **The checking scripts are still not in the repo.** They load the owner's private page.
- **No screenshots are in the repo.** They were taken on made-up people and handed to the owner
  directly. `rolly demo` makes the same screens for anyone.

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
