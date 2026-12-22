-- rolly schema, version 6: the Hunter.io settings (build plan for ADR-008, step B).

-- Off until the owner sets it up. The key is not here: it has a file of its own. A brand-new rolodex
-- gets its settings from the starter set, after this runs.
INSERT OR IGNORE INTO setting (key, value)
SELECT column1, column2 FROM (VALUES
  ('hunter_on', '0'),
  ('hunter_max_credits', '50'),
  ('hunter_miss_days', '90'),
  ('hunter_retries', '3'),
  ('hunter_first_wait', '2'),
  ('hunter_longest_wait', '60'),
  ('hunter_timeout', '20'),
  ('hunter_rate', '5'),
  ('hunter_pause_after', '5')
) WHERE EXISTS (SELECT 1 FROM setting);
