-- rolly schema, version 3: what the pattern reports need (build step 7).
-- No table changes shape. Two starter choices and one setting get what a rolodex made by an older
-- rolly is missing, so the reports work on it without the owner having to tick anything.

-- "Give and take" counts the kinds of interaction marked as "you helped them" and "they helped
-- you". The two starter kinds get those marks unless the owner's rolodex already says otherwise.
UPDATE vocab_option SET meaning = json_set(meaning, '$.you_helped', json('true'))
 WHERE vocab_key = 'interaction_type' AND key = 'helped_them' AND json_extract(meaning, '$.you_helped') IS NULL;
UPDATE vocab_option SET meaning = json_set(meaning, '$.they_helped', json('true'))
 WHERE vocab_key = 'interaction_type' AND key = 'they_helped_me' AND json_extract(meaning, '$.they_helped') IS NULL;

-- "Going cold" means nothing logged for this many days. A brand-new rolodex gets its settings from
-- the starter set, after this runs, so the row is added only where settings already exist.
INSERT OR IGNORE INTO setting (key, value) SELECT 'cold_after_days', '90' WHERE EXISTS (SELECT 1 FROM setting);
