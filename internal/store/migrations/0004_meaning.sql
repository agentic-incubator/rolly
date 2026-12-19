-- rolly schema, version 4: the index that meaning-based search reads (build step 7, ADR-005).

-- One row per person: a vector a model made from what is known about them. Only the vector is kept,
-- never the text it was made from. The index can always be made again from the rest of the
-- database, so losing it loses nothing.
CREATE TABLE embedding (
  contact_id TEXT PRIMARY KEY REFERENCES contact (id),
  scheme     TEXT NOT NULL,     -- how the vector was made: engine, model, labels. Others are not compared
  text_hash  TEXT NOT NULL,     -- a fingerprint of the text, to tell when the person has changed
  dims       INTEGER NOT NULL,  -- how many numbers the vector has
  norm       REAL NOT NULL,     -- its length, needed for a score
  vector     BLOB NOT NULL,     -- one signed byte per number
  made_at    INTEGER NOT NULL
) STRICT;
CREATE INDEX embedding_scheme ON embedding (scheme, dims);

-- Where the model is, and which one. An empty model name means meaning-based search is off. A
-- brand-new rolodex gets its settings from the starter set, after this runs.
INSERT OR IGNORE INTO setting (key, value) SELECT 'meaning_url', 'http://127.0.0.1:11434/v1' WHERE EXISTS (SELECT 1 FROM setting);
INSERT OR IGNORE INTO setting (key, value) SELECT 'meaning_model', '' WHERE EXISTS (SELECT 1 FROM setting);
