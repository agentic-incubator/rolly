# rolly

**Your rolodex, on your own computer, with a door for your AI agents.**

rolly keeps the people you know in one place: who they are, how you know them, where you have talked,
and what happened last. It runs on your computer, stores everything in a folder you choose, and lets
agents such as Claude or Codex look someone up or log a call for you.

It is the third of a family: [willy](https://github.com/agentic-incubator/willy) reads WhatsApp,
[sully](https://github.com/agentic-incubator/sully) sorts mail, and rolly remembers people.

> [!NOTE]
> **Design stage.** Nothing runs yet. This repo holds the decisions, the design and the build plan.
> The plan says what comes next.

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

## Read more

- [How rolly is put together](docs/architecture.md)
- [The decisions, and why](docs/adr/README.md)
- [The build plan](docs/plans/build-plan.md)
- [Everything it has to match](docs/specs/parity-checklist.md)

## A word on privacy

rolly holds other people's details. They stay in a folder on your computer and never enter this
repo's history. One limit is worth knowing: when a cloud AI looks someone up, that person's details go
to that AI's company as part of the chat. Only a model running on your own computer keeps a lookup
fully private.
