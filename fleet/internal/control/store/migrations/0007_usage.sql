-- Whose server it is, which usage records carry; and the usage log, which
-- readers follow by number.
ALTER TABLE servers ADD COLUMN owner_id TEXT NOT NULL DEFAULT 'operator';

CREATE TABLE usage_log (
  seq         INTEGER PRIMARY KEY AUTOINCREMENT, -- numbers only grow, so readers resume after the last
  record_id   TEXT NOT NULL UNIQUE,              -- a record delivered twice is kept once
  record      TEXT NOT NULL,                     -- JSON, as the relay wrote it
  received_at TEXT NOT NULL                      -- by fleet control's clock
);
