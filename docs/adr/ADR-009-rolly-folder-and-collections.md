# ADR-009: One rolly folder, named collections, and unsigned downloads

**Status:** Accepted (2026-12-23). The folder, settings file, collections and install scripts are built.
No release existed when this was written; 0.1.0 was made on 2026-12-23.

## Context

[ADR-004](ADR-004-data-folder-configurable.md) puts the data in `.rolly/` in the folder where
`rolly init` is run. A downloaded copy has no repo around it, so that could be any folder, such as
Downloads. The owner also wants separate collections of contacts, for example one for an event.

Downloads that are not signed can draw "unknown developer" warnings.

## Decision

The owner chose:

1. **One rolly folder, `~/.rolly`,** for downloaded and source-built copies alike.

   ```text
   ~/.rolly/
   ├── config.toml      which data folder opens by default
   ├── bin/             the program, put there by the install script
   └── data/
       ├── contacts/    the default collection
       └── ces-2027/    another collection, same shape
   ```

2. **Each collection is a separate rolodex:** its own database, photos, imports, backups, set-up,
   agent tokens and Hunter key.
3. **The default collection is `contacts`.** Commands take `--collection <name>` to open another, one
   at a time, and a command lists them. There is no collection picker in the screens.
4. **No code signing for now.** People install with a one-line script, and the install guide says
   what to do if a browser download draws a warning.

## What carries on as before

- `--data-dir`, then `ROLLY_DATA_DIR`, then the settings file still say where data is, and rolly
  never falls back to a new empty database.
- A data folder someone already has stays where it is. The settings file at
  `~/.config/rolly/config.toml` is still read.

## Consequences

**Good**

- One place to find, on every system, and nothing that needs an admin password.

**Costs and risks**

- Backups sit inside each collection, so deleting `~/.rolly` deletes contacts and backups together.
  The install guide must say to uninstall by removing only `bin/`.
- Without signing, a browser download is stopped on a Mac until the person allows it, and Windows
  may warn.
- This replaces ADR-004's default location. The rest of ADR-004 stands.
