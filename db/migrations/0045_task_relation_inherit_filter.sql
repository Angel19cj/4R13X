-- Plan #12: selective inheritance. A task inherits knowledge (facts/findings/
-- intents) from its directly related source tasks; this adds an optional
-- per-relation inherit_filter so a task can inherit only part of a source's
-- graph instead of everything. NULL (the default, and every existing row) means
-- inherit all — so behavior is unchanged until a filter is set.
--
-- Shape: {"kinds": ["finding", ...]} — an allowlist of node kinds to inherit
-- from that source. An absent/empty kinds list inherits all kinds.
ALTER TABLE task_relations ADD COLUMN IF NOT EXISTS inherit_filter JSONB;
