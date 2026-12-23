# rolly maintainer guide

For whoever changes rolly's code. The working rules are in [AGENTS.md](../AGENTS.md); they win over
this page. The design in depth is in [architecture.md](architecture.md).

## Contents

1. [The shape of it](#1-the-shape-of-it)
2. [Set up to work](#2-set-up-to-work)
3. [Where things live](#3-where-things-live)
4. [How data is kept](#4-how-data-is-kept)
5. [Security rules](#5-security-rules)
6. [Making common changes](#6-making-common-changes)
7. [Hunter](#7-hunter)
8. [Checking your work](#8-checking-your-work)
9. [Pull requests and releases](#9-pull-requests-and-releases)
10. [When things break](#10-when-things-break)

---

## 1. The shape of it

One Go program. The screens are plain HTML, CSS and JavaScript built into it.

![Screens, commands and agents all go through the core, which alone uses the database](images/parts.svg)

**The one rule that holds it together:** every read and change goes through `internal/core`.

## 2. Set up to work

`mise.toml` pins the Go and linter versions. Only two libraries are used: `modernc.org/sqlite` and
`BurntSushi/toml`. Ask before adding another.

Building needs Go 1.26 or newer; rolly is built and tested with 1.27.5. When the first release is
out, drop **Build it yourself, until the first release** from the user guide and the "no release
yet" notes there and in the README.

```bash
go build -o rolly ./cmd/rolly
```

Turn on the commit check once in each clone:

```bash
git config core.hooksPath .githooks
```

**Never work against real data.** A newer build upgrades a database just by opening it. Always give
both a scratch data folder and a scratch settings file. Without them, `rolly init` writes to
`~/.rolly` in your real home folder:

```bash
ROLLY_CONFIG=/tmp/rolly-scratch.toml ./rolly demo /tmp/rolly-demo
```

```bash
ROLLY_CONFIG=/tmp/rolly-scratch.toml ./rolly serve --data-dir /tmp/rolly-demo
```

## 3. Where things live

| Path | Job |
|---|---|
| `cmd/rolly` | Commands. `main.go` lists them |
| `internal/core` | Rules, layers, journal, undo, merge, search, imports, tokens |
| `internal/store` | SQLite and `migrations/` |
| `internal/meta` | Fields, lists, views, settings and the starter set |
| `internal/web` | Screens (`static/`) and their API |
| `internal/mcp`, `internal/remote` | Agents on this computer; chat apps on the web |
| `internal/hunter`, `internal/enrich` | Talking to Hunter; who, what it costs, runs |
| `internal/vector` | Meaning search |
| `internal/backup`, `intake`, `export`, `pagedata`, `pagerules` | Backups, safe imports, Excel, the old page's data and rules |
| `internal/auth`, `datadir`, `demo` | Sign-in, finding the folder, practice people |
| `internal/notices`, `repocheck` | Licence gathering; a test that git holds no data |

## 4. How data is kept

- A person is a stack of **layers**: what each source said, what Hunter found, your edits and your
  marks. `resolve.go` works out what you see.
- Every change is written in a **journal**, with who made it.
- **Merging** hides the other record and keeps a receipt, so it can be unmerged.
- A database change is a **new numbered file** in `internal/store/migrations/`. rolly copies the
  database before upgrading.

## 5. Security rules

| Rule | Why |
|---|---|
| Listen on `127.0.0.1` only while building | The rolodex holds other people's details |
| Agents get no merge, hide, import, export, set-up or Hunter tools | ADR-003, ADR-008 |
| Text written by others is marked as data for agents | It must never be followed as instructions |
| No inline script or style, no `innerHTML` | A test enforces it |
| Secrets are shown once and stored as hashes; never log one | Tokens and sign-in codes |
| Tests never touch the network or real data | Use `t.TempDir()` and `httptest` |
| Only made-up names in code, tests and documents | The repository is public |

## 6. Making common changes

**A new field or view.** Most need no code: set-up does it. A built-in one goes in `internal/meta`,
plus a migration so existing databases get it.

**A new change to people.** Add it in `internal/core`, write it to the journal, and teach
`journal.go` how to undo it.

**A new screen action.** Add a route in `internal/web`, then the JavaScript in `static/`. Build
elements with the `h()` helper.

**A new agent tool.** Add it in `internal/mcp/tools.go`, calling a method in `core/agent.go`. Check
what the owner holds back from agents.

**A library, typeface or the sorting table changed.** Regenerate the notices:

```bash
go run ./internal/notices/gen
```

## 7. Hunter

- One fixed address, the key in a header, no redirects ([ADR-008](adr/ADR-008-hunter-gap-filling.md)).
- The key is in `hunter.key` in the data folder, or `ROLLY_HUNTER_API_KEY`.
- `internal/enrich` decides who is skipped: hidden, staff, "Do not contact", "Never look up",
  blocked, asked recently, nothing missing, nothing to match on.
- Colleague search results are held in memory only.
- To try screens without spending credits, point `hunter.Address` at a pretend server with a Go
  `-overlay` file. Never change the address in a commit.

## 8. Checking your work

Before every commit:

```bash
go vet ./... && go test ./...
```

```bash
golangci-lint run
```

No automated test runs the screens' JavaScript. After changing it, click through with a demo folder.

## 9. Pull requests and releases

- Work on a branch. **Push, open a pull request or merge only when the owner says so.**
- Commits and pull request titles are Conventional Commits (`feat:`, `fix:`, `docs:`).
- Continuous integration (CI) runs lint, tests on Linux, Windows and macOS, and a build for every
  system. The macOS test is **optional** and has its own workflow (`ci-macos.yml`), because GitHub often
  has no Mac free. Read its line if it
  is red.
- `release-please` keeps a "chore: release" pull request. **Merging it publishes a release.** Leave
  it to the owner. The first release, 0.1.0, was made on 2026-12-23.
- After a release is uploaded, **Install check** installs it on Linux and Windows, starts it and
  uninstalls it. **Install check (macOS)** does the same on a Mac in a run of its own, because GitHub's
  Mac runners are often not to be had; a run that never got one says nothing about the release. A red run does not take the release back: read it and fix forward. To check a release
  again, run the workflow by hand from the repository's **Actions** page. Run the scripts in
  `.github/scripts/` only on a throwaway machine: they refuse if `~/.rolly` is already there.
- `install.sh` and `install.ps1` pick a download by the names in the release's `checksums.txt`. If
  `.goreleaser.yaml` changes how files are named, change the scripts and `install_test.go` with it.
  The uninstall scripts remove the program only. Never let them delete data or settings.
- Never run GoReleaser in your working folder: `--clean` empties `dist/`.

## 10. When things break

| Problem | Look here |
|---|---|
| A test says notices are out of date | Run the notices generator above |
| A newer database will not open in an older build | Use the newer build, or the `.db` copy in `backups/` |
| The data folder is refused | Git could commit it; `rolly doctor` says why |
| A Hunter run stops | It pauses after several failures in a row, or at your credit limit |

Open items are in the [roadmap](roadmap.md).
