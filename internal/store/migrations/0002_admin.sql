-- rolly schema, version 2: what the admin screens need (build step 5).

-- Two switches for the fields the owner adds: whether the field is shown on the card, and whether it
-- gets a column in the Excel file. The built-in fields have fixed places in both and ignore them.
ALTER TABLE field_def ADD COLUMN on_card  INTEGER NOT NULL DEFAULT 1;
ALTER TABLE field_def ADD COLUMN exported INTEGER NOT NULL DEFAULT 1;

-- A view can be taken off the filter menu without being lost.
ALTER TABLE view_def ADD COLUMN active INTEGER NOT NULL DEFAULT 1;

-- Access tokens for agents. Only a fingerprint of the secret is kept, so the file never holds a
-- secret that works. A token is never deleted, only revoked: the change journal points at its id.
CREATE TABLE token (
  id           TEXT PRIMARY KEY,
  name         TEXT NOT NULL,
  hash         TEXT NOT NULL UNIQUE,  -- SHA-256 of the secret, in hex
  scope        TEXT NOT NULL CHECK (scope IN ('read', 'write')),
  created_at   INTEGER NOT NULL,
  last_used_at INTEGER,
  revoked_at   INTEGER
) STRICT;
