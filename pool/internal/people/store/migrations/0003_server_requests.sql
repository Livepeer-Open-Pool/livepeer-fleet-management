-- Members asking to add a server, and the operator's decision on each.
CREATE TABLE server_requests (
  id         TEXT PRIMARY KEY,
  member_id  TEXT NOT NULL REFERENCES members (id),
  label      TEXT NOT NULL,
  gpus       TEXT NOT NULL, -- as JSON
  status     TEXT NOT NULL CHECK (status IN ('pending', 'approved', 'declined')),
  reason     TEXT NOT NULL DEFAULT '',
  server_id  TEXT REFERENCES member_servers (id), -- once approved
  created_at TEXT NOT NULL,
  decided_at TEXT
);
-- One request waiting per label of a member's, whatever the service checked first.
CREATE UNIQUE INDEX one_pending_request_per_label ON server_requests (member_id, label) WHERE status = 'pending';
CREATE INDEX server_requests_by_member ON server_requests (member_id, created_at);
