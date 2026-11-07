-- Usage records from fleet control's log, one per record id, each booked in
-- a window: the one it ended in, or the one still open when that one closed.
CREATE TABLE usage (
  record_id     TEXT PRIMARY KEY,
  seq           INTEGER NOT NULL, -- its number in fleet control's log
  kind          TEXT NOT NULL,
  relay_id      TEXT NOT NULL,
  server_id     TEXT NOT NULL,
  deployment_id TEXT NOT NULL,
  owner_id      TEXT NOT NULL,
  session_id    TEXT NOT NULL,
  started_at    TEXT NOT NULL, -- fixed-width UTC, so text order is time order
  ended_at      TEXT NOT NULL,
  duration_ms   INTEGER NOT NULL,
  requests      INTEGER NOT NULL,
  price_usd     TEXT NOT NULL,
  price_unit    TEXT NOT NULL,
  value_usd     TEXT NOT NULL,
  window_start  TEXT NOT NULL -- the window it is booked in, as YYYY-MM-DD
);
CREATE INDEX usage_by_window ON usage (window_start, ended_at, record_id);

-- How far the ledger has read each feed: the last number it booked.
CREATE TABLE feeds (
  name  TEXT PRIMARY KEY,
  after INTEGER NOT NULL
);

-- The windows that have closed.
CREATE TABLE windows (
  start     TEXT PRIMARY KEY, -- YYYY-MM-DD, a Monday
  closed_at TEXT NOT NULL
);
