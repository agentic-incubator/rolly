-- rolly's database, version 1. See docs/adr/ADR-006-layers-metadata-journal.md.
-- Times are milliseconds since 1970 (UTC). Dates are text, YYYY-MM-DD.

-- One row per person. A contact is never deleted by a merge or a hide.
CREATE TABLE contact (
  id          TEXT PRIMARY KEY,
  seq         INTEGER NOT NULL UNIQUE,   -- the order contacts first arrived in
  created_by  TEXT NOT NULL CHECK (created_by IN ('import', 'owner', 'agent')),
  created_at  INTEGER NOT NULL,
  hidden      INTEGER NOT NULL DEFAULT 0,
  merged_into TEXT REFERENCES contact (id)
) STRICT;

-- The layers of facts about a person. A source record is what one import said. The edit record is
-- the owner's corrections. The mine record is the owner's own marks (closeness, status, notes).
CREATE TABLE record (
  id          INTEGER PRIMARY KEY,
  contact_id  TEXT NOT NULL REFERENCES contact (id),
  layer       TEXT NOT NULL CHECK (layer IN ('source', 'edit', 'mine')),
  source_kind TEXT NOT NULL DEFAULT '',  -- source layer only: 'page' or 'linkedin'
  source_key  TEXT NOT NULL DEFAULT '',  -- source layer only: the record's stable key in that source
  data        TEXT NOT NULL,             -- JSON
  updated_at  INTEGER NOT NULL
) STRICT;
CREATE UNIQUE INDEX record_one_per_layer ON record (contact_id, layer, source_kind, source_key);
CREATE UNIQUE INDEX record_source_key ON record (source_kind, source_key) WHERE layer = 'source';

-- The relationship history. The key is the contact plus the entry's id: a merge copies entries from
-- one person to another and keeps their ids, so an id alone is not unique.
CREATE TABLE interaction (
  contact_id   TEXT NOT NULL REFERENCES contact (id),
  id           TEXT NOT NULL,
  happened_on  TEXT NOT NULL DEFAULT '',
  type_key     TEXT NOT NULL,
  body         TEXT NOT NULL,
  logged_at    INTEGER NOT NULL,
  from_contact TEXT NOT NULL DEFAULT '',  -- set on entries a merge copied in
  removed_at   INTEGER,                   -- NULL while the entry is live
  PRIMARY KEY (contact_id, id)
) STRICT;

-- Photos are files in the data folder's photos/ folder. An imported photo is filed under a contact
-- id or a LinkedIn profile name and may match nobody yet. The owner's own photo is filed under the
-- contact id and wins.
CREATE TABLE photo (
  id        INTEGER PRIMARY KEY,
  origin    TEXT NOT NULL CHECK (origin IN ('import', 'mine')),
  match_key TEXT NOT NULL,
  file      TEXT NOT NULL,
  mime      TEXT NOT NULL,
  bytes     INTEGER NOT NULL,
  added_at  INTEGER NOT NULL,
  UNIQUE (origin, match_key)
) STRICT;

-- One row per merge. The receipt says exactly what the merge added, so it can be taken out again.
CREATE TABLE merge (
  primary_id   TEXT NOT NULL REFERENCES contact (id),
  secondary_id TEXT NOT NULL REFERENCES contact (id),
  merged_at    INTEGER NOT NULL,
  receipt      TEXT NOT NULL,  -- JSON
  PRIMARY KEY (primary_id, secondary_id)
) STRICT;

-- The change journal: who changed what, with the value before and after.
CREATE TABLE change (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  at         INTEGER NOT NULL,
  actor_kind TEXT NOT NULL CHECK (actor_kind IN ('owner', 'agent', 'import')),
  actor_name TEXT NOT NULL DEFAULT '',
  token_id   TEXT NOT NULL DEFAULT '',
  contact_id TEXT NOT NULL DEFAULT '',
  action     TEXT NOT NULL,
  detail     TEXT NOT NULL,  -- JSON
  undoes     INTEGER REFERENCES change (id),
  undone_by  INTEGER REFERENCES change (id)
) STRICT;
CREATE INDEX change_contact ON change (contact_id, id);

-- Worked out from the layers. Both tables can be emptied and rebuilt at any time.
CREATE TABLE contact_resolved (
  contact_id  TEXT PRIMARY KEY REFERENCES contact (id),
  data        TEXT NOT NULL,             -- JSON: the person as the owner sees them
  sort_first  TEXT NOT NULL,
  sort_last   TEXT NOT NULL,
  search_text TEXT NOT NULL,
  root_id     TEXT NOT NULL DEFAULT '',  -- set when this person was merged into another
  hidden      INTEGER NOT NULL,
  staff       INTEGER NOT NULL
) STRICT;
CREATE TABLE membership (
  contact_id TEXT NOT NULL REFERENCES contact (id),
  position   INTEGER NOT NULL,
  source_key TEXT NOT NULL,
  detail     TEXT NOT NULL DEFAULT '',
  seen_in    TEXT NOT NULL DEFAULT '[]',
  posts      INTEGER NOT NULL DEFAULT 0,
  last_seen  TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (contact_id, position)
) STRICT;
CREATE INDEX membership_source ON membership (source_key);

-- Metadata the owner manages: lists of choices, fields, saved views and settings.
CREATE TABLE vocab (
  key    TEXT PRIMARY KEY,
  label  TEXT NOT NULL,
  system INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE TABLE vocab_option (
  vocab_key   TEXT NOT NULL REFERENCES vocab (key),
  key         TEXT NOT NULL,
  label       TEXT NOT NULL,
  short_label TEXT NOT NULL DEFAULT '',
  rank        INTEGER NOT NULL,
  active      INTEGER NOT NULL DEFAULT 1,
  meaning     TEXT NOT NULL DEFAULT '{}',  -- JSON flags the logic reads, never the label
  PRIMARY KEY (vocab_key, key)
) STRICT;
CREATE TABLE field_def (
  key          TEXT PRIMARY KEY,
  label        TEXT NOT NULL,
  type         TEXT NOT NULL,
  layer        TEXT NOT NULL CHECK (layer IN ('record', 'mine')),
  vocab_key    TEXT REFERENCES vocab (key),
  on_merge     TEXT NOT NULL CHECK (on_merge IN ('keep', 'fill', 'union', 'min_rank', 'alias')),
  agent_access TEXT NOT NULL CHECK (agent_access IN ('none', 'read', 'write')),
  searchable   INTEGER NOT NULL DEFAULT 0,
  system       INTEGER NOT NULL DEFAULT 0,
  rank         INTEGER NOT NULL,
  active       INTEGER NOT NULL DEFAULT 1
) STRICT;
CREATE TABLE view_def (
  key    TEXT PRIMARY KEY,
  label  TEXT NOT NULL,
  filter TEXT NOT NULL,  -- JSON
  sort   TEXT NOT NULL DEFAULT '',
  rank   INTEGER NOT NULL,
  system INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE TABLE setting (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
) STRICT;

-- A log of imports: what was read and what it changed.
CREATE TABLE import_run (
  id      INTEGER PRIMARY KEY,
  at      INTEGER NOT NULL,
  kind    TEXT NOT NULL,
  source  TEXT NOT NULL,
  summary TEXT NOT NULL  -- JSON
) STRICT;
