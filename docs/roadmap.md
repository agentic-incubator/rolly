# Roadmap

What is **not built**, **not tried** or **not settled**. If something is here, do not count on it.
Nothing here is a promise or a date.

## Contents

1. [Releases and installing](#releases-and-installing)
2. [Screens and computers](#screens-and-computers)
3. [Hunter](#hunter)
4. [Agents not yet tried](#agents-not-yet-tried)
5. [Chat apps on the web](#chat-apps-on-the-web)
6. [Finding people by meaning](#finding-people-by-meaning)
7. [Your data](#your-data)
8. [Testing and code](#testing-and-code)
9. [Security review](#security-review)
10. [Documents](#documents)

## Releases and installing

- No release has been made. The upload step and the signed build record have never run.
- No installer, and no check of installing on the three systems.
- Where data should go for a downloaded copy is not decided, nor how to handle "unknown developer"
  warnings.

## Screens and computers

- Nobody has run rolly on Windows. `rolly doctor` cannot check there who may open the data folder.
- The newer screens (fill gaps, find colleagues, merging several) have not been tried in Firefox,
  Safari or Windows.
- The Excel file has never been opened in Excel or Numbers.
- The reduced-motion setting has not been watched.
- Not proven by hand: the token **Copy** button, dragging a real file onto the import box, and
  renaming, reordering, switching off and deleting in set-up.

## Hunter

- **Agents cannot see where a fact came from** (the plan's step E).
- **Excel export leaves out phone numbers.**
- Colleague search starts from one card only, not from several people ticked in the list.
- A large run has not been tried against the real Hunter. The owner tried one person at a time.
- A person who asked Hunter to stop is remembered by their card, not their email, so a second,
  unmerged card for them would be asked about once more.
- On Windows rolly cannot check who may open the key file. The file is not encrypted.
- Not known: how often Hunter finds people (only a 25-person trial), why one lookup was refused,
  which paid plans include this access, and whether Hunter learns from what is sent. Hunter's price
  for searches changes on 2027-01-12.
- Exa and Parallel were only researched ([notes](plans/enrichment-services.md)).

## Agents not yet tried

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

**OpenCode** (not tried; from [its MCP page](https://opencode.ai/docs/mcp-servers/); `opencode mcp add --help`
in version 1.19.6 lists the same `--env`, `--url` and `--header` options)

```bash
opencode mcp add rolly --env ROLLY_TOKEN=<your token> -- <full path to rolly> mcp
```

Check it with `opencode mcp list`.

**The Claude desktop app** (not tried; from the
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

**Antigravity** (not tried; from [its MCP page](https://antigravity.google/docs/mcp)). The same lines as the
Claude desktop app, in the file `~/.gemini/config/mcp_config.json`. In the editor: the **…** menu
at the top of the agent panel, then **MCP Servers**, **Manage MCP Servers**, **View raw config**.

**Hermes** (not tried; from [its MCP page](https://hermesagent.com/docs/user-guide/features/mcp)). Add this to
`~/.hermes/config.yaml`, then check it with `hermes mcp test rolly`.

```yaml
mcp_servers:
  rolly:
    command: "<full path to rolly>"
    args: ["mcp"]
    env:
      ROLLY_TOKEN: "<your token>"
```


- The newest version of the agent protocol (2026-07-28) is covered by tests only.

## Chat apps on the web

- ChatGPT, Claude's phone app and a real rolodex have not been tried. Only one trial was made, with
  Claude on the web and a practice rolodex.
- Grok is refused until its return address is added.
- The **End** button has not been seen working against a real app.
- Using it for real needs a tunnel whose address stays the same.

## Finding people by meaning

- Not tried: LM Studio, other model families, text that is not English, more than 56 people with a
  real model, thousands of people, or `similar_contacts` with a real agent.

## Your data

- A one-step `rolly restore`.
- Clearing out photo files nobody uses.
- A faster keyword index (today rolly reads through the list).
- A view's saved sort order is stored but not used.
- Set-up changes cannot be undone from the change list (on purpose).
- Tidying old entries from the change list.
- Links between contacts.
- Grouping people into themes (parked).

## Testing and code

- No automated test runs the screens' JavaScript. They are checked by hand.
- `rolly enrich` has no command test.
- The script that made the page-rule examples is not in this repo, so they cannot be remade here.
- Two program messages are out of date: they call the set-up button "the lock", and one says
  merging waits for the screens.

## Security review

- No person has done a security review of the remote door, and some last fixes were not re-read.
- Some of its guards have no test of their own, including the form on the public page.
- Someone who knows your public address can fill the short waiting list while it is open.

## Documents

- An explainer web page, a separate privacy guide and skills for agents.
