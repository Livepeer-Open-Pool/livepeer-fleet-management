-- Retiring servers, and where relays last saw each server.
ALTER TABLE servers ADD COLUMN retiring_revision INTEGER NOT NULL DEFAULT 0; -- the revision that began its retirement; 0 when it is not retiring
ALTER TABLE servers ADD COLUMN retiring_at TEXT NOT NULL DEFAULT '';         -- when, by fleet control's clock

CREATE TABLE server_status (
  server_id TEXT PRIMARY KEY REFERENCES servers (id) ON DELETE CASCADE,
  relay_id  TEXT NOT NULL,
  sessions  INTEGER NOT NULL,
  revision  INTEGER NOT NULL, -- the revision the relay served when it reported
  seen_at   TEXT NOT NULL     -- by fleet control's clock
);
CREATE INDEX server_status_by_relay ON server_status (relay_id);
