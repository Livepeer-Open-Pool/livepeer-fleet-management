-- Deployments, servers and their assignments, and the revision relays follow.
CREATE TABLE deployments (
  id          TEXT PRIMARY KEY,
  capability  TEXT NOT NULL,
  image       TEXT NOT NULL,
  port        INTEGER NOT NULL,
  mode        TEXT NOT NULL,
  capacity    INTEGER NOT NULL,
  price_usd   TEXT NOT NULL,   -- a decimal string, never a float
  price_unit  TEXT NOT NULL,
  events_path TEXT NOT NULL
);

CREATE TABLE servers (
  id                TEXT PRIMARY KEY,
  credential_sha256 TEXT NOT NULL UNIQUE, -- the credential itself is never stored
  rotation          TEXT NOT NULL,
  created_at        TEXT NOT NULL         -- RFC 3339, UTC
);

CREATE TABLE assignments (
  server_id     TEXT NOT NULL REFERENCES servers (id) ON DELETE CASCADE,
  deployment_id TEXT NOT NULL REFERENCES deployments (id),
  PRIMARY KEY (server_id, deployment_id)
);

-- One row: raised by every change, so a relay can ask whether anything changed.
CREATE TABLE revision (
  id     INTEGER PRIMARY KEY CHECK (id = 1),
  number INTEGER NOT NULL
);
INSERT INTO revision (id, number) VALUES (1, 0);
