# Set-up screens: review and proposed redesign

Status: on 2026-12-21 the owner chose to have steps A to C built. They are built on the
`feat/settings-redesign` branch and **wait for the owner's review**. While reviewing on
2026-12-22 the owner asked for three more things, now built: step D as tabs on the Agents screen, a
pick list of downloaded models on Meaning search, and a sprocket in place of the lock, turning while
set-up is open.
Sketch to click through: [settings-redesign-mockup.html](settings-redesign-mockup.html).
The findings below describe the screens before the change. Reviewed against a practice rolodex of made-up people.

## What is wrong now

| # | Where | Finding |
|---|---|---|
| 1 | All | Six tabs in one flat row, in no order a new person can read |
| 2 | All | Labels are small grey capitals and help is 12px grey text, shown all the time |
| 3 | Settings | Ten unrelated settings in one column, half the width unused, one Save at the bottom |
| 4 | Settings | Most screens save at once; this one waits for Save. Changing tab drops what was typed, with no warning |
| 5 | Settings | The description is cut off in a one-line box |
| 6 | Settings | Invite wording lists its placeholders in a sentence and has no preview |
| 7 | Settings | Meaning search says "make the index again" but does not say that the Patterns page does it |
| 8 | Fields | 20 rows, each with the same dropdown; what agents can see is hard to take in |
| 9 | Views | 14 rows of text boxes; "Add a view" is below all of them |
| 10 | Agents | Three jobs on one screen: local agents, the remote door and the change history |
| 11 | Phone width | The screens stack, but the Settings tab is a very long single scroll |

Lists already works best: choices on the left, one list's details on the right. The proposal carries
that shape to the other screens.

## Proposal

1. **A side menu in four groups** replaces the tab row: Your rolodex, What you keep, Who else can
   look, Safekeeping. Each line has an icon and, where useful, a count or "Off".
2. **List and detail** for Fields, Lists and Views.
3. **Help only on request:** an (i) button beside a setting opens a panel from the right with what it
   does, where you notice it, and good values. Esc closes it.
4. **Three type sizes that mean something:** screen title, setting name, one line saying the effect.
   No capitals.
5. **Shading for meaning:** plain for settings, blue for "what this produces", amber for unsaved
   changes and secrets.
6. **A live preview** of the invite, with buttons that insert each placeholder.
7. **One save rule:** switches and pickers save at once; typed forms show an unsaved-changes bar and
   warn before you leave.

## Suggested order, one approval per step

| Step | What |
|---|---|
| A | The side menu, the type and shading rules, and the Settings tab split into three screens |
| B | Help panel, invite preview, unsaved-changes guard |
| C | Fields and Views as list and detail |
| D | The three Agents screens (touches step 8's screen, so after the owner's step 8 review) |

## Limits to keep

- No inline scripts or styles and no `innerHTML` (a test checks). The sketch breaks both rules to
  stay one file; the real screens do not.
- Built-in fields: only the name and agent access can change.
- Field groups such as "Who they are" are not stored today. They would be fixed by the screen.
