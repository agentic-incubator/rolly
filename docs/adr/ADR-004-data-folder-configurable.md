# ADR-004: One data folder, configurable, `.rolly/` by default

**Status:** Accepted (2026-12-18)

## Context

All data and images must be kept on the owner's computer. The owner asked for the data to sit beside
the code by default, in a hidden folder that git ignores, and for each user to be able to choose a
different place.

Two facts make the location matter:

- An agent starts `rolly mcp` from its own working folder, not from the repo. If rolly looked for
  `.rolly/` relative to "where I was started", it would quietly open an empty database.
- A released copy of rolly has no repo around it at all.

## Decision

Everything rolly stores lives in **one data folder**:

```text
.rolly/
  rolly.db      the SQLite database
  photos/       image files
  imports/      files brought in, kept so an import can be re-run
  backups/      dated copies of the database
  vectors/      the optional search index (can always be rebuilt)
```

- **Default:** a folder named `.rolly` in the folder where `rolly init` is run. In the repo, that is
  `rolly/.rolly/`, which `.gitignore` excludes.
- **Configurable:** `rolly init --data-dir <path>` puts it anywhere the user chooses.
- **Saved as a full path.** `rolly init` writes the full path into a small per-user settings file, so
  rolly opens the same database no matter where it is started from.
- **Order of lookup:** the `--data-dir` flag, then the `ROLLY_DATA_DIR` environment variable, then
  the settings file. If none points to a real folder, rolly stops and says so. It never falls back to
  a new empty database.
- **Agent set-up snippets** that rolly prints include the full path.

Safeguards for keeping data inside a repo folder:

- A test and a pre-commit check fail if anything under `.rolly/` is tracked by git, or if `.rolly/`
  is missing from `.gitignore`.
- `rolly backup` makes dated copies, and can copy to a folder outside the repo.

## Consequences

**Good**

- Code and data sit together, which is simple to find and to back up as one folder.
- Each user picks their own place.

**Costs and risks**

- `git clean -fdx` deletes ignored files, so it would delete the contacts. Backups matter.
- Any tool working in the repo folder, coding agents included, can read the data files. Git-ignored
  means "not in history and not on GitHub", not "hidden from programs on this computer".
- The settings file adds one more place to look when something is wrong. `rolly doctor` will show
  which folder is in use and why.

## Alternatives considered

- **A per-user folder outside the repo as the default** (the usual place for app data). Safer against
  `git clean` and stray agents. Not chosen as the default because the owner asked for the data to sit
  with the repo. It remains one `--data-dir` away.
- **Look for `.rolly/` in the current folder each time.** Rejected: an agent starting rolly from
  another folder would get an empty database without warning.
