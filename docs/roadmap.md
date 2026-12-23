# Roadmap

What is **not built**, **needs testers** or is **not settled**. If something is here, do not count
on it yet.
Nothing here is a promise or a date.

The newest release is 0.2.0. Unless a row says otherwise, what is built here has been in rolly
since 0.1.0.

**Want to help?** Items marked **Needs testers** are built. [Help test rolly](help-test.md).

## Contents

- [What the statuses mean](#what-the-statuses-mean)
- [Releases and installing](#releases-and-installing)
- [Screens and computers](#screens-and-computers)
- [Hunter](#hunter)
- [Agents](#agents)
- [Chat apps on the web](#chat-apps-on-the-web)
- [Finding people by meaning](#finding-people-by-meaning)
- [Your data](#your-data)
- [Testing and code](#testing-and-code)
- [Security review](#security-review)
- [Documents](#documents)
- [Left out on purpose](#left-out-on-purpose)
- [Agents that need testers](#agents-that-need-testers)
- [Appendix: proposed options](#appendix-proposed-options)

## What the statuses mean

| Status | Meaning |
|---|---|
| **Planned** | Written into the build plan or a decision record, not built yet |
| **Not built** | Not built or not done, and nothing commits to it |
| **Partly built** | Works in part; the gap is named |
| **Needs testers** | Built, but not fully tested in real use. Please try it |
| **Needs research** | A question has to be answered first |
| **Parked** | You set it aside |

## Releases and installing

| ID | Item | Status | Where it stands |
|---|---|---|---|
| R2 | Installing from a release, and the install guide | **Needs testers** | Releases have been out since 0.1.0. The install check passed for 0.2.0 on Linux, Windows and an Intel Mac. The only Apple-chip Mac try was by hand, with 0.1.0. No new person has followed the guide. |
| R3 | The `~/.rolly` folder for every copy | **Needs testers** | Built ([ADR-009](adr/ADR-009-rolly-folder-and-collections.md)). Not tried on Windows or Linux by a person. |
| R4 | Telling people what to do about "unknown developer" warnings | **Needs testers** | Written in the user guide. The install line did not set one off on a Mac; a download through a browser has not been tried. No signing for now ([ADR-009](adr/ADR-009-rolly-folder-and-collections.md)). |
| R5 | Named collections (`--collection`) | **Needs testers** | Built. No screen for switching: you choose when you start rolly. |
| R6 | The install check on Macs | **Partly built** | Since 0.2.0 it starts on its own after a release. For 0.2.0 the Intel Mac check passed. The Apple-chip one got no Mac and was cancelled. More Macs are not expected before March 2027. |

## Screens and computers

| ID | Item | Status | Where it stands |
|---|---|---|---|
| S1 | rolly on Windows | **Needs testers** | It builds and its tests pass there; nobody has opened the screens. |
| S2 | Newer screens in Firefox, Safari and Windows | **Needs testers** | Fill gaps, colleagues, merging several. |
| S3 | Excel file opened in Excel and Numbers | **Needs testers** | Only its contents have been checked. |
| S4 | Reduced motion, token Copy button, dropping a file to import, editing lists and fields in set-up | **Needs testers** | Not proven by hand. |

## Hunter

| ID | Item | Status | Where it stands |
|---|---|---|---|
| H1 | Agents see where a fact came from | **Planned** | Step E of the Hunter plan. |
| H2 | A lookup tool for agents | **Not built** | The decision record says it would need its own decision. |
| H3 | Colleague search from several ticked people | **Not built** | Starts from one card today. |
| H4 | A large run against the real Hunter | **Needs testers** | Only single people so far. |
| H5 | Remembering who asked Hunter to stop | **Partly built** | Remembered by card, not by email. |
| H6 | Protecting the key file | **Partly built** | Not encrypted; access cannot be checked on Windows. |
| H7 | Hit rate, plan access, training on data, one refused lookup, the 2027-01-12 price change | **Needs research** | Not known. |
| H8 | Exa and Parallel as other services | **Parked** | Researched only ([notes](plans/enrichment-services.md)); you chose to stay with Hunter. |

## Agents

| ID | Item | Status | Where it stands |
|---|---|---|---|
| A1 | Agents and ways in that have not been run | **Needs testers** | See [below](#agents-that-need-testers). |
| A2 | Newest agent protocol (2026-07-28) | **Needs testers** | Covered by tests only. |

## Chat apps on the web

| ID | Item | Status | Where it stands |
|---|---|---|---|
| C1 | ChatGPT, Claude's phone app, a real rolodex, the **End** button | **Needs testers** | One trial, Claude on the web, practice data. |
| C2 | Grok | **Not built** | Refused until its return address is added. |
| C3 | A tunnel whose address stays the same | **Needs research** | Needed for real use. |

## Finding people by meaning

| ID | Item | Status | Where it stands |
|---|---|---|---|
| M1 | LM Studio, other models, other languages, large lists, `similar_contacts` with a real agent | **Needs testers** | Tried with Ollama and 56 people. |

## Your data

| ID | Item | Status | Where it stands |
|---|---|---|---|
| D1 | One-step `rolly restore` | **Needs testers** | Built, on the command line only. It restores only where there are no contacts. |
| D2 | Clearing out unused photo files | **Not built** | Waits for you to ask, because it deletes files. |
| D3 | Faster search index | **Not built** | Only if it is ever needed. |
| D4 | A view's saved sort order | **Partly built** | Stored but not used. |
| D5 | Tidying old entries in the change list | **Not built** | The decision record says a rule is needed later. |
| D6 | Links between contacts | **Not built** | For example "introduced by". |
| D7 | Grouping people into themes | **Parked** | You parked it on 2026-12-19. |
| D8 | Importing any spreadsheet or CSV | **Not built** | Import takes LinkedIn's file, photos and the old page's data. An agent with a changing token can add people one by one, which has not been tried with a real file. |

## Testing and code

| ID | Item | Status | Where it stands |
|---|---|---|---|
| T1 | Automated tests for the screens | **Not built** | Checked by hand today. |
| T2 | A test for `rolly enrich` | **Not built** | The command has none. |
| T3 | Script that makes the page-rule examples | **Not built** | Kept out of the repo because it loads your private page. |

## Security review

| ID | Item | Status | Where it stands |
|---|---|---|---|
| X1 | A person's security review of the remote door | **Not built** | Not done; some last fixes were not re-read. |
| X2 | Tests for some of the door's guards | **Partly built** | Including the form on the public page. |
| X3 | A stranger can fill the waiting list while it is open | **Partly built** | Connected apps keep working; known limit. |

## Documents

| ID | Item | Status | Where it stands |
|---|---|---|---|
| O1 | Explainer page, privacy guide, agent skills | **Partly built** | Build step 10. The [explainer page](https://agentic-incubator.github.io/rolly/) is online, since 0.2.0. The other two are not started. |

## Left out on purpose

These are choices, not gaps.

- Set-up changes cannot be undone from the change list.
- Agents cannot merge, hide, import, export everything or open set-up.

## Agents that need testers

Only Claude Code (starting rolly itself) and Codex (by address) have been tried. The lines below
come from each tool's help or documentation and **have not been run**.

**Claude Code, by address**

```bash
claude mcp add --transport http rolly http://127.0.0.1:7655/mcp --header "Authorization: Bearer <your token>"
```

**Codex, starting rolly itself**

```bash
codex mcp add rolly --env ROLLY_TOKEN=<your token> -- <full path to rolly> mcp
```

**OpenCode** (needs testers; from [its MCP page](https://opencode.ai/docs/mcp-servers/); `opencode mcp add --help`
in version 1.19.6 lists the same `--env`, `--url` and `--header` options)

```bash
opencode mcp add rolly --env ROLLY_TOKEN=<your token> -- <full path to rolly> mcp
```

Check it with `opencode mcp list`.

**The Claude desktop app** (needs testers; from the
[guide to local servers](https://modelcontextprotocol.io/docs/develop/connect-local-servers)).
Open Settings, then Developer, then **Edit Config**, and add rolly to the file it opens
(`claude_desktop_config.json`). Then quit the app fully and open it again.

```json
{
  "mcpServers": {
    "rolly": {
      "command": "<full path to rolly>",
      "args": ["mcp"],
      "env": { "ROLLY_TOKEN": "<your token>" }
    }
  }
}
```

**Antigravity** (needs testers; from [its MCP page](https://antigravity.google/docs/mcp)). The same lines as the
Claude desktop app, in the file `~/.gemini/config/mcp_config.json`. In the editor: the **…** menu
at the top of the agent panel, then **MCP Servers**, **Manage MCP Servers**, **View raw config**.

**Hermes** (needs testers; from [its MCP page](https://hermesagent.com/docs/user-guide/features/mcp)). Add this to
`~/.hermes/config.yaml`, then check it with `hermes mcp test rolly`.

```yaml
mcp_servers:
  rolly:
    command: "<full path to rolly>"
    args: ["mcp"]
    env:
      ROLLY_TOKEN: "<your token>"
```

## Appendix: proposed options

These are **suggestions to choose from. Nothing here is decided.** The first option is the one
suggested: usually the cheapest step that settles the question.

| ID | Suggested | Other options |
|---|---|---|
| R6 | Until Macs are free, run the install line by hand on a Mac after each release | Rent a Mac runner elsewhere; Leave it |
| S1 | One pass through the user guide in a Windows virtual machine | Ask a Windows user to try it; Call Windows experimental |
| S2 | Click through once in Firefox and Safari | Add an automated browser test for these flows; State Chrome as the tested browser |
| S3 | Open a practice export in both | Add a check against the file format in tests |
| S4 | One short hand-check list, run before each release | Automated browser tests |
| H1 | Add the source to what agents read, respecting hidden fields | Add only a yes-or-no "has Hunter facts"; Leave agents as they are and record that |
| H2 | Keep it out: agents cannot spend credits | One person at a time, with a daily limit; Agent asks, owner approves |
| H3 | Search each distinct company among the ticked, with one cost check | Leave as one card at a time |
| H4 | Run 25 people with a low credit limit | Wait until there is a real need |
| H5 | Also keep a one-way fingerprint of the email | Keep as is and say so |
| H6 | Use the system's password store where there is one | Add the Windows access check; Keep as is and say so |
| H7 | Read Hunter's terms and pricing again after 2027-01-12 and ask their support | Ask support now |
| H8 | Leave parked | Revisit if Hunter's hit rate disappoints |
| A1 | Try the Claude desktop app first | Try each in turn with a practice rolodex; Keep the lines, marked as not run |
| A2 | Try with the first agent that speaks it | — |
| C1 | One ChatGPT trial with a practice rolodex, pressing **End** at the finish | Call the remote door experimental |
| C2 | Leave out until someone asks | Check its published address and add it |
| C3 | Write up one named tunnel service | Leave the choice to the user, with a checklist |
| M1 | A timing test with a few thousand made-up people | Try LM Studio once; Say what was tried and stop there |
| D2 | A command that lists them, and deletes only on `--yes` | Leave them |
| D3 | Measure with a few thousand made-up people first | Add SQLite full-text search |
| D4 | Use it when the view is picked | Remove the setting |
| D5 | Measure growth first | Keep a year, after a backup |
| D6 | One "introduced by" field | Full links with kinds; Leave out |
| D7 | Leave parked | A small trial on real notes |
| D8 | An import screen, for you only: drop in a CSV, match its columns to fields, preview, then save after a backup | A command that takes a mapping file; Leave it to agents and write down how |
| T1 | A few browser tests for merge, fill gaps and colleagues | Keep a written hand-check list |
| T2 | Command test against a pretend Hunter | — |
| T3 | Leave the examples frozen | Rewrite the script to use a made-up page |
| X1 | Ask one reviewer before the next release | An automated security review now, a person later; Call the door experimental |
| X2 | Write the missing tests | — |
| X3 | Keep and document | Limit requests per caller |
| O1 | Privacy guide first | Agent skills first |
