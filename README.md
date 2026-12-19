# rolly

**Your rolodex, on your own computer, with a door for your AI agents.**

rolly keeps the people you know in one place: who they are, how you know them, where you have talked,
and what happened last. It runs on your computer, stores everything in a folder you choose, and lets
agents such as Claude or Codex look someone up or log a call for you.

It is the third of a family: [willy](https://github.com/agentic-incubator/willy) reads WhatsApp,
[sully](https://github.com/agentic-incubator/sully) sorts mail, and rolly remembers people.

> [!NOTE]
> **Early days.** The rolodex opens in your browser: the list, the card, filters, merging, imports
> and the Excel file. The set-up screens are built too: your own fields, lists and views. The door
> for agents is not built yet. The [build plan](docs/plans/build-plan.md) says what comes next.

## What it will do

- **The same rolodex you know.** A searchable list on the left, one person's card on the right.
  Filters, sorting, a duplicate finder, merge and unmerge, a history of every call and message.
- **Lists and fields you manage.** Closeness levels, interaction types, sources and your own extra
  fields are set up in an admin screen, not typed into code.
- **Nothing lost.** rolly keeps what each source said and lays your edits on top, so you can always
  restore, unmerge or undo.
- **A guarded door for agents.** Agents connect over MCP. They can look people up and do everyday
  logging. Every change they make is recorded and can be reversed. Merging, importing and exporting
  stay with you.
- **Local by default.** One program, one data folder, no cloud account. A remote door for hosted chat
  apps exists only if you switch it on.
- **Learning from your contacts.** Who is going cold, where you really talk to people, who is like
  whom.

## What works today

Build it with Go 1.26 or newer, then run it from a terminal:

```bash
go build -o rolly ./cmd/rolly
```

| Command | What it does |
|---|---|
| `rolly serve` | Opens your rolodex in a browser, on this computer only. It prints a link that signs you in. Add `--port <number>` to use another port. |
| `rolly demo <new folder>` | Makes a practice rolodex of made-up people, so you can try rolly without your own data. |
| `rolly init` | Makes your data folder (`.rolly/` in the folder you are in) and an empty rolodex. It refuses a folder that git could commit. |
| `rolly doctor` | Checks the folder and the database and says what it finds. It changes nothing. |
| `rolly import page <folder>` | Brings in a copy of the rolodex page's data: contacts, your marks, LinkedIn connections and photos. |
| `rolly import linkedin <Connections.csv>` | Brings in a LinkedIn connections file. |
| `rolly import photos <photos-thumbs.json>` | Brings in a photos file. |
| `rolly backup` | Saves the database and every photo into one file. Add `--to <folder>` to put it somewhere else. |
| `rolly find <words>` | Looks people up by name, email, company, role or place. With `--view`, `--source`, `--details`, `--sort` and `--reverse` it lists people the way the screen does. |
| `rolly show <id>` | Shows everything about one person. The id is the code at the start of each line `find` prints. |
| `rolly meta show` | Shows the lists, fields and views. |
| `rolly meta source <name>` | Sets a source's short label (`--short`), whether it is a core source (`--core yes` or `no`) and its place in the list (`--position`). |
| `rolly meta set <setting> <value>` | Fills in a setting, such as `owner_name` or `newsletter_name`. |

To try it without your own data:

```bash
./rolly demo ~/rolly-practice
```

```bash
./rolly serve --data-dir ~/rolly-practice
```

Open the link `rolly serve` prints. It signs that browser in and stops working when rolly stops. To
stop rolly, press Ctrl+C in the terminal.

### Shaping it to fit you

Click the lock in the top right corner of the rolodex (or open `/admin`) to change what rolly keeps
and shows. Nothing here needs code.

| Section | What you can do |
|---|---|
| **Settings** | The title, your name, the newsletter name and link, the invite wording, the page size. |
| **Fields** | Add your own: a birthday, a tier, a "met at". Pick the kind (text, date, number, yes or no, a choice from a list, links and more) and whether it is your own mark or a fact about the person. A new field shows on every card, can be used in a view, and gets a column in the Excel file. |
| **Lists** | Rename, reorder, add and switch off the choices in each list, and say what a choice means (for example, which closeness levels count as warm). Make lists of your own for your fields. |
| **Views** | Save a filter under a name, built from up to eight conditions. It joins the rolodex's filter menu. |
| **Agents** | Make an access token for each AI agent and revoke it later. The secret is shown once. Nothing accepts tokens yet; that door is the next build step. |
| **Export / import settings** | Export your settings, lists, fields and views to one file (no people in it), or import one by dropping it on the page. Importing only adds and updates, and a backup is saved first. |

rolly guards what it cannot safely undo. A choice or a field that someone already uses can be
switched off but not deleted: it stays on the people who have it and is no longer offered. The
pieces that came with rolly can be renamed but not removed.

When a newer rolly needs to change the database's shape, it first saves a copy of the database in
your `backups` folder, tells you where, and stops if it cannot make the copy.

Every import saves a backup first, and can be run again without losing your notes or edits. To put a
backup back, unzip it into an empty folder and run `rolly init --data-dir <that folder>`. To keep
your data somewhere else, say where when you set up: `rolly init --data-dir ~/rolodex`.

## Read more

- [How rolly is put together](docs/architecture.md)
- [The decisions, and why](docs/adr/README.md)
- [The build plan](docs/plans/build-plan.md)
- [Everything it has to match](docs/specs/parity-checklist.md)

## A word on privacy

rolly holds other people's details. They stay in a folder on your computer and never enter this
repo's history. A test fails, and a commit check can refuse, if a data file is ever added to git. A
backup file holds the same details, so keep it as private as the folder itself. One limit is worth knowing: when a cloud AI looks someone up, that person's details go
to that AI's company as part of the chat. Only a model running on your own computer keeps a lookup
fully private.

## Thanks

rolly borrows its shape from [willy](https://github.com/agentic-incubator/willy) and
[sully](https://github.com/agentic-incubator/sully) (both MIT): one Go program, a settings file in
TOML, a `doctor` command, and commands laid out one per file.

The screens are set in three open typefaces, built into the program so nothing is fetched from the
internet: [Bricolage Grotesque](https://github.com/ateliertriay/bricolage),
[Inter](https://github.com/rsms/inter) and [JetBrains Mono](https://github.com/JetBrains/JetBrainsMono),
each under the SIL Open Font License 1.1. [FONTS.md](internal/web/FONTS.md) lists every file.
