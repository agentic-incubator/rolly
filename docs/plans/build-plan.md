# Build plan

Ten steps. Each one ends with a local commit and a stop for the owner's yes before the next begins.
An approval covers the step it was given for, not the one after.

Standing rules for every step:

- Commits were local only until 2026-12-21. That day the owner had the repo made at
  `agentic-incubator/rolly`, private at first, and the approved work pushed as `main`. Later the
  same day the owner made the repo public. Since the first push, work goes on a branch and a pull
  request, and nothing is merged into `main` without the owner's word.
- Real contact data never enters git. Tests use made-up people.
- Nothing binds beyond this computer while building or testing.
- `go vet`, the tests and the linter pass before each commit.

| # | Step | Status |
|---|---|---|
| 1 | Repo and write-up | Done |
| 2 | Storage, metadata and importers | Done |
| 3 | Bring the owner's data over | Done |
| 4 | Web app | Built, every checklist line ticked (the owner tested the last one on 2026-12-19) |
| 5 | Admin screens | Done (approved 2026-12-19) |
| 6 | Local MCP | Done (approved 2026-12-19) |
| 7 | Insights and vectors | Done (approved 2026-12-19) |
| 8 | Remote door | Done (approved 2026-12-21). Tried once with Claude on the web on practice data; not tried with ChatGPT or real data |
| 9 | Packaging and releases | Started 2026-12-21. The licence, the notices and the release set-up are built; releases since 0.1.0, newest 0.2.0 (2026-12-23) |
| 10 | Explainer and docs | The explainer is online (since 0.2.0). The rest is waiting |

Outside the ten steps: Hunter gap filling and finding colleagues are built (see
[hunter-enrichment.md](hunter-enrichment.md)). What is open is in the [roadmap](../roadmap.md).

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
  in yet. The same checks pass on this computer. (It first ran on 2026-12-21, when the repo was
  made, and passed.)
- **Keyword search is a plain scan** of each person's search text. It is fast enough for a few
  thousand people; a search index can be added if it is ever needed.
- **Views are stored and checked but not yet worked out.** Filters, sorting and the duplicate finder
  come with the web app (step 4).
- **Putting a backup back takes two steps by hand:** unzip it into an empty folder, then run
  `rolly init --data-dir <that folder>`. A test does exactly this. A one-step `rolly restore` command
  was pencilled in for step 5 and did not come with it. It was built with packaging (step 9).
- **The file of page-rule examples cannot be remade from the repo.** It was made by running the
  page's own code, which is private, on made-up input. The script that did it is kept out of the
  repo for that reason.
- **Removed photos stay on disk** so a removal can be undone. Clearing out photo files nothing points
  at was pencilled in for step 5 and did not come with it. It deletes files, so it waits for the
  owner to ask for it.
- **No person has run rolly on Windows.** Since 2026-12-21 it is built for Windows and its tests
  pass on a Windows machine in the checks, but nobody has opened the screens there. On Windows
  `rolly doctor` cannot check who else may open the data folder, and says so.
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

**How it went:** the rolodex opens in a browser and does what the page does. Every checklist line is
ticked: the last one, "Copy invite", was settled by the owner on 2026-12-19.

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
- **The two Copy buttons were proven by the owner.** The browser used for checking does not let a
  page write to the clipboard, so neither could be proven there. The owner clicked Copy on a card in
  their own browser and saw "Copied" (2026-12-18), then tested "Copy invite" and reported that it
  works as wanted (2026-12-19).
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

**How it went:** built, and "done means" was met on made-up people. The owner approved the step on
2026-12-19, after trying the screens on a practice rolodex and asking for the changes listed below.

- **What was built.** A lock in the rolodex's top right corner opens six sections: Settings, Fields,
  Lists, Views, Agents (tokens) and Export / import settings. The rules sit in the core (`internal/core/manage.go`),
  so the browser only draws what the program says is allowed.
- **The "done means" check, in a real browser on made-up people.** A new list ("Tier") with two
  choices, a new field that picks from it, and a new date field ("Birthday") were added in the
  set-up screens. Both fields then showed on a person's card and could be filled in; a new view
  ("Tier is Gold") listed exactly that one person; an automated test reads the two new columns and
  their values back out of the Excel file. No code was changed between adding and seeing.
- **Guard rails, each with a test.** A choice or field in use cannot be deleted, only switched off,
  and the person keeps it. A second choice or field with the same name is refused. A field's kind
  cannot be changed. rolly's own lists, fields and views cannot be deleted. A job only one choice
  can hold is moved, not dropped. "Not rated" stays first. Only the owner can do any of it: a test
  tries nineteen set-up changes as an agent and all are refused.
- **Tokens.** Make one with a name and a scope (look up, or look up and make everyday changes), see
  the secret once, revoke it. rolly stores only a hash. **No door accepts a token yet**: a test
  sends one to every set-up route and to the rolodex's own routes and gets "not signed in" each
  time. The door is step 6.
- **The set-up file.** Saved from one practice rolodex and read into another by a test: the list,
  the choice, the field and a setting came across, a backup was saved first, and no person was in
  the file. Reading a file never deletes and never changes the order of things.
- **Upgrades are safer.** This step changes the database's shape for the first time (format 2).
  rolly now saves a copy of the database in `backups/` before any upgrade, says where it is, and
  refuses to upgrade if the copy fails. Two tests cover it. **The owner's own database upgrades the
  first time a build from this step opens it**, and `rolly doctor` counts as opening it.
- **Nothing in the rolodex changed for existing data.** On a practice copy of the owner's data,
  upgraded to format 2, the list comparison against the page's own answers was run again: every
  view, sort, chip, search, row and counter matched. The card, invite and Excel comparison gave the
  same result as the build from step 4 on the same copy (the known wording differences listed under
  step 4, and nothing else). A list and a field were then added and removed on that copy through
  the set-up screens' API; each change took under 25 thousandths of a second with about 4,800
  people, and the list comparison matched again afterwards.
- **Blank fields save cleanly.** Once the owner has fields of their own, the edit form sends every
  one on each save. A test makes one field of each of the ten kinds, saves a person with all of
  them blank, and checks that nothing blank shows on the card or counts as "in use".
- **Decided while building, and written into [ADR-006](../adr/ADR-006-layers-metadata-journal.md):**
  every field can be used in a view (no separate switch); rolly's own fields can be renamed but not
  moved or hidden; a field's kind is fixed once made; keys of the owner's own pieces start with `x_`.
- **Checked less than fully, said plainly:**
  - Clicked through in the browser: adding a list, two choices and two fields, a refused second
    choice with the same name, the view builder, making a token, filling the new fields in on a
    card, the new view in the filter menu, and the phone-width layout.
  - Checked by automated tests and not by clicking: renaming and its refusals, reordering,
    switching off, deleting, saving settings, and saving and reading the set-up file.
  - The token's Copy button was not proven in the checking browser, for the same reason as "Copy
    invite" in step 4. The box selects the secret so it can be copied by hand.
  - The set-up screens have not been opened on the owner's real folder by anyone.
- **Changed after the owner's first look (2026-12-19).** Settings is now the first section and the
  one the page opens on. "Set-up file" became "Export / import settings", with a box to drop a
  file on. The way in moved from a "Set-up…" chip among the filters to a lock in the page's top
  right corner. The drop box was checked in a browser with a scripted drop (a wrong kind of file
  is refused, a settings file is imported, a file dropped beside the box does not make the browser
  leave the page). Nobody has yet dragged a real file onto it from a folder window. The set-up
  page then gained the same lock, drawn open, in its own top right corner. It is the way back to
  the rolodex, and the "Back to the rolodex" button was removed at the owner's word.
- **Left out, on purpose:**
  - A view's own sort order is stored but not used yet; the list's sort menu decides.
  - Changes to the set-up are journalled but cannot be undone from the journal. Renames are undone
    by renaming back; a set-up file is undone from the backup it saves.
  - `rolly restore` and clearing out unused photo files, both pencilled in for this step, did not
    come with it (see step 2's notes).
  - The page showing what agents changed belongs with the agents' door (step 6).

## Step 6: Local MCP

- `rolly mcp` (stdio) and MCP over local HTTP.
- The read and write tools, scopes, per-field agent access, result caps, untrusted-text marking.
- An activity page listing what agents changed, with undo.
- Set-up notes for each agent on the owner's list, checked against that agent's own documentation.

**Done means:** a protocol test suite passes, and at least two different local agents have looked
someone up and logged an interaction on made-up data.

**How it went:** built, and both halves of "done means" were met on made-up people. The owner
approved the step on 2026-12-19.

- **Built.** `rolly mcp`, the `/mcp` address on `rolly serve`, fifteen tools (seven that read, eight
  that change), the list of what agents changed with undo, and set-up lines for six agents in the
  README.
- **Tested.** The protocol suite covers both ways in and both generations of the protocol: the
  header checks, the status and error codes, tokens (missing, wrong, read-only, revoked
  while rolly is running), field access, the caps, the wrapping, and what the log may hold. A browser check on
  made-up people showed the new list and its Undo working, with no sideways scrolling at phone,
  tablet or desktop width.
- **Decided by the owner (2026-12-19).** Agents may correct or remove a history entry, set channels,
  and undo their own changes (ADR-003).
- **Run with two real agents (2026-12-19, with the owner's go-ahead).** Each looked a made-up
  person up and logged an interaction, in a practice folder, with a token of its own and settings
  given for that one run only (the `mcp add` commands in the README were not run). rolly's own list of what agents changed showed both entries under the right token.

  | Agent | Way in | What it did | Protocol it asked for |
  |---|---|---|---|
  | Claude Code 2.1.353 | Started `rolly mcp` itself | Found the person, then logged a video call | Not recorded |
  | Codex 0.177.1 | Called `/mcp` on a scratch `rolly serve` | Found the person, then logged a meeting in person | 2025-06-18 |

  Both tokens were revoked afterwards, and a revoked one was then refused at the address ("401").
- **Not tried.** Claude Code by address, Codex starting rolly itself, and the other four agents
  (OpenCode, the Claude desktop app, Antigravity, Hermes). Their set-up lines come from each agent's
  own help or documentation, read on 2026-12-19, and the README says so beside each. No real agent
  has yet asked for the newest protocol revision (2026-07-28): that path is covered by the tests
  only.
- **Left for step 7.** The `insights` and `similar_contacts` tools.

Five choices were made while building. They are the builder's, not the owner's, and any of them can
be changed:

1. **`rolly mcp` needs a token too.** An agent that starts rolly itself could have been trusted
   without one. Asking for one means every change carries a token's name, a read-only agent stays
   read-only, and revoking works the same through both ways in.
2. **A read-only token is not shown the tools that change things,** so the agent does not try them.
3. **Answers are wrapped text only.** The protocol also allows a second, structured copy of each
   answer. rolly leaves it out, because that copy would carry other people's text with no marking.
4. **`update_contact` corrects a person's details and nothing else.** Notes go through `add_note`
   (which adds, never replaces) and closeness, status and channels through `set_relationship`.
   Agents cannot change sources, photos or who is hidden.
5. **The address answers ordinary errors with "200".** The specification says which status goes
   with a wrong header, a wrong version and an unknown method, and rolly follows it. For other
   errors it is silent, so rolly sends the error inside a normal reply. This and two smaller gaps
   are marked in the code.

## Step 7: Insights and vectors

- Pattern reports in SQL, in the app and as an agent tool.
- The vector interface and the built-in engine.
- The RuVector trial on made-up contacts, with a short report: what it adds, what it costs to set up,
  how fast it is.

**Done means:** the reports run with nothing extra installed, and the owner has the trial report.
**Asks first:** yes, before RuVector downloads its model, and again on how far to take it.

**How it went:** built on 2026-12-19, and both halves of "done means" were met on made-up people.
The owner approved the step the same day, after deciding to leave RuVector out.

- **Pattern reports.** Five of them: going cold, out of rhythm, where you talk, give and take,
  shared ground. They are on a new Patterns screen (`/patterns`, the chart icon beside the sprocket), in
  `rolly insights`, and in the `insights` tool for agents. They are counted from the database and
  need nothing else installed.
- **Meaning-based search.** One small interface (`internal/vector`) and the built-in engine, which
  asks a model server on this computer. `rolly embed` makes the index and `rolly similar` searches
  it. The Patterns screen has a "Find by meaning" part, and agents get `similar_contacts`. That makes
  17 tools. With no model, no server or no index, each of them says what is missing. None falls back
  to a keyword search.
- **The database is at version 4.** Version 3 marked two kinds of interaction as "you helped" and
  "they helped" and added the "going cold after" setting. Version 4 added the table of vectors and
  two settings. rolly copies the database before each upgrade, as before. The owner's own rolodex is
  upgraded the first time this build opens it.
- **Tested.** The reports, the index and the search have tests in the rulebook, at the agents' door,
  behind the screens and on the command line, all with a pretend model and no network. A browser
  check on made-up people showed all five reports, a search by words, "More like this", the "Make
  the index" button and the two new settings, with no sideways scrolling at phone width. The built-in
  engine was also run once for real, against Ollama on this computer with a model that was already
  there.
- **Two faults found by review and fixed.** Once a person was in the index, undoing their add and an
  import that folds a LinkedIn-only record into its person were both refused by the database. Each
  now has a test that failed before the fix.
- **The RuVector trial.** It did not need the first ask: the model was already on the computer, so
  nothing was downloaded, and nothing was installed. RuVector ran with the network blocked. On the
  same model it gave the same answers as the built-in engine, more slowly, and it needs Node. A
  larger model did better than either. The full report is in
  [ADR-005](../adr/ADR-005-ruvector-optional-engine.md).
- **A second trial, asked for by the owner (2026-12-19).** Can RuVector sort people into themes? On
  54 made-up people with six known themes, its grouping was a little better than textbook k-means
  but swung with luck, and a plain luck-free method in Go matched or beat it. How the vectors are
  made mattered more than the method. No method names the groups or chooses how many. This report
  is in ADR-005 too.
- **Not tried.** LM Studio. The new picture in the architecture page has not been drawn by a
  viewer yet (it is written the same way as the others). A search over thousands of people end to
  end (only the comparing was timed). The two other families of model the built-in engine knows how to label
  (only the pretend server has seen those). Text in languages other than English. More than 56
  people with a real model. RuVector's graph learning and its own vector store. Grouping on real,
  messy notes. The `similar_contacts` tool with a real agent.
- **Decided by the owner (2026-12-19), after both trials.** Leave RuVector out: rolly has one
  engine, the built-in one. Grouping people into themes is parked as a later idea.
- **Not built.** Grouping people into themes. A RuVector engine.

Ten choices were made while building. They are the builder's, not the owner's, and any of them can
be changed:

1. **Reports leave out hidden people and staff,** for the owner and for agents alike.
2. **"Going cold" starts at 90 days** and is a setting (7 days to 10 years).
3. **"Out of rhythm" needs three logged days.** Someone is late when the gap is one and a half times
   their usual one, and at least a week over.
4. **Agents see reports under the same rules as everything else.** A report that would give away a
   field the owner holds back is refused, or loses that column.
5. **The vectors live in the main database,** not in a separate `vectors/` folder as first drawn. One
   file to back up, and the index can still be thrown away and made again.
6. **Meaning-based search is on when a model is named** in Settings. The address must be this
   computer, and starts as Ollama's.
7. **A person's text is** their role, company, place, LinkedIn headline and "about", how you know
   them, your notes and their ten newest history entries, cut at 2,000 characters. The name is left
   out. Hidden people are never sent to the model. Staff are: this is a search, not a report.
8. **The index is made when you ask,** not after every change. The screen and `rolly embed --status`
   say how many people have changed since.
9. **Only the owner makes the index or sees how it is set up.** Agents may search it, and are
   refused while any field it is built from is held back from them.
10. **`rolly meta set` now checks a setting** the way the set-up screens do. Before, the command line
    stored whatever it was given.

## Step 8: Remote door

- Its own decision record first: the sign-in flow, what a remote token may do, how it is switched on
  and off.
- The sign-in flow that hosted clients need, tested in-process.
- A security review before it is called finished.

**Done means:** tests pass with nothing exposed, the review is written up, and the owner has decided
whether to try it with a tunnel they run.
**Asks first:** yes, before anything listens beyond this computer.

**How it went (2026-12-20).** Built, tested and reviewed, then tried once by the owner with Claude
on the web and a practice rolodex. Approved by the owner on 2026-12-21, with the untried parts
kept as written limits: ChatGPT, Claude's phone app, real data, and "End" against a live app.

- **The decision record came first** ([ADR-007](../adr/ADR-007-remote-door-sign-in.md)). The owner
  made three choices: a sign-in is approved in rolly on this computer; the owner picks what each
  connection may do, the same two choices as for local agents; and the door is a switch in set-up
  that takes effect the next time rolly starts.
- **What was built.** A second port on `127.0.0.1` that `rolly serve` opens only when the door is
  on (`--remote-port`, by default the main port plus one). It serves the sign-in addresses and
  `/mcp`, and nothing else. A "Remote door" part on the **Agents** screen: the address, the switch,
  sign-ins waiting, a box to type a sign-in's code into, and the connections with an **End** button.
  The main port now refuses a request that carries a proxy's marks.
- **The database is at version 5.** It added three tables (apps that introduced themselves,
  connections, tokens) and two settings. The two settings stay out of the set-up file, so copying a
  set-up to another computer never switches its door on.
- **No new dependency.** The sign-in is written with the standard library.
- **Tested in-process, with nothing exposed.** Every test uses a made-up address and a pretend app.
  The tests cover a whole sign-in, a look-up and a change that is then undone, and each refusal the
  decision record lists. After the review's fixes and the "Connect an app" button, 48 guards were each
  switched off in turn on a copy of the committed code, and each time at least one test failed. `rolly serve` is tested to open the second port only when the
  door is on, and on `127.0.0.1` only. A browser check on made-up people showed four waiting
  requests with no code among them, a wrong code refused, the right code approved, the connections
  table, and no sideways scrolling at phone width. One whole sign-in was then run by hand against
  that practice copy, on this computer: a look-up worked, a change was refused for a look-up-only
  connection, and 200 junk requests did not stop a renewal.
- **The security review** was done by a second AI reader, started fresh and given the code, not the
  builder's conclusions. No person has reviewed it. It could not forge a token, steal a sign-in
  code or reach the screens through the remote port. It found seven things; ADR-007 lists each and
  what was done. The two that mattered: a stranger could crowd the approval list with look-alike
  requests (fixed: you now approve by typing the code your own browser shows), and a stranger's
  junk could stop an approved app from collecting its tokens (fixed). The same reader then looked
  at the fixes: it agreed both were closed, and found two small leftovers, fixed since. ADR-007 also
  lists the few guards that still have no test of their own.
- **The "Connect an app" button** was the review's last suggestion. It was put to the owner, who
  chose on 2026-12-20 to build it. The door now takes a new app, or a new sign-in, only in the ten
  minutes after the owner presses the button in set-up. A browser check on made-up people showed
  the door refusing before the press, taking an app after it, keeping a half-typed code through a
  redraw, and refusing again once the sign-in was approved.
- **Still open, and narrower.** Inside those ten minutes a stranger who is already knocking can
  still fill the waiting places, and a link that reaches the owner then still opens a real sign-in
  page, which warns against going on. Outside them neither can happen. The question put to the
  owner said the button "would close" both; ADR-007 gives the accurate version. The reviewer read
  the button's code and agreed it does what it says. It also said plainly that a stranger who keeps
  knocking can still turn a new app away during those minutes, and that a tunnel address nobody can
  guess is the real defence. Two small changes followed: a full list of apps now makes room for a
  new one, and the closed page gives its warning first.
- **The trial (2026-12-20).** The owner chose to try it on practice data first, ran a quick tunnel,
  and connected Claude on the web to a rolodex of made-up people. Claude found the sign-in,
  introduced itself, was approved by typed code, looked a person up, added a note that the owner
  then undid, and renewed its one-hour token twice by itself over six hours. The trial found one
  fault: Save on the remote door's form sent an old copy of the form, so switching the door on the
  first time answered "the remote door is off". That is fixed and was checked by hand; the form has
  no automated test. The owner also asked for three changes to the screens while trying it: room
  under the corner buttons, Agents last in the set-up sections, and an on-off switch in place of
  the door's tick box. The tunnel did not last the night, so "End" was not seen refusing a real
  app. The full account is in ADR-007.
- **A lesson from the trial that is not about the door.** A coding agent on this computer, asked
  the look-up by mistake, read the practice folder from disk and wrote to its database as the
  owner. The door's rules do not hold a program that can open the data folder.
- **Not done, and said plainly.** Not tried with ChatGPT, with Claude's phone app, or with real
  data. Two things in the apps' own documents are still not confirmed (they are listed in ADR-007).
  The builder started no tunnel. The owner's own rolodex has not been opened by this build; the
  first time it is, rolly copies the database and upgrades it to version 5.

**Builder's choices the owner can change.** Each is small, and none was asked one by one:

1. Only Claude and ChatGPT may connect: an app must return the browser to one of their published
   addresses. Other hosted apps (Grok, for one) are refused until their address is added.
2. A token lasts one hour, and a connection unused for 30 days ends.
3. A renewal token works once. If a renewal's answer is lost on the way, the app must be approved
   again. That is the price of ending a connection whose renewal token was copied.
4. "Look people up" is already picked on the approval screen.
   Also here: approval is by typing the code, not by pressing a button beside it. That came out of
   the review, and is a tightening of the owner's choice, not a new one.
5. A look-up-only connection is not shown the tools that change things, and is refused if it calls
   one. rolly does not ask the app to come back for more permission.
6. The remote port is the main port plus one.
7. The main port refuses requests that carry a proxy's marks. Someone who puts their own proxy in
   front of rolly's screens on purpose would have to stop.
8. A connection is named after the site it returns to: "claude.ai (remote)", then "(remote 2)".
9. At most 40 apps may be recorded at once (a full list forgets the oldest with no working
   connection to make room), and 10 sign-ins may wait at once. A
   stranger who knows the address can fill those, but only in the ten minutes after the owner
   presses "Connect an app". That turns a new app away for a while and touches nothing else.
10. Sign-ins in progress are kept in memory. Restarting rolly drops them; approved connections stay.
11. Approving a sign-in ends the ten minutes for a new app, so one press of "Connect an app" is for
    one app. The owner chose the button; ending it on approval is the builder's addition.

## Step 9: Packaging and releases

Added on 2026-12-18 at the owner's ask: people should be able to run rolly without installing Go,
releases are made with release-please, and each release offers ready-made downloads for each
system. Homebrew is not needed. The owner placed this step before the explainer, so the install
guide is written once installing works.

Decided by the owner on 2026-12-23: the folder layout, named collections and unsigned downloads
([ADR-009](../adr/ADR-009-rolly-folder-and-collections.md)). The `~/.rolly` folder,
collections and install scripts are built.

- The GitHub repo. It exists since 2026-12-21 at `agentic-incubator/rolly`, and the owner made it
  public that day, so anyone can fetch a release's downloads without signing in.
- release-please, which reads the commit messages and works out the version number, the changelog
  and the tag.
- Ready-made downloads for Mac, Linux and Windows, each for Intel and ARM chips, with a checksum
  and a signed record of how it was built. willy and sully already release this way (release-please
  and GoReleaser), and rolly copies their set-up.
- A one-line installer that picks the right download, checks it against the checksum and puts it in
  place, and a check that installs rolly the way a person would on all three systems.
- Windows, run and tested for the first time.
- The install guide.

To settle with the owner inside this step:

- **Where the data goes for someone who installed a download.** Today the default is `.rolly/` in
  the folder you are in, which suits a developer more than a person who double-clicked a download.
- **"Unknown developer" warnings.** Mac and Windows warn about downloads that are not signed.
  Signing costs money; a short documented fix, as sully uses, costs nothing.
- **Notices for what rolly carries.** Two Go libraries, three typefaces, and a sorting table worked
  out from a JavaScript engine's Unicode data. Their licences should travel with each download.

What a user needs once this is done: a browser. Nothing else is required to run rolly. git is
optional (rolly only asks it whether the data folder is safe from commits), and the optional extras
of later steps (RuVector, a local model, an agent app) are never installed silently.

**Done means:** a person on Mac, Linux or Windows installs rolly from a release with one command and
no Go, and the install check proves it on all three.
**Asks first:** yes. Creating the repo, the first push and the first release all reach beyond this
computer.

**How it is going** (started 2026-12-21, on the owner's word):

- **Who downloads.** Anyone. The owner chose on 2026-12-21 to go public at the first release,
  and then made the repo public themselves later that day, before any release.
- **The licence is MIT**, chosen by the owner on 2026-12-21, the same as willy and sully. The
  copyright line reads "The rolly authors", as willy's reads "The willy authors"; that wording is
  the builder's and is the owner's to change. Every library built into rolly allows it: four are
  MIT, seven are BSD 3-Clause, and the SQLite engine is public domain.
- **Notices.** The owner chose on 2026-12-21 that the licences of what rolly carries are built
  into the program and also packed into each download. `rolly licenses` prints rolly's own licence
  and then [THIRD_PARTY_NOTICES.txt](../../THIRD_PARTY_NOTICES.txt): the eleven Go libraries, Go
  itself, the three typefaces and the Unicode licence for the sorting table. The file is made by
  `go run ./internal/notices/gen` from licence files already on the computer, and a test fails when
  it is out of date. It is about 128 KB. Lists of authors and contributors are left out; the
  licence texts themselves name their copyright holders, as they must.
- **The release set-up** is copied from sully and willy and cut down: release-please keeps one
  "chore: release" pull request up to date and writes the changelog, and merging it tags the
  release; GoReleaser then builds six downloads (Mac, Linux and Windows, each for Intel and ARM
  chips) with a checksum file. Homebrew is left out, as the owner asked. A check on every pull
  request keeps its title in the form the changelog is built from.
- **A practice build** was run on 2026-12-21 in a throwaway copy, never in the working folder
  (GoReleaser empties `dist/` first). It made all six downloads, each about 7 MB and each holding
  the program, `LICENSE`, `THIRD_PARTY_NOTICES.txt` and the README. The Mac one ran, said its
  version, and printed the same notices as the file beside it.
- **Windows.** Since 2026-12-21 the checks build rolly for Windows and run its tests on a Windows
  machine, and they pass. Getting there fixed one fault: `rolly doctor` read a file's mode bits
  to say who else may open the data folder, and Windows does not use those bits, so there it now
  says it cannot check and tells the user to keep the folder inside their own user folder. The
  race detector is left to the Linux and Mac machines. No person has run rolly on Windows yet.
- **The first release,** 0.1.0, was made on 2026-12-23. It was the first run of release-please, the
  upload and the signed build record, and all three worked. 0.2.0 followed the same day. Its
  install check passed on Linux, Windows and an Intel Mac; the Apple-chip Mac job got no machine.
- **The install scripts** are `install.sh` (Mac and Linux) and `install.ps1` (Windows).
  `install_test.go` runs them against a pretend release served on the same computer, so CI checks
  them on the systems it tests. The Mac one was tried by hand against 0.1.0 on an Apple-chip Mac.
- **The uninstall scripts** are `uninstall.sh` and `uninstall.ps1`. They remove the program only
  and are checked by the same test.
- **The install guide** is section 1 of the user guide, not a page of its own (the owner's choice,
  2026-12-23).
- **Settled by the owner on 2026-12-23** ([ADR-009](../adr/ADR-009-rolly-folder-and-collections.md)):
  data goes in `~/.rolly`, and downloads stay unsigned, with the warnings explained in the user
  guide.

## Step 10: Explainer and docs

- The explainer page in willy's style. Written on 2026-12-23 as [`docs/index.html`](../index.html), a
  story called “The Party List”. It is [online](https://agentic-incubator.github.io/rolly/),
  since 0.2.0.
- The README, the privacy guide and agent skills.
- An honesty pass: every claim in the docs checked against what the code does.

**Done means:** a new reader can install rolly and connect an agent from the docs alone.

## Open questions

Not decided yet. Each will be put to the owner when its step needs it.

- **Licence.** Settled by the owner on 2026-12-21: MIT, like willy and sully.
- **Public or private repo.** Settled by the owner on 2026-12-21: a repo under the
  `agentic-incubator` organization, with the owner's own GitHub account as the author. It was made
  private, and the owner made it public later the same day.
- **Themes.** Sorting people into groups by what is known about them. Parked by the owner on
  2026-12-19. The second trial in ADR-005 says what it would take: vectors made for grouping, a way
  to choose how many groups, names for them, and a try on real notes.
- **Links between contacts** ("introduced by", "works with"). Useful for learning from the network.
  Not in the page today, so not in the first ten steps.

Two choices were made in the design and accepted with it, and are easy to change if the owner
prefers otherwise:

- **Settings use TOML,** like willy and sully. The engineering standards prefer YAML.
- **The data folder is saved as a full path,** so agents started elsewhere find the same database.
