-- rolly schema, version 7: phone numbers, and the view of people Hunter filled (ADR-008, step C).

-- A brand-new rolodex gets these from the starter set, after this runs. Phone numbers start hidden
-- from agents, since a cloud AI passes on what it reads.
INSERT OR IGNORE INTO field_def (key, label, type, layer, vocab_key, on_merge, agent_access, searchable, system, rank, active, on_card, exported)
SELECT 'phones', 'Phone numbers', 'list', 'record', NULL, 'union', 'none', 0, 1, (SELECT coalesce(max(rank), 0) + 1 FROM field_def), 1, 1, 1
WHERE EXISTS (SELECT 1 FROM field_def);

INSERT OR IGNORE INTO view_def (key, label, filter, sort, rank, system, active)
SELECT 'enriched', 'Enriched by Hunter', '{"test":"enriched"}', '', (SELECT coalesce(max(rank), 0) + 1 FROM view_def), 1, 1
WHERE EXISTS (SELECT 1 FROM view_def);
