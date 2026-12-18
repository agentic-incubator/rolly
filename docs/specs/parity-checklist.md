# Parity checklist: everything the rolodex page does

rolly must do all of this before it counts as a replacement. The list was written by reading the
page's own code on 2026-12-18. Build step 4 ticks each line off in a real browser, first with made-up
people and then against the owner's own data.

Where the page uses a fixed list, rolly reads the list from metadata instead. The behaviour must stay
the same with the starter set.

## Header

- [ ] Page title and one-line description, both from settings
- [ ] Five counters: selected, people, with email, in 2+ core sources, known to you
- [ ] Staff and merged-away records are left out of the counters

## Filter bar

- [ ] Search box: matches name, emails, company, role, location and chat handle; every word must match
- [ ] Search also finds a person by the names of records merged into them
- [ ] One chip per core source; picking several means "in any of these"
- [ ] Relationship menu:
  - [ ] Everyone
  - [ ] Known to me (marked by me, or an interaction was found)
  - [ ] Interaction found
  - [ ] Active in community
  - [ ] Roster only
  - [ ] Has interaction notes
  - [ ] Newsletter: ready to invite
  - [ ] Newsletter: invited
  - [ ] Newsletter: opted in
  - [ ] Warm or closer (my rating)
  - [ ] Marked by me
  - [ ] Edited by me (edited or added)
  - [ ] Possible duplicates
  - [ ] Hidden by me
- [ ] Details menu: any, has email, no email yet, in 2+ core sources
- [ ] "Hide community staff" switch, on by default
- [ ] Sort menu: last name, first name, role, company, source, last interaction, closeness, LinkedIn
      connected date
- [ ] Sort direction switch; blanks always sort last; ties break on last name, then first name
- [ ] "Last interaction" sorts newest first and "closeness" sorts closest first by default
- [ ] Sorting by name ignores titles (Dr, Mr, Mrs, Ms), bracketed text and trailing letters such as
      PhD or MBA

## The list

- [ ] Each row: coloured dot, photo or initials, name, one line of detail, tags
- [ ] Dot colour: marked by you; interaction found; posted in a community; on a roster only
- [ ] Legend that explains the four dot colours
- [ ] Detail line: the latest interaction if there is one; otherwise first email and company or role;
      otherwise the chat handle; otherwise "No contact details yet"
- [ ] Tags: core sources (short labels), closeness if rated, channels used
- [ ] Initials badge with a steady colour per person when there is no photo
- [ ] Shows 200 rows, loads 200 more on scroll or on "Show 200 more"
- [ ] Keeps the scroll position when data changes, and returns to the top when a filter changes
- [ ] Opens a person on click or on Enter; the open row is highlighted
- [ ] Count of matches, and a count of people with marks or notes

## The contact card

- [ ] Name, then role, company and location on one line
- [ ] "Details edited by you" when there are edits
- [ ] A warning on staff records: not an outreach target
- [ ] LinkedIn headline and LinkedIn "about" text, when imported
- [ ] **How you know them:** each source with its cohort, where they were seen, post count and last
      seen date; then the evidence lines
- [ ] **Contact:** each email with a Copy button; other emails seen in their posts; chat handle with
      Copy; links that open in a new tab
- [ ] **How close you are:** one chip per closeness level, saved on click
- [ ] **Where you've talked:** one chip per channel, each a toggle
- [ ] **Outreach:** a status menu
- [ ] **Other notes:** a text box that saves itself shortly after you stop typing
- [ ] A "Merged from" note listing tidy-ups made before import (a name that was tidied, two source
      rows that were joined)
- [ ] A line that says when the record was last saved

### Editing

- [ ] "Edit details" opens a form: name, emails (one per line), role, company, location, chat handle,
      links (one per line), sources (one per line as `Source | cohort`)
- [ ] Save, Cancel, and "Restore original" (shown only when an imported record has edits)
- [ ] Editing sources keeps the "seen in", post count and last-seen of sources that were already there
- [ ] Emails are saved in lower case
- [ ] "+ Add contact" makes a new record, marks it "Added by you", and opens it in edit mode
- [ ] "Hide from list" and "Unhide"; hidden people appear only in the "Hidden by me" view

### Photos

- [ ] Add, change or remove your own photo on a card; it is cropped square and shrunk
- [ ] Your own photo wins over an imported one
- [ ] An imported photo is found by contact ID or by LinkedIn profile name

### Relationship history

- [ ] A summary line: how many interactions, the latest date, the kinds used
- [ ] Entries newest first, each with date, kind and text
- [ ] Add form: date (today by default), kind, text; Enter saves, Shift+Enter makes a new line
- [ ] Edit an entry in place; Cancel
- [ ] Remove an entry, with Undo
- [ ] Logging an interaction switches on the channel its kind implies

### Newsletter helper

- [ ] "Ready to invite" means: not staff, status does not block invites, and either rated warm or
      closer or has at least one logged interaction
- [ ] For a ready person: a draft invite built from a template (first name, their first source and
      cohort, a hint from the latest interaction)
- [ ] "Copy invite", and "I sent it", which logs an entry and sets the status to invited
- [ ] For someone who opted in: a line saying they are subscribed
- [ ] Nothing is ever sent from rolly

## Merging

- [ ] "Merge two…" turns on tick boxes in the list; at most two can be ticked, and ticking a third
      drops the earliest
- [ ] A bar shows who is ticked, with "Compare and merge…" and "Clear"
- [ ] A compare screen shows both records and suggests which to keep as the main one (the one with
      more history, notes and contact details), with "Merge" and "Cancel"
- [ ] Merging combines: emails, links (the same LinkedIn profile is not repeated), sources, evidence,
      the interaction log, notes (marked with where they came from), channels and photo
- [ ] Empty fields on the main record are filled from the other; the closer rating wins; a set status
      beats "not contacted"
- [ ] The merged-away record leaves the list; nothing is deleted
- [ ] The main record lists what was merged into it, each with "Unmerge"
- [ ] Unmerge brings the other record back and removes exactly what it added
- [ ] A chain of merges (A into B, B into C) resolves to the final record

## Possible duplicates

- [ ] Same first and last name, ignoring case, accents and punctuation
- [ ] Same LinkedIn profile and the same first three letters of the first name
- [ ] Same email
- [ ] Hidden, merged-away and staff records are left out
- [ ] Likely duplicates are shown next to each other

## Importing

### LinkedIn connections file

- [ ] Reads `Connections.csv`, including the notes LinkedIn puts above the header row
- [ ] Accepts both header styles: LinkedIn's own (`URL`, `Email Address`) and the other one in use
      (`Profile URL`, `Email`)
- [ ] Reads quoted fields, commas inside quotes, and both kinds of line ending
- [ ] Tidies names: strips emoji and bracketed text, drops trailing credentials, keeps Jr and Sr
- [ ] Reads dates written as `12 Jan 2026` or `2026-01-12`
- [ ] Counts rows with no name (LinkedIn withholds some) and reports them as skipped
- [ ] Matches a row to an existing person by email or by LinkedIn profile; fills only empty fields
- [ ] Rows with no match become new people with stable IDs, so notes on them survive a re-import
- [ ] Importing again updates rows already there instead of doubling them
- [ ] When LinkedIn's own export is imported over rows that came from the other style of file, the
      earlier names are kept, and an earlier role that differs is kept as the headline
- [ ] A status line reports loaded, matched and new counts
- [ ] Rejects a file that is not a connections file and changes nothing

### Photos file

- [ ] Reads a JSON list of `[key, image]` pairs (JPEG, PNG or WebP)
- [ ] Skips entries that are not images or are too large
- [ ] Importing again replaces photos with the same key and keeps the rest

### The rolodex page's own data (new in rolly)

- [ ] Brings over the contact list with its IDs unchanged
- [ ] Brings over marks: closeness, status, channels, notes, interaction logs, hidden, edits
- [ ] Brings over merges with their receipts, so they can still be unmerged
- [ ] Brings over the LinkedIn rows, with their headline, "about" text and location where the page's
      store has them
- [ ] Brings over the photos, both the imported set and the ones added on a card
- [ ] Treats the page's contact list as one blended source and does not split it per community

## Exporting

- [ ] One Excel file with four sheets: Contacts, Interactions, Sources, About
- [ ] Contacts has 25 columns, in the page's order
- [ ] Column filters are on and column widths are set
- [ ] The file name carries today's date
- [ ] Merged-away records are left out; hidden and edited ones are flagged
- [ ] Very long cells are cut to fit Excel's limit
- [ ] The About sheet says the file holds other people's details and should be kept private

## Look and feel

- [ ] Two panes side by side; one column on a narrow screen
- [ ] Light and dark themes that follow the computer's setting
- [ ] Visible focus outlines, labelled controls, and reduced motion when the computer asks for it
- [ ] The same three typefaces as the page, served by rolly and not fetched from the internet
- [ ] A change made somewhere else (another tab, or an agent) shows up without a reload, and does not
      interrupt you while you are typing in the card

## New in rolly, beyond the page

These are not parity items. They are listed so the whole surface is in one place.

- [ ] Admin screens for fields, lists, views and settings (step 5)
- [ ] Access tokens, and a page showing what agents changed, with undo (steps 5 and 6)
- [ ] Pattern reports and meaning-based search (step 7)
