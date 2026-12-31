-- Plan #11: findings chaining. Add a 'depends_on' edge relation so a finding can
-- declare that it is only reachable/exploitable because a prerequisite finding
-- holds (an attack chain). schema.sql recreates ck_edge_rel as a named
-- constraint with the five base relations before migrations run; this widens it
-- to include 'depends_on' on existing installs. Idempotent.
ALTER TABLE exploration_edges DROP CONSTRAINT IF EXISTS ck_edge_rel;
ALTER TABLE exploration_edges ADD CONSTRAINT ck_edge_rel
    CHECK (rel IN ('spawns','derived_from','yields','proves','covers','depends_on'));
