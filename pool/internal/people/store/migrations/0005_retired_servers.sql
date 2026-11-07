-- A member's server can be retired through the pool, by the operator or by
-- the member. SQLite cannot change a CHECK in place, so the table is built
-- again with the new state, as SQLite's ALTER TABLE documentation describes.
CREATE TABLE member_servers_new (
  id           TEXT PRIMARY KEY,
  member_id    TEXT NOT NULL REFERENCES members (id),
  position     INTEGER NOT NULL CHECK (position >= 1), -- in the order declared
  label        TEXT NOT NULL,
  gpus         TEXT NOT NULL, -- as JSON
  deployments  TEXT NOT NULL, -- the deployment ids assigned on approval, as JSON
  registration TEXT NOT NULL CHECK (registration IN ('registering', 'registered', 'refused', 'retired')),
  problem      TEXT NOT NULL DEFAULT '',
  UNIQUE (member_id, position),
  UNIQUE (member_id, label)
);
INSERT INTO member_servers_new (id, member_id, position, label, gpus, deployments, registration, problem)
  SELECT id, member_id, position, label, gpus, deployments, registration, problem FROM member_servers;
DROP TABLE member_servers;
ALTER TABLE member_servers_new RENAME TO member_servers;
CREATE INDEX member_servers_registering ON member_servers (registration) WHERE registration = 'registering';
