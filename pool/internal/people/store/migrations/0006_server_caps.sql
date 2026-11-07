-- The most sessions each of a member's server's instances takes, as the
-- operator capped it: JSON, deployment id → sessions; an instance not in it
-- takes its deployment's capacity.
ALTER TABLE member_servers ADD COLUMN capacities TEXT NOT NULL DEFAULT '{}';
