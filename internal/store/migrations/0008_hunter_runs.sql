-- rolly schema, version 8: filling gaps (ADR-008, step D).

-- One press of Start. A run keeps its place, so it can be stopped and carried on.
CREATE TABLE hunter_run (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  started_at  INTEGER NOT NULL,
  state       TEXT NOT NULL CHECK (state IN ('running', 'paused', 'done', 'closed')),
  want        TEXT NOT NULL,            -- JSON: the fields asked for
  max_credits REAL NOT NULL,
  spent       REAL NOT NULL DEFAULT 0,
  note        TEXT NOT NULL DEFAULT ''  -- why it stopped, in words
) STRICT;

-- The people in a run.
CREATE TABLE hunter_item (
  run_id     INTEGER NOT NULL REFERENCES hunter_run (id),
  contact_id TEXT NOT NULL REFERENCES contact (id),
  position   INTEGER NOT NULL,
  state      TEXT NOT NULL CHECK (state IN ('waiting', 'found', 'nothing', 'failed', 'blocked')),
  detail     TEXT NOT NULL DEFAULT '',
  change_id  INTEGER NOT NULL DEFAULT 0, -- the journal row, so the run can be undone
  PRIMARY KEY (run_id, contact_id)
) STRICT;

-- What happened the last time each person was asked about. 'blocked' is for good: they asked Hunter
-- to stop using their data.
CREATE TABLE hunter_asked (
  contact_id TEXT PRIMARY KEY REFERENCES contact (id),
  asked_on   TEXT NOT NULL,
  outcome    TEXT NOT NULL CHECK (outcome IN ('found', 'nothing', 'blocked'))
) STRICT;

-- "Do not contact" also means "do not look up". The rule reads the flag, never the label.
UPDATE vocab_option SET meaning = json_set(meaning, '$.no_lookup', json('true'))
WHERE vocab_key = 'status' AND key = 'do_not_contact';
