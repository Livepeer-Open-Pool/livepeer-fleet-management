-- What a deployment's container needs beyond its image and port, for the
-- Compose file fleet control signs for each server.
ALTER TABLE deployments ADD COLUMN command    TEXT NOT NULL DEFAULT '[]'; -- JSON list of strings
ALTER TABLE deployments ADD COLUMN env        TEXT NOT NULL DEFAULT '[]'; -- JSON list of {"name","value"}
ALTER TABLE deployments ADD COLUMN gpus       TEXT NOT NULL DEFAULT 'all'; -- all, none, or a number
ALTER TABLE deployments ADD COLUMN shm_size   TEXT NOT NULL DEFAULT '';
ALTER TABLE deployments ADD COLUMN cache_path TEXT NOT NULL DEFAULT '';
