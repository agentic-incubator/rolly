# rolly

[![The illustrated explainer: Rolly, Moxie and Jot plan a party. What rolly does, how to install it and how to remove it](docs/assets/explainer-badge.svg)](https://agentic-incubator.github.io/rolly/)

[![CI](https://github.com/agentic-incubator/rolly/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/agentic-incubator/rolly/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/github/license/agentic-incubator/rolly)](LICENSE)
[![Release](https://img.shields.io/github/v/release/agentic-incubator/rolly)](https://github.com/agentic-incubator/rolly/releases)

**Your rolodex, on your own computer, with a door for your AI agents.**

rolly keeps the people you know in one place: who they are, how you know them, where you have talked,
and what happened last. It runs on your computer, stores everything in a folder you choose, and lets
agents such as Claude or Codex look someone up or log a call for you.

It is the third of a family: [willy](https://github.com/agentic-incubator/willy) reads WhatsApp,
[sully](https://github.com/agentic-incubator/sully) sorts mail, and rolly remembers people.

> [!NOTE]
> **Early days.** New here? Read the [user guide](docs/user-guide.md), or the
> [illustrated explainer](https://agentic-incubator.github.io/rolly/). Working on the code? Read the
> [maintainer guide](docs/maintainer-guide.md). What is not built or not yet tried is in the
> [roadmap](docs/roadmap.md).

## What it does

- **A rolodex in your browser.** A searchable list on the left, one person's card on the right.
  Filters, sorting, a "Possible duplicates" view, merging 2 to 20 records and unmerging them, a history of every call and message.
- **Drafts and exports.** Writes a newsletter invite for you to copy, and saves your list as an Excel
  file. rolly never sends anything.
- **Lists and fields you manage.** Closeness levels, interaction types, sources and your own extra
  fields are set up in an admin screen, not typed into code.
- **Nothing lost.** rolly keeps what each source said and lays your edits on top, so edits can be
  restored and merges undone. Imports save a backup first, which is how you take one back.
- **A guarded door for agents.** Agents connect over MCP. They can look people up and do everyday
  logging. Every change they make is recorded and can be reversed. Merging, importing and exporting
  stay with you.
- **Local by default.** One program, one data folder, no cloud account. A remote door for hosted chat
  apps exists only if you switch it on.
- **Learning from your contacts.** Who is going cold, where you really talk to people, who is like
  whom.
- **Filling gaps, if you choose.** With your own Hunter.io key, rolly can look up a missing role,
  email, company, location or phone, and find colleagues of someone you know. It is off until you
  set it up.

## Install and use

**Install.** One line: the first is for Mac and Linux, the second for Windows.

```bash
curl -fsSL https://raw.githubusercontent.com/agentic-incubator/rolly/main/install.sh | sh
```

```powershell
irm https://raw.githubusercontent.com/agentic-incubator/rolly/main/install.ps1 | iex
```

**Start.** Make your rolodex, then open it:

```bash
~/.rolly/bin/rolly init
```

```bash
~/.rolly/bin/rolly serve
```

On Windows, write `& "$HOME\.rolly\bin\rolly.exe"` in place of `~/.rolly/bin/rolly`. To type just
`rolly`, as the rest of this page does, add the folder to your terminal's search path: the
installer prints the line for that when it finishes.

**Remove.** This takes away the program and keeps your contacts, backups and settings.

```bash
curl -fsSL https://raw.githubusercontent.com/agentic-incubator/rolly/main/uninstall.sh | sh
```

```powershell
irm https://raw.githubusercontent.com/agentic-incubator/rolly/main/uninstall.ps1 | iex
```

The [user guide](docs/user-guide.md#1-getting-started) covers warnings your computer may show,
checking a download and building rolly yourself.

Installing from a release has been possible since 0.1.0. For release 0.2.0, an automatic check passed
on Linux, Windows and an Intel Mac. The only Apple-chip Mac try was by hand, with 0.1.0. The check is
set to run after each release.

**Commands**

| Command | What it does |
|---|---|
| `rolly serve` | Opens your rolodex in a browser, on this computer only. It prints a link that signs you in. Add `--port <number>` to use another port. If you switched the remote door on, it opens that too, on the next port up (`--remote-port <number>` to choose). |
| `rolly mcp` | Lets an AI agent on this computer use your rolodex. The agent starts this itself; see [Connecting an AI agent](#connecting-an-ai-agent). |
| `rolly demo <new folder>` | Makes a practice rolodex of made-up people, so you can try rolly without your own data. |
| `rolly init` | Makes your data folder (`~/.rolly/data/contacts`, or the one you already have) and an empty rolodex. It refuses a folder that git could commit. |
| `rolly collections` | Lists your collections of contacts and marks the one that opens by default. |
| `rolly doctor` | Checks the folder and the database and says what it finds. It changes nothing. |
| `rolly licenses` | Prints rolly's licence and the licences of everything built into it. |
| `rolly import page <folder>` | Brings in a copy of the rolodex page's data: contacts, your marks, LinkedIn connections and photos. |
| `rolly import linkedin <Connections.csv>` | Brings in a LinkedIn connections file. |
| `rolly import photos <photos-thumbs.json>` | Brings in a photos file. |
| `rolly backup` | Saves the database and every photo into one file. Add `--to <folder>` to put it somewhere else. |
| `rolly restore <backup.zip>` | Puts a backup back, only into a folder with no contacts in it. `--collection` or `--data-dir` says where. |
| `rolly find <words>` | Looks people up by name, email, company, role or place. With `--view`, `--source`, `--details`, `--sort` and `--reverse` it lists people the way the screen does. |
| `rolly show <id>` | Shows everything about one person. The id is the code at the start of each line `find` prints. |
| `rolly insights` | Lists the pattern reports. `rolly insights going_cold` prints one: who is going cold, who is out of rhythm, where you talk, give and take, shared ground. |
| `rolly embed` | Makes the index that finds people by meaning. `rolly embed --status` says where it stands. See [Finding people by meaning](#finding-people-by-meaning). |
| `rolly similar` | Finds people by meaning: `rolly similar <id>` for people like one person, `rolly similar --to "<words>"` for people who match a description. |
| `rolly enrich <id>` | Fills a person's gaps with Hunter.io, sending at once. `--view`, `--details` or `--everyone` choose many, and need `--yes`. `--dry-run` sends nothing; `--resume` and `--undo` carry on or take back a run. |
| `rolly version` | Prints the version. |
| `rolly meta show` | Shows the lists, fields and views. |
| `rolly meta source <name>` | Sets a source's short label (`--short`), whether it is a core source (`--core yes` or `no`) and its place in the list (`--position`). |
| `rolly meta set <setting> <value>` | Fills in a setting, such as `owner_name` or `newsletter_name`. |

**Separate lists.** A collection is a rolodex of its own, with its own people, photos, backups,
set-up, agent tokens and Hunter key. Make one, then add `--collection` to any command that reads or
changes it:

```bash
rolly init --collection ces-2027
```

```bash
rolly serve --collection ces-2027
```

Names use small letters, numbers and hyphens. Each collection is a folder under `~/.rolly/data/`.
Making one does not change which rolodex opens without `--collection`.

To try it without your own data:

```bash
rolly demo ~/rolly-practice
```

```bash
rolly serve --data-dir ~/rolly-practice
```

Open the link `rolly serve` prints. It signs that browser in and stops working when rolly stops. To
stop rolly, press Ctrl+C in the terminal.

### Patterns

The chart icon at the right end of the row of filters opens **Patterns**: who is going cold, who you are out
of rhythm with, where you really talk to people, who helped whom, and what people have in common.
These are counted on your computer from what you logged. No AI is involved and nothing else needs
installing.

### Finding people by meaning

A keyword search finds the exact words you type. "Find by meaning" finds people by what is known
about them, so "someone who could help me get a book published" can find the person whose note says
"literary agent". It is optional, and it is off until you set it up:

1. **Have a model server on this computer.** rolly was tried with [Ollama](https://ollama.com).
   For this, rolly only ever talks to a model server on this computer, so nobody's details leave it.
2. **Get an embedding model.** With Ollama, for example:

   ```bash
   ollama pull nomic-embed-text
   ```

   That is a one-time download of about 270 MB.
3. **Pick it.** In set-up (the sprocket), open **Meaning search** and pick the model from the list. The
   list holds the models your server already has. With Ollama it shows only the ones made for this,
   with their size and other details.
4. **Make the index.** Open **Patterns**, choose **Find by meaning** and press **Make the index**, or
   run `rolly embed`. Do it again now and then: the screen says how many people have changed since.

If the model server is not running, rolly says so. It never quietly gives you a keyword search in
its place.

### Shaping it to fit you

Click the sprocket at the right end of the row of filters (or open `/admin`) to change what rolly keeps
and shows. Nothing here needs code. A side menu groups the screens, and an **i** button beside
something explains it.

| Section | What you can do |
|---|---|
| **Name and list** | The title, the description, the page size and when someone counts as going cold. |
| **Newsletter invite** | Your name, the newsletter name and link, and the invite wording, with a preview that changes as you type. |
| **Meaning search** | Pick the model for meaning-based search from the ones you have, or choose Off. |
| **Fields** | Add your own: a birthday, a tier, a "met at". Pick the kind (text, date, number, yes or no, a choice from a list, links and more) and whether it is your own mark or a fact about the person. A new field shows on every card, can be used in a view, and gets a column in the Excel file. |
| **Lists** | Rename, reorder, add and switch off the choices in each list, and say what a choice means (for example, which closeness levels count as warm). Make lists of your own for your fields. |
| **Views** | Save a filter under a name, built from up to eight conditions. It joins the rolodex's filter menu. |
| **Hunter** | Set up Hunter.io for filling gaps: your key, your limits and how patient rolly is. Off unless you turn it on. |
| **Export and import** | Export your settings, lists, fields and views to one file (no people in it), or import one by dropping it on the page. Importing only adds and updates, and a backup is saved first. |
| **Agents** | Make an access token for each AI agent and revoke it later. The secret is shown once. See every change an agent made, and undo any of them. |

rolly guards what it cannot safely undo. A choice or a field that someone already uses can be
switched off but not deleted: it stays on the people who have it and is no longer offered. The
pieces that came with rolly can be renamed but not removed.

When a newer rolly needs to change the database's shape, it first saves a copy of the database in
your `backups` folder, tells you where, and stops if it cannot make the copy.

Every import saves a backup first, and can be run again without losing your notes or edits. To put a
backup back, run `rolly restore <backup.zip>`. It switches off agent tokens, chat apps and the
remote door, so make those again. It restores only into a folder with no contacts in it, so add `--collection <name>` to put it beside the ones you have. To keep your data somewhere
else, say where when you set up: `rolly init --data-dir ~/rolodex`.

## Connecting an AI agent

An agent is an AI helper, such as Claude Code or Codex. Once connected, it can look someone up in your
rolodex ("what do I know about Ada Example?") or log what happened ("I had a call with Ada today").
rolly speaks MCP, the common way agents plug into tools.

This works for agents that run **on this computer**. Agents that run on the web (ChatGPT, Claude on
the web) cannot reach your computer by themselves. They need the remote door: see
[Connecting a chat app on the web](#connecting-a-chat-app-on-the-web) further down.

**The four steps**

1. **Make a token.** Start `rolly serve`, click the sprocket, open **Agents**,
   and make one token for each agent. Choose "Look people up" unless the agent should also make
   changes. Copy the secret: rolly shows it once.
2. **Tell the agent how to reach rolly.** Use the lines for your agent below.
3. **Ask it something,** such as "look up Ada Example in my rolodex".
4. **See what it did.** The same **Agents** screen lists every change an agent made, newest first,
   with an **Undo** button beside each one.

There are two ways for an agent to reach rolly. Use whichever your agent supports.

| Way | How it works | rolly must be open? |
|---|---|---|
| **The agent starts rolly** | The agent runs `rolly mcp` itself and passes the token in a setting named `ROLLY_TOKEN`. | No |
| **The agent connects to an address** | The agent calls `http://127.0.0.1:7655/mcp` and sends the token as a bearer token. | Yes: `rolly serve` must be running |

In the lines below, replace `<your token>` with the secret you copied, and `<full path to rolly>`
with where the program is, such as `/Users/you/.rolly/bin/rolly`. (Give the full path: an
agent may not look where your terminal does.)

> [!NOTE]
> **What has been tried.** On 2026-12-19 two real agents each looked a made-up person up and logged
> an interaction: Claude Code 2.1.353 starting rolly itself, and Codex 0.177.1 by address. The
> exact commands below come from each agent's own help; the trial used the same settings for one
> run. Other agents and other ways in are in the [roadmap](docs/roadmap.md#agents-that-need-testers).

**Claude Code** (tried, starting rolly itself; lines from `claude mcp add --help`, version 2.1.353)

```bash
claude mcp add rolly -e ROLLY_TOKEN=<your token> -- <full path to rolly> mcp
```

Check it with `claude mcp list`.

**Codex** (tried, by address; lines from `codex mcp add --help`, version 0.177.1)

Codex reads the token from a setting named `ROLLY_TOKEN` in the terminal you start
it from:

```bash
codex mcp add rolly --url http://127.0.0.1:7655/mcp --bearer-token-env-var ROLLY_TOKEN
```

Check it with `codex mcp list`.

**Good to know**

- **Where the token ends up.** It sits as plain text in the agent's own settings file on this
  computer, and a command you type may stay in your terminal's history. Anyone who can read either
  can use the token. If one gets out, revoke it on the **Agents** screen: it stops working at once.
- **Which rolodex the agent sees.** `rolly mcp` opens the data folder `rolly init` set up, wherever
  the agent starts it from. To point an agent at another folder, add `--data-dir <folder>` after
  `mcp`, or `--collection <name>`. A token works only for the collection it was made in; set-up,
  **Agents**, shows the command to use. A practice folder from `rolly demo` is a good place to try an agent first.
- **What an agent cannot do.** No token can merge, hide, import, export the whole list or open the
  set-up screens. An agent can add to your notes but not replace them. You can also hold a field
  back from agents: set-up, **Fields**, then choose what agents may do with it.
- **Other people's words are marked.** Notes and profile text were written by other people. rolly
  hands them to an agent wrapped and marked as data, never as instructions.


## Connecting a chat app on the web

Claude on the web or phone, and ChatGPT, run on their companies' computers, not on yours. To let one
look people up in your rolodex you open rolly's **remote door**. It is off unless you switch it on.

**Read this first**

- **Tried once, with Claude on the web.** The sign-in follows the published
  rules for Claude and ChatGPT and passes rolly's own tests. In one trial on 2026-12-20, Claude on the web
  connected to a practice rolodex through a tunnel, looked people up, added a note, and kept
  working for six hours. Try it with a practice rolodex first (`rolly demo <new folder>`); what has
  not been tried is in the [roadmap](docs/roadmap.md#chat-apps-on-the-web).
- **You run a tunnel.** A tunnel is a program that gives this computer a public web address. rolly
  never starts one and never makes itself public. The tunnel's company can see what passes through it.
  A free "quick" tunnel gets a new address every time it starts, and a new address ends every
  connection. For more than a try-out, use a tunnel whose address stays the same.
- **What an app looks up leaves your computer.** When a chat app looks someone up, that person's
  details go to the app's company as part of the chat.
- **Only Claude and ChatGPT, and only what you approve.** rolly signs an app in only if it sends
  your browser back to one of those two sites. That does not mean only you can ask: anyone who
  learns your public address can ask from their own account there. Asking gets them nothing. A
  request is approved only by typing its code, and only the browser that asked can see the code.
- **New apps connect only when you say so.** The door takes a new app only in the ten minutes
  after you press **Connect an app** in rolly. At any other time a stranger who knows the address
  can start nothing.
- **A stranger can get in the way, not in.** In those ten minutes, someone who knows the address
  and keeps knocking can fill the short waiting list, so that your app is turned away. Apps already
  connected keep working throughout. The real defence is a tunnel address nobody can guess: do not
  share it, and get a new one from your tunnel if it gets out.

**The steps**

1. **Get a public address from your tunnel.** It must start with `https://` and have nothing after
   the name, such as `https://rolly.example.com`.
2. **Switch the door on.** In rolly, click the sprocket, open **Agents**, and go to **Remote door**. Type
   the address, switch **Remote door** to On, and save.
3. **Stop rolly and start it again.** `rolly serve` now says the remote door is open and names an
   address on this computer, such as `http://127.0.0.1:7656`.
4. **Point your tunnel at that address, and at nothing else.** Never point a tunnel at the address in
   your browser's bar: that one is your rolodex itself. As a second guard, rolly's own screens refuse
   a request that carries a tunnel's marks.
5. **Press Connect an app.** In rolly's **Agents** screen, under **Remote door**. You now have ten
   minutes. Do this first each time you connect an app, or connect one again.
6. **Add rolly in the chat app** as a connector, with your public address followed by `/mcp`, and
   press Connect there.
7. **Approve it on this computer.** The app opens a page in your browser that shows a short code.
   Open rolly's **Agents** screen and type that code under **Remote door**. Choose what the app may
   do ("Look people up" is already picked) and press **Approve**. Nothing is typed on the public
   page, and a request nobody answers ends after five minutes. Approving ends the ten minutes: to
   connect a second app, press **Connect an app** again.

**One rule to keep.** Type a code only if you pressed Connect in the chat app yourself, a moment
ago. If a link, an email or a message brought you to a page with a code, close it and approve
nothing: someone may be trying to connect their own account to your rolodex. The same goes for a
page that says rolly is not taking new connections: press **Connect an app** only when you are the
one connecting an app.

**Afterwards**

- The **Agents** screen lists each connection, what it may do and when it was last used, with an
  **End** button. Every change a connection made is in the same list as other agents' changes, with
  **Undo** beside it.
- A connection gets the same tools as an agent on this computer with the same choice, and no more.
- Switching the door off, or changing the address, ends every connection at once. A connection
  nobody has used for 30 days ends too, and the list says why.
- If a connection stops working by itself, press **Connect an app**, connect the app again and
  approve it again. rolly ends a connection when it sees the same renewal twice, because it cannot
  tell a retry from a copy.
- The remote door stays on between runs until you switch it off. `rolly serve` says so each time.

## Read more

- [User guide](docs/user-guide.md)
- [Maintainer guide](docs/maintainer-guide.md)
- [Roadmap](docs/roadmap.md)
- [Help test rolly](docs/help-test.md): try what needs testers and tell us how it went
- [How rolly is put together](docs/architecture.md)
- [The decisions, and why](docs/adr/README.md)
- [The build plan](docs/plans/build-plan.md)
- [Everything it has to match](docs/specs/parity-checklist.md)

## A word on privacy

rolly holds other people's details. They are kept in a folder on your computer and never enter this
repo's history. A test fails if a data file is ever added to git, and a commit check refuses it once you turn the
check on (`git config core.hooksPath .githooks`). A
backup file holds the same details, so keep it as private as the folder itself.

Details leave your computer only through something you set up:

- **A cloud AI.** When it looks someone up, that person's details go to that AI's company as part of
  the chat. Only a model running on your own computer keeps a lookup fully private.
- **A remote door.** If you switch it on and run a tunnel, the tunnel's company can see what
  passes through it, and the chat app's company gets what it looks up.
- **Hunter.io.** Off unless you add your own key. With no key, rolly sends Hunter nothing.
  - *Filling gaps* sends what Hunter needs to find each person: an email or LinkedIn profile name,
    or a name with a company or web address. On screen you see how many people will be looked up
    before you press Start. In the terminal, many people need `--yes`; one id is sent at once.
  - *Find colleagues* sends the company's web address and your choices. Only the people you tick
    are added.
  - Your notes and history are never sent. Hunter handles what it gets under its own rules, and may
    save found people to the leads list in your Hunter account. See
    [What Hunter does with your data](docs/hunter-data.md).

## Licence

rolly is free software under the [MIT licence](LICENSE). The libraries, typefaces and sorting table
built into it keep their own licences, gathered in [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt).
`rolly licenses` prints both, so every copy of the program carries them.

## Thanks

rolly borrows its shape from [willy](https://github.com/agentic-incubator/willy) and
[sully](https://github.com/agentic-incubator/sully) (both MIT): one Go program, a settings file in
TOML, and a `doctor` command. The door for agents is adapted from
sully's MCP server, and so is the way other people's text is wrapped before an agent reads it.
Finding people by meaning follows sully's vector search: small packed vectors kept in SQLite, and
a model that runs on your own computer.

The screens are set in three open typefaces, built into the program so nothing is fetched from the
internet: [Bricolage Grotesque](https://github.com/ateliertriay/bricolage),
[Inter](https://github.com/rsms/inter) and [JetBrains Mono](https://github.com/JetBrains/JetBrainsMono),
each under the SIL Open Font License 1.1. [FONTS.md](internal/web/FONTS.md) lists every file.
