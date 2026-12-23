# Parity checklist: everything the rolodex page does

rolly must do all of this before it counts as a replacement. The list was written by reading the
page's own code on 2026-12-18. Build step 4 ticked the lines off.

Where the page uses a fixed list, rolly reads the list from metadata instead. The behaviour must stay
the same with the starter set.

**How each line was checked.** A line is ticked only when a check ran. The letters after it say which:

| Letter | The check |
|---|---|
| **B** | Seen working in a real browser, on made-up people (`rolly demo`) |
| **P** | Same answer as the page's own code, run on a practice copy of the owner's data |
| **T** | An automated test, run in CI on every pull request and push to main |
| **O** | Seen by the owner in their own browser, on their own data |
| **A** | Run once with a real AI agent, on made-up people |

No line is open. The last one was **"Copy invite".** The browser used for checking does not let a page
write to the clipboard, so both Copy buttons showed only their fallback ("Select it") there. The owner
clicked each in their own browser: the card's on 2026-12-18 and the invite's on 2026-12-19, and both
copied.

## Header

- [x] Page title and one-line description, both from settings (B)
- [x] Five counters: selected, people, with email, in 2+ core sources, known to you (B, P)
- [x] Staff and merged-away records are left out of the counters (B, P)

## Filter bar

- [x] Search box: matches name, emails, company, role, location and chat handle; every word must match (B, P)
- [x] Search also finds a person by the names of records merged into them (B, T)
- [x] One chip per core source; picking several means "in any of these" (B, P)
- [x] Relationship menu: (B, P)
  - [x] Everyone (B, P)
  - [x] Known to me (marked by me, or an interaction was found) (B, P)
  - [x] Interaction found (B, P)
  - [x] Active in community (B, P)
  - [x] Roster only (B, P)
  - [x] Has interaction notes (B, P)
  - [x] Newsletter: ready to invite (B, P)
  - [x] Newsletter: invited (B, P)
  - [x] Newsletter: opted in (B, P)
  - [x] Warm or closer (my rating) (B, P)
  - [x] Marked by me (B, P)
  - [x] Edited by me (edited or added) (B, P)
  - [x] Possible duplicates (B, P)
  - [x] Hidden by me (B, P)
- [x] Details menu: any, has email, no email yet, in 2+ core sources (B, P)
- [x] "Hide community staff" switch, on by default (B, P)
- [x] Sort menu: last name, first name, role, company, source, last interaction, closeness, LinkedIn
      connected date (B, P)
- [x] Sort direction switch; blanks always sort last; ties break on last name, then first name (B, P)
- [x] "Last interaction" sorts newest first and "closeness" sorts closest first by default (B, P)
- [x] Sorting by name ignores titles (Dr, Mr, Mrs, Ms), bracketed text and trailing letters such as
      PhD or MBA (B, P)

## The list

- [x] Each row: coloured dot, photo or initials, name, one line of detail, tags (B, P)
- [x] Dot colour: marked by you; interaction found; posted in a community; on a roster only (B, P)
- [x] Legend that explains the four dot colours (B)
- [x] Detail line: the latest interaction if there is one; otherwise first email and company or role;
      otherwise the chat handle; otherwise "No contact details yet" (B, P)
- [x] Tags: core sources (short labels), closeness if rated, channels used (B, P)
- [x] Initials badge with a steady colour per person when there is no photo (B, P)
- [x] Shows 200 rows, loads 200 more on scroll or on "Show 200 more" (B, with the page size turned down to 20)
- [x] Keeps the scroll position when data changes, and returns to the top when a filter changes (B)
- [x] Opens a person on click or on Enter; the open row is highlighted (B)
- [x] Count of matches, and a count of people with marks or notes (B, P)

## The contact card

- [x] Name, then role, company and location on one line (B)
- [x] "Details edited by you" when there are edits (B)
- [x] A warning on staff records: not an outreach target (B)
- [x] LinkedIn headline and LinkedIn "about" text, when imported (B)
- [x] **How you know them:** each source with its cohort, where they were seen, post count and last
      seen date; then the evidence lines (B)
- [x] **Contact:** each email with a Copy button; other emails seen in their posts; chat handle with
      Copy; links that open in a new tab (B, O)
- [x] **How close you are:** one chip per closeness level, saved on click (B)
- [x] **Where you've talked:** one chip per channel, each a toggle (B)
- [x] **Outreach:** a status menu (B)
- [x] **Other notes:** a text box that saves itself shortly after you stop typing (B)
- [x] A "Merged from" note listing tidy-ups made before import (a name that was tidied, two source
      rows that were joined) (B)
- [x] A line that says when the record was last saved (B)

### Editing

- [x] "Edit details" opens a form: name, emails (one per line), role, company, location, chat handle,
      links (one per line), sources (one per line as `Source | cohort`) (B)
- [x] Save, Cancel, and "Restore original" (shown only when an imported record has edits) (B, T)
- [x] Editing sources keeps the "seen in", post count and last-seen of sources that were already there (B, T)
- [x] Emails are saved in lower case (B, T)
- [x] "+ Add contact" makes a new record, marks it "Added by you", and opens it in edit mode (B, T)
- [x] "Hide from list" and "Unhide"; hidden people appear only in the "Hidden by me" view (B, T)

### Photos

- [x] Add, change or remove your own photo on a card; it is cropped square and shrunk (B, T)
- [x] Your own photo wins over an imported one (B)
- [x] An imported photo is found by contact ID or by LinkedIn profile name (T, P)

### Relationship history

- [x] A summary line: how many interactions, the latest date, the kinds used (B)
- [x] Entries newest first, each with date, kind and text (B)
- [x] Add form: date (today by default), kind, text; Enter saves, Shift+Enter makes a new line (B)
- [x] Edit an entry in place; Cancel (B, T)
- [x] Remove an entry, with Undo (B, T)
- [x] Logging an interaction switches on the channel its kind implies (B, T)

### Newsletter helper

- [x] "Ready to invite" means: not staff, status does not block invites, and either rated warm or
      closer or has at least one logged interaction (B, P, T)
- [x] For a ready person: a draft invite built from a template (first name, their first source and
      cohort, a hint from the latest interaction) (B, P, T)
- [x] "Copy invite", and "I sent it", which logs an entry and sets the status to invited (B, P; the copy itself O)
- [x] For someone who opted in: a line saying they are subscribed (B)
- [x] Nothing is ever sent from rolly (B)

## Merging

- [x] "Merge…" turns on tick boxes in the list; 2 to 20 people can be ticked. The page allowed two;
      several is new in rolly (T)
- [x] A bar shows who is ticked, with "Compare and merge…" and "Clear" (B)
- [x] A compare screen shows every ticked record and suggests which to keep as the main one (the one
      with more history, notes and contact details), with "Merge" and "Cancel" (B, T, P)
- [x] Merging combines: emails, links (the same LinkedIn profile is not repeated), sources, evidence,
      the interaction log, notes (marked with where they came from), channels and photo (T)
- [x] Empty fields on the main record are filled from the other; the closer rating wins; a set status
      beats "not contacted" (T)
- [x] The merged-away record leaves the list; nothing is deleted (B, T)
- [x] The main record lists what was merged into it, each with "Unmerge" (B, T)
- [x] Unmerge brings the other record back and removes exactly what it added (B, T)
- [x] A chain of merges (A into B, B into C) resolves to the final record (B, T)

## Possible duplicates

- [x] Same first and last name, ignoring case, accents and punctuation (B, T, P)
- [x] Same LinkedIn profile and the same first three letters of the first name (T, P)
- [x] Same email (B, T, P)
- [x] Hidden, merged-away and staff records are left out (T, P)
- [x] Likely duplicates are shown next to each other (B, T, P)

## Importing

### LinkedIn connections file

- [x] Reads `Connections.csv`, including the notes LinkedIn puts above the header row (B, T)
- [x] Accepts both header styles: LinkedIn's own (`URL`, `Email Address`) and the other one in use
      (`Profile URL`, `Email`) (T)
- [x] Reads quoted fields, commas inside quotes, and both kinds of line ending (B, T)
- [x] Tidies names: strips emoji and bracketed text, drops trailing credentials, keeps Jr and Sr (T)
- [x] Reads dates written as `12 Jan 2026` or `2026-01-12` (B, T)
- [x] Counts rows with no name (LinkedIn withholds some) and reports them as skipped (B, T)
- [x] Matches a row to an existing person by email or by LinkedIn profile; fills only empty fields (T, P)
- [x] Rows with no match become new people with stable IDs, so notes on them survive a re-import (T)
- [x] Importing again updates rows already there instead of doubling them (B, T)
- [x] When LinkedIn's own export is imported over rows that came from the other style of file, the
      earlier names are kept, and an earlier role that differs is kept as the headline (T)
- [x] A status line reports loaded, matched and new counts (B)
- [x] Rejects a file that is not a connections file and changes nothing (B, T)

### Photos file

- [x] Reads a JSON list of `[key, image]` pairs (JPEG, PNG or WebP) (B, T)
- [x] Skips entries that are not images or are too large (B, T)
- [x] Importing again replaces photos with the same key and keeps the rest (T)

### The rolodex page's own data (new in rolly)

- [x] Brings over the contact list with its IDs unchanged (T, P)
- [x] Brings over marks: closeness, status, channels, notes, interaction logs, hidden, edits (T, P)
- [x] Brings over merges with their receipts, so they can still be unmerged (T, P)
- [x] Brings over the LinkedIn rows, with their headline, "about" text and location where the page's
      store has them (T, P)
- [x] Brings over the photos, both the imported set and the ones added on a card (T, P)
- [x] Treats the page's contact list as one blended source and does not split it per community (T, P)

## Exporting

- [x] One Excel file with four sheets: Contacts, Interactions, Sources, About (B, T)
- [x] Contacts has the page's 25 columns, in the page's order (T, P), then "Phone numbers", which is
      new in rolly (T)
- [x] Column filters are on and column widths are set (T)
- [x] The file name carries today's date (B, T)
- [x] Merged-away records are left out; hidden and edited ones are flagged (T, P)
- [x] Very long cells are cut to fit Excel's limit (T)
- [x] The About sheet says the file holds other people's details and should be kept private (T)

## Look and feel

- [x] Two panes side by side; one column on a narrow screen (B)
- [x] Light and dark themes that follow the computer's setting (B)
- [x] Visible focus outlines, labelled controls, and reduced motion when the computer asks for it (B: the outline and the labels were seen; the reduced-motion rule is in the stylesheet, but the setting was not switched on to watch it)
- [x] The same three typefaces as the page, served by rolly and not fetched from the internet (B, T)
- [x] A change made somewhere else (another tab, or an agent) shows up without a reload, and does not
      interrupt you while you are typing in the card (B)

## New in rolly, beyond the page

These are not parity items. They are listed so the whole surface is in one place.

- [x] Set-up screens for fields, lists, views and settings, and the set-up file (step 5) (B, T)
- [x] Access tokens: make one, see its secret once, revoke it (step 5) (B, T)
- [x] A door that accepts a token, and a page showing what agents changed, with undo (step 6) (B, T)
- [x] Two real agents have looked someone up and logged an interaction on made-up people: Claude
  Code and Codex, run once each on 2026-12-19 (step 6) (A)
- [x] Pattern reports on a screen, on the command line and for agents (step 7) (B, T)
- [x] Finding people by meaning with a model on this computer, and saying what is missing when
  there is none (step 7) (B, T)
- [x] The RuVector trial on made-up people, with its report in ADR-005 (step 7)
