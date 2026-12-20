-- rolly schema, version 5: the remote door (build step 8, ADR-007).

-- Hosted chat apps that introduced themselves at the remote door. Anyone who can reach the door can
-- add a row, so a row grants nothing: it only records where the owner's browser may be sent back to,
-- and every such address was on rolly's fixed list when the row was made.
CREATE TABLE remote_client (
  id            TEXT PRIMARY KEY,
  name          TEXT NOT NULL,     -- what the app calls itself: its own words, not checked
  redirect_uris TEXT NOT NULL,     -- a JSON list
  created_at    INTEGER NOT NULL,
  last_used_at  INTEGER
) STRICT;

-- One row per connection the owner approved. It is never deleted, only ended: the change journal
-- points at its id, the way it points at a token's.
CREATE TABLE remote_grant (
  id           TEXT PRIMARY KEY,
  client_id    TEXT NOT NULL,
  name         TEXT NOT NULL,      -- the name the change journal uses
  site         TEXT NOT NULL,      -- the site the owner's browser was sent back to
  scope        TEXT NOT NULL CHECK (scope IN ('read', 'write')),
  resource     TEXT NOT NULL,      -- the address this connection was made for
  created_at   INTEGER NOT NULL,
  last_used_at INTEGER,
  ended_at     INTEGER,
  ended_why    TEXT
) STRICT;

-- The secrets a connection holds, as fingerprints only. An access token is what a request carries.
-- A renewal token is swapped for a new pair, once.
CREATE TABLE remote_token (
  hash       TEXT PRIMARY KEY,     -- SHA-256 of the secret, in hex
  grant_id   TEXT NOT NULL REFERENCES remote_grant (id),
  kind       TEXT NOT NULL CHECK (kind IN ('access', 'refresh')),
  expires_at INTEGER NOT NULL,
  used_at    INTEGER               -- when a renewal token was swapped
) STRICT;
CREATE INDEX remote_token_grant ON remote_token (grant_id);

-- The switch and the public address. Off and empty until the owner sets them. A brand-new rolodex
-- gets its settings from the starter set, after this runs.
INSERT OR IGNORE INTO setting (key, value) SELECT 'remote_on', '0' WHERE EXISTS (SELECT 1 FROM setting);
INSERT OR IGNORE INTO setting (key, value) SELECT 'remote_address', '' WHERE EXISTS (SELECT 1 FROM setting);
