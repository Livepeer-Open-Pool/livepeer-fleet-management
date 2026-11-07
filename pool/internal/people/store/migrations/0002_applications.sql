-- Applications to join the pool in this region, kept as signed.
CREATE TABLE applications (
  id           TEXT PRIMARY KEY,
  address      TEXT NOT NULL,
  display_name TEXT NOT NULL,
  servers      TEXT NOT NULL, -- the servers declared and their GPUs, as JSON
  terms        TEXT NOT NULL, -- the terms signed, as JSON: scope, version and hash of each
  message      TEXT NOT NULL, -- the text signed
  signature    TEXT NOT NULL,
  status       TEXT NOT NULL CHECK (status IN ('pending', 'approved', 'rejected')),
  reason       TEXT NOT NULL DEFAULT '',
  created_at   TEXT NOT NULL,
  decided_at   TEXT
);
-- One application waiting per address, whatever the service checked first.
CREATE UNIQUE INDEX one_pending_application ON applications (address) WHERE status = 'pending';
CREATE INDEX applications_by_address ON applications (address, created_at);

-- Approved applicants: one member per address, each made by one application.
CREATE TABLE members (
  id             TEXT PRIMARY KEY,
  address        TEXT NOT NULL UNIQUE,
  display_name   TEXT NOT NULL,
  status         TEXT NOT NULL CHECK (status IN ('active', 'banned')),
  application_id TEXT NOT NULL UNIQUE REFERENCES applications (id),
  created_at     TEXT NOT NULL
);

-- Members' servers, by their id in fleet control, and whether fleet control
-- has taken each yet.
CREATE TABLE member_servers (
  id           TEXT PRIMARY KEY,
  member_id    TEXT NOT NULL REFERENCES members (id),
  position     INTEGER NOT NULL CHECK (position >= 1), -- in the order declared
  label        TEXT NOT NULL,
  gpus         TEXT NOT NULL, -- as JSON
  deployments  TEXT NOT NULL, -- the deployment ids assigned on approval, as JSON
  registration TEXT NOT NULL CHECK (registration IN ('registering', 'registered', 'refused')),
  problem      TEXT NOT NULL DEFAULT '',
  UNIQUE (member_id, position),
  UNIQUE (member_id, label)
);
CREATE INDEX member_servers_registering ON member_servers (registration) WHERE registration = 'registering';
