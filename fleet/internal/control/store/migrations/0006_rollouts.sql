-- Rollouts: the spec each instance's server was last given, as JSON (empty
-- when none was), and the move a rollout has it in; and the sessions relays
-- report on each instance.
ALTER TABLE assignments ADD COLUMN deployed         TEXT NOT NULL DEFAULT '';
ALTER TABLE assignments ADD COLUMN upgrading_since  TEXT NOT NULL DEFAULT ''; -- by fleet control's clock; empty when not moving
ALTER TABLE assignments ADD COLUMN upgrade_revision INTEGER NOT NULL DEFAULT 0;
ALTER TABLE server_status ADD COLUMN instances TEXT NOT NULL DEFAULT '{}'; -- JSON: deployment id → sessions
