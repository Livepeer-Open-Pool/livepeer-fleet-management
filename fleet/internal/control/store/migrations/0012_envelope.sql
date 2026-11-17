-- A deployment's envelope: the live runner standard's registration metadata,
-- as the operator wrote it; empty for none.
ALTER TABLE deployments ADD COLUMN envelope TEXT NOT NULL DEFAULT '';
