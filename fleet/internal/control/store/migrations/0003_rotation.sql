-- Rotation belongs to each instance, a server's assignment to a deployment,
-- rather than to the server; and the tests relays report.
ALTER TABLE assignments ADD COLUMN rotation TEXT NOT NULL DEFAULT 'probation';
ALTER TABLE assignments ADD COLUMN hold INTEGER NOT NULL DEFAULT 0;
ALTER TABLE assignments ADD COLUMN reason TEXT NOT NULL DEFAULT '';
ALTER TABLE assignments ADD COLUMN failures INTEGER NOT NULL DEFAULT 0;
ALTER TABLE assignments ADD COLUMN passes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE servers DROP COLUMN rotation;

CREATE TABLE test_results (
  id            TEXT PRIMARY KEY, -- the relay's, so a result reported twice is kept once
  server_id     TEXT NOT NULL REFERENCES servers (id) ON DELETE CASCADE,
  deployment_id TEXT NOT NULL,
  at            TEXT NOT NULL,    -- when the relay sent the test, by its clock; RFC 3339
  ok            INTEGER NOT NULL,
  latency_ms    INTEGER NOT NULL,
  detail        TEXT NOT NULL,
  received_at   TEXT NOT NULL     -- by fleet control's clock, which prunes by it
);
CREATE INDEX test_results_by_server ON test_results (server_id);
CREATE INDEX test_results_by_received ON test_results (received_at);
