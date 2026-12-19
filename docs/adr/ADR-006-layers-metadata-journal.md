# ADR-006: Layers of facts, managed metadata, and one change journal

**Status:** Accepted (2026-12-18)

## Context

rolly must do everything the rolodex page does, and then be more flexible. Reading the page's code
showed three things the design has to respect.

**1. The page never overwrites.** It keeps what each source said, lays the owner's edits on top, and
folds merged records together when it draws the list. That is why "Restore original", "Unmerge" and
"Unhide" all work. A simple "one row per person, update in place" table would lose all three.

**2. The choices are typed into the code.** Channels, outreach statuses, interaction types, closeness
levels and programs are fixed lists. Worse, some logic depends on a label's spelling or its position
in a list: "warm or closer" means "position 3 or higher", and the newsletter rules match status names
letter for letter. Rename one and a filter breaks.

**3. Personal details are typed in too:** the page title, the owner's name in the invite text, the
newsletter's name.

## Decision

### Layers of facts

A person is stored as a stack of layers, never one flat row.

| Layer | What it holds | Who writes it |
|---|---|---|
| **Source** | What one source said: a member directory, a chat workspace, a LinkedIn export. One record per source. | Importers |
| **Edit** | The owner's corrections to those facts. | The owner, or an agent with write scope |
| **Mine** | The owner's own relationship data: closeness, outreach status, channels, notes, hidden. | The owner, or an agent with write scope |

- What the screens show is **worked out** from the layers: edits win over sources. The worked-out
  result is cached in its own table so lists and searches stay fast, and it can always be rebuilt.
- **Restore original** removes the edit layer.
- **Merge** links one contact into another and stores a receipt of what moved. **Unmerge** plays the
  receipt backwards. Nothing is deleted.
- **Re-importing** a source replaces only that source's layer. Edits and notes are untouched.
- Contact IDs from the page are kept, so existing notes and logs still line up. Interaction IDs are
  kept too, because merge receipts point at them. An interaction is identified by the person and its
  ID together, since a merge copies an entry onto the main record under the same ID.

### Sources and memberships

A **membership** says a person belongs to a source: which source, which cohort or detail, where they
were seen, how many posts, and when they were last seen. Memberships drive the source chips, the
"in 2+ core sources" filter, the source sort, the Sources sheet of the export and the "shared ground"
report.

- Memberships are part of the layered record, so an edit can add or remove one and "restore
  original" brings the old set back.
- They are also worked out into their own table, beside the cached contact, so filters and reports
  can use them quickly. Like the cache, that table can always be rebuilt.
- **The page's own data is already blended.** It was built from several communities before it reached
  the page, and it does not say which fact came from which. It is imported as **one** source record
  that carries several memberships. The importer must not try to split it per community. A LinkedIn
  import is a second, separate source record.

### Managed metadata

The shape of the data is itself data, kept in the database and edited in an admin screen.

- **Fields.** Name, type (text, long text, number, date, yes/no, link, email, single choice, multiple
  choice), which layer it belongs to, whether it shows on the card, whether search looks in it,
  whether it is exported, and whether agents may see or change it. Built-in fields can be relabelled
  but not moved, switched off or deleted.
- **Lists.** Each choice has a stable key, a label, an order and an on/off switch, plus *what it
  means*: a closeness level has a rank and a "counts as warm" flag; a status can "block newsletter
  invites"; an interaction type can name the channel it implies; a source can be "core" (shown as a
  filter chip and counted for "in 2+ programs").
- **Views.** Saved filters and sorts. The page's built-in filters arrive as starter views.
- **Settings.** Owner name, page title, newsletter name and link, invite wording.

Logic reads the meaning, never the label. Screens, filters, sort options, export columns and the MCP
tools are all generated from the same definitions, so a new field shows up everywhere at once.

**As built in step 5 (2026-12-18).** Four things were settled while building the set-up screens,
and they narrow the text above:

- *Every field can be used in a view.* There is no separate "can be filtered" switch. One fewer
  switch to explain, and no field is ever stuck outside a view.
- *Built-in fields are rename-only* (plus what agents may do with them). The card places them by
  hand to match the page, and the rest of rolly counts on them, so moving or hiding them would break
  the match. The owner's own fields can be moved, hidden, switched off and, while empty, deleted.
- *A field's kind, layer and list are fixed once it is made,* because what people already hold
  depends on them. To change one, make a new field.
- *Keys of things the owner makes start with `x_`,* so a later rolly can add built-in pieces without
  ever colliding with the owner's.

A choice or a field in use is switched off, never deleted. A person keeps a switched-off choice they
already hold. A job only one choice can hold (the default, "invited") is moved to another choice,
never dropped. Every change to the set-up is journalled; unlike changes to people, it is not undone
from the journal, so reading a set-up file saves a backup first.

rolly ships a starter set that matches the page's lists. The owner's real program names are data they
import, not part of the code.

### One change journal

Every change, by the owner in the app or by an agent, writes one journal entry: who, when, what, and
the before and after. One mechanism then serves four needs: the agent audit trail, undo of any change,
undo of a removed interaction, and the merge receipt.

## Consequences

**Good**

- Nothing is lost, and nearly everything can be undone.
- The owner can add a field or a choice without a code change.
- You can always see where a fact came from.

**Costs**

- More moving parts than a flat table: a resolver that works out the visible record, and a cache to
  rebuild when a layer changes.
- Filters on custom fields are a little slower than on fixed columns. At a few thousand contacts this
  does not matter.
- The metadata needs its own guard rails: a choice in use cannot simply be deleted, only switched off.

## Alternatives considered

- **Flat table, updated in place.** Simplest. Rejected: loses restore, unmerge and "where did this
  come from".
- **One row per value (a full "entity, attribute, value" table).** Very flexible, but every list and
  sort becomes a pile of joins. Rejected in favour of layered JSON records plus a rebuilt cache.
- **Metadata in a settings file only.** Easy to version. Rejected as the main home because the owner
  wants an admin screen; rolly can still export and import the definitions as a file.
