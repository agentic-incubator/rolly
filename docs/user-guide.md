# rolly user guide

rolly is a **rolodex**: a place to keep the people you know. It runs on your own computer.

![Your browser talks to rolly, which keeps everything in a folder on your computer](images/big-picture.svg)

## Contents

1. [Getting started](#1-getting-started)
2. [The main screen](#2-the-main-screen)
3. [Finding people](#3-finding-people)
4. [One person's card](#4-one-persons-card)
5. [Adding people](#5-adding-people)
6. [Merging cards](#6-merging-cards)
7. [Filling gaps with Hunter](#7-filling-gaps-with-hunter)
8. [Finding colleagues](#8-finding-colleagues)
9. [Patterns and finding by meaning](#9-patterns-and-finding-by-meaning)
10. [AI agents](#10-ai-agents)
11. [Set-up](#11-set-up)
12. [Privacy](#12-privacy)
13. [Backups](#13-backups)
14. [When something goes wrong](#14-when-something-goes-wrong)
15. [Words used here](#15-words-used-here)

---

## 1. Getting started

You need a **terminal**, the window where you type commands. On a Mac it is the **Terminal** app.
On Windows it is **PowerShell**.

- [Install rolly](#install-rolly)
- [If your computer warns you](#if-your-computer-warns-you)
- [Check a download yourself](#check-a-download-yourself)
- [Build it yourself, until the first release](#build-it-yourself-until-the-first-release)
- [Set up and open](#set-up-and-open)
- [Keeping separate lists](#keeping-separate-lists)
- [Uninstall](#uninstall)

### Install rolly

> **There is no release yet.** These lines will stop with a message until the first one is made.
> Nobody has tried them with a real release. For now,
> [build it yourself](#build-it-yourself-until-the-first-release).

**Mac or Linux:**

```bash
curl -fsSL https://raw.githubusercontent.com/agentic-incubator/rolly/main/install.sh | sh
```

**Windows:**

```powershell
irm https://raw.githubusercontent.com/agentic-incubator/rolly/main/install.ps1 | iex
```

The line downloads rolly, checks that the file arrived in one piece and puts the program in
`.rolly/bin` in your home folder. It does not change your computer's settings. At the end it tells
you how to run `rolly` from any folder.

This guide writes `./rolly`. If you installed it this way, type `rolly` instead. If your terminal
says it cannot find it, use the full name the installer printed.

### If your computer warns you

rolly is **not code signed**. Signing is a paid check of who made a program, and rolly does not have
it yet. So your computer may warn you, mostly if you downloaded the file with a web browser.

Only go on if the file came from
[rolly's releases page](https://github.com/agentic-incubator/rolly/releases). If you are not sure,
stop.

**On a Mac** ([Apple's instructions](https://support.apple.com/en-us/102445)):

1. Try to run rolly once, so that the Mac shows its warning.
2. Open **System Settings**, then **Privacy & Security**.
3. Scroll down and press **Open Anyway**. Then press **Open**.

**On Windows**, a box may say **Windows protected your PC**. Choose **Run anyway**. If you do not
see that button, look for a **More info** link first. Some computers, at work or with **Smart App
Control** on, do not let you continue
([Microsoft's description](https://learn.microsoft.com/en-us/windows/apps/package-and-deploy/smartscreen-reputation)).
Do not turn that protection off for rolly.

### Check a download yourself

The install line already checks the file. Do this only if you downloaded it by hand.

1. Download your file and `checksums.txt` from the releases page.
2. Work out your file's **checksum**, a fingerprint made from its contents:

```bash
shasum -a 256 <the file>
```

On Linux use `sha256sum <the file>`. On Windows:

```powershell
Get-FileHash <the file>
```

3. It must match the line for your file in `checksums.txt`. Capital letters do not matter.

A match means the file arrived in one piece. It does **not** prove who made it, because both files
come from the same place. If you have [GitHub's `gh` tool](https://cli.github.com), this asks
GitHub whether rolly's own build made the file. It has not been tried yet:

```bash
gh attestation verify <the file> --repo agentic-incubator/rolly
```

### Build it yourself, until the first release

You need [Git](https://git-scm.com) and [Go](https://go.dev) 1.26 or newer.

![Four steps: build, set up, open, add people](images/first-run.svg)

Type these one at a time.

```bash
git clone https://github.com/agentic-incubator/rolly
```

```bash
cd rolly
```

```bash
go build -o rolly ./cmd/rolly
```

### Set up and open

**Want to practise first?** This makes a folder of made-up people:

```bash
./rolly demo ~/rolly-practice
```

```bash
./rolly serve --data-dir ~/rolly-practice
```

**Ready for your own people?**

```bash
./rolly init
```

This keeps your people in a folder named `.rolly` in your home folder, under `data/contacts`.
Folders that start with a dot are hidden. On a Mac, press **Cmd+Shift+.** in Finder to see it.

```bash
./rolly serve
```

`rolly serve` prints a link. Click it. That signs your browser in.

- To **stop** rolly, press **Ctrl+C** in the terminal.
- The link stops working when rolly stops. Next time, use the new link.

### Keeping separate lists

A **collection** is a rolodex of its own. You might keep one for a single event. Each has its own
people, photos, backups, settings, agent tokens and Hunter key.

Make one. The name may use small letters, numbers and hyphens:

```bash
./rolly init --collection ces-2027
```

Open it:

```bash
./rolly serve --collection ces-2027
```

See the collections you have:

```bash
./rolly collections
```

- Without `--collection`, rolly opens the same rolodex as before.
- Add `--collection ces-2027` to `import`, `backup`, `doctor` and the rest, to work on that one.
- Nothing moves between collections by itself.
- To have two open at once, give the second one another port: add `--port 7700`.

### Uninstall

This removes the program and **keeps your contacts, backups and settings**.

**Mac or Linux:**

```bash
curl -fsSL https://raw.githubusercontent.com/agentic-incubator/rolly/main/uninstall.sh | sh
```

**Windows:**

```powershell
irm https://raw.githubusercontent.com/agentic-incubator/rolly/main/uninstall.ps1 | iex
```

Then remove, if you added them: the `.rolly/bin` line in your shell's settings or `PATH`, and rolly
in any AI agent's settings.

If you built rolly yourself, just delete the `rolly` program file you made.

Your contacts stay in the `.rolly` folder. Delete it only if you want them gone **for good**. Its
backups go with it, so copy any you want to keep somewhere else first.


## 2. The main screen

![The filter bar at the top, the list on the left and one card on the right](images/screen.svg)

| Part | What it is for |
|---|---|
| Filter bar | Searching, filtering and the main buttons |
| List | The people who match. Click one |
| Card | Everything about that person |

The button at the top right switches between light and dark. The one at the bottom right signs you
out.

## 3. Finding people

- **Search** by name, email, company, role or place.
- **Source buttons** show people you know from that place.
- **Views** are saved filters, such as "Known to me", "Possible duplicates" or "Enriched by Hunter".
- **Any details** shows who has an email, and who does not.
- **Sort** changes the order. The **A→Z** button flips it.

## 4. One person's card

A card has four **tabs**.

| Tab | What is there |
|---|---|
| **Contact** | Emails, phone numbers and links, how you know them, and anything Hunter found |
| **History** | Calls, messages and meetings you wrote down, and other notes |
| **Outreach** | Where you have talked, and a newsletter invite when one is ready |
| **Details** | Extra background and fields, and cards merged into this one |

Above the tabs you can mark how close you are and where things stand.

**Buttons:** *Edit details* changes the card. *Fill gaps* and *Find colleagues* use Hunter.
*Hide from list* tucks someone away without deleting them.

**Changing your mind:** on an edited card, *Edit details* offers *Restore original*.

**Newsletter:** rolly writes a draft. You copy it and send it yourself. **rolly never sends
anything to anyone.**

## 5. Adding people

| Way | How |
|---|---|
| One person | Press **Add contact**, type, then **Save details** |
| From LinkedIn | Press **Import LinkedIn connections** and pick your `Connections.csv` file |
| Photos | Press **Import photos** and pick a photos file (`photos-thumbs.json`) |

Every import saves a backup first. You can run it again without losing your notes.

**Taking data out:** **Export to Excel (.xlsx)** makes a spreadsheet with everyone's details,
phone numbers included. Keep the file private.

## 6. Merging cards

Sometimes one person has two or more cards. **Merge** makes them one.

![Tick, choose, merge, and unmerge if you need to](images/merge.svg)

1. Press **Merge…**.
2. Tick 2 to 20 cards.
3. Press **Compare and merge…**.
4. Choose the card to **keep**. Press **Merge**.

Nothing is deleted. On the kept card, open **Details** and press **Unmerge** to bring one back.

## 7. Filling gaps with Hunter

**Hunter.io** is a paid service with a free allowance. It can look up a missing role, email,
company, location or phone number. It is **off** until you add your own **key** (a long password
from your Hunter account). Each lookup can use **credits**, Hunter's points.

**Set it up once:** click the **sprocket**, then **Hunter**. Follow *What happens*, *Your key*,
*Your limits*, then **Turn on**.

![Pick, what, check, start, results](images/fill-gaps.svg)

- **One person:** press **Fill gaps** on their card.
- **Several:** press **Fill gaps…** in the filter bar, tick people, then **Fill gaps for them…**.
- **Everyone showing:** press **Fill gaps…**, then **Use the whole list**.

Rules that protect you:

- It only fills **empty** boxes. It never replaces what you have.
- You see the most it could cost **before** you press Start.
- If Hunter's name for a person looks different, or it gives no name, it waits for you to press
  **Use this**.
- If there is nothing to search with, type the company or its web address, then press
  **Check again**.
- "Nothing found" is normal. Hunter does not know everyone.
- **Undo this run** takes it all back.

## 8. Finding colleagues

Find other people who work where someone you know works.

![Card, who, check, search, tick](images/colleagues.svg)

1. Open a card and press **Find colleagues**.
2. Check the company's web address. Choose departments, seniority or job titles.
   *See how many there are* is free.
3. Choose how many (up to 10) and check the most it could cost.
4. Press **Search**.
5. Tick who to keep and press **Add ticked people**. **Only ticked people are added.**

These people never gave you their details. Keep only those you have a good reason to keep.

## 9. Patterns and finding by meaning

The **chart** button opens **Patterns**: who you are losing touch with, where you talk to people,
and who helped whom. It counts what you wrote down. No AI is used.

**Find by meaning** finds people by what is known about them, not only by exact words.

![You ask in your own words, a model on your computer finds the note](images/meaning.svg)

It is optional. You need a **model server** (a program that runs AI on your computer), such as
[Ollama](https://ollama.com):

1. Get a model: `ollama pull nomic-embed-text` (about 270 MB).
2. In set-up, open **Meaning search** and pick it.
3. On Patterns, choose **Find by meaning**, then **Make the index**. Later the button reads
   **Update the index**.
4. Describe who you want and press **Find**.

## 10. AI agents

An **agent** is an AI helper. You can let one look people up or note that you had a call.

![The agent asks rolly, rolly checks the token and writes every change down](images/agents.svg)

1. In set-up, open **Agents** and make a **token** (a secret pass). Copy it. It is shown once.
2. Add rolly to your agent. The exact lines are in the
   [README](../README.md#connecting-an-ai-agent). Claude Code and Codex have been tried. For a
   collection, the **Agents** screen shows the command with `--collection` in it.
3. Ask: "look up Ada Example in my rolodex".
4. See what it changed on the **Agents** screen. Each change has **Undo**.

**Careful:** what a cloud AI looks up is sent to that AI's company.

Chat apps on the web need the **remote door**, which is more work and has been tried only once.
Read [the README](../README.md#connecting-a-chat-app-on-the-web) first.

## 11. Set-up

Click the **sprocket**.

| Section | What you do there |
|---|---|
| Name and list | Title, page size, when someone is "going cold" |
| Newsletter invite | Your name, the newsletter and the wording |
| Meaning search | Pick a model, or Off |
| Hunter | Key and limits |
| Fields | Add your own, such as a birthday |
| Lists | Rename or add choices |
| Views | Save your own filters |
| Agents | Tokens, the remote door, and what changed |
| Export and import | Move your set-up (not your people) |

## 12. Privacy

Your rolodex stays on your computer. Details leave it only in these ways, and only if you set them
up.

![A cloud AI, Hunter or a tunnel](images/privacy.svg)

- rolly **never** emails or messages anyone.
- Hunter is sent an email or LinkedIn profile name, or a name with a company or web address.
  A colleague search sends the company's web address and your choices.
  **Never your notes or history.**
- Read [what Hunter does with data](hunter-data.md) before you turn it on.
- Your Hunter key is saved as plain text in your data folder. Keep that folder private.

## 13. Backups

```bash
./rolly backup
```

This saves your people and photos into one file in the `backups` folder. Keep it as private as the
rolodex. Your Hunter key is not in it.

The `backups` folder sits inside your data folder, so deleting `~/.rolly` deletes both. Keep a copy
somewhere else too:

```bash
./rolly backup --to <a folder somewhere else>
```

A backup covers one collection. Back up each one, such as with
`./rolly backup --collection ces-2027`.

**To get a backup back**, give the file to `restore`:

```bash
./rolly restore <the backup file>
```

- It restores only into a folder with no contacts in it. It never writes over your people.
- To look at a backup beside what you have, add `--collection old-copy`.
- For safety, a restore switches off every agent token, disconnects chat apps and switches the
  remote door off. Otherwise an old backup could bring back access you had removed. Make new tokens
  in set-up, under **Agents**.
- Your Hunter key is not in a backup. Add it again.

## 14. When something goes wrong

| You see | Try this |
|---|---|
| "there are contacts in ... already" | Restore beside them: add `--collection <new name>` |
| "there is no collection called ..." | Check the spelling with `./rolly collections` |
| "This browser is not signed in", or the link fails | Run `./rolly serve` again and use the new link |
| rolly will not start because another one is running | Stop the other one, or add `--port 7700` |
| rolly cannot find your folder | Run `./rolly doctor` |
| Hunter finds nothing | That person may not be known to Hunter |
| "Nothing you ticked is missing" | The card already has those details |
| "No email, LinkedIn link or company to match on" | Add a company or web address, then **Check again** |
| Meaning search says the server is not running | Start Ollama |

## 15. Words used here

| Word | Meaning |
|---|---|
| Card | One person's page |
| Source | How you know someone |
| View | A saved filter |
| Merge | Make several cards into one |
| Key | A password for a service |
| Credit | A point Hunter charges |
| Token | A secret pass for an agent |
| Terminal | The window where you type commands |

Some things are not built or not tried yet. See the [roadmap](roadmap.md), or
[help test them](help-test.md).
