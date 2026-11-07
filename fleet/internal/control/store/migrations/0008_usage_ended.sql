-- When each record ended, fixed width in UTC so that text order is time
-- order: summaries read the records that ended within a range.
ALTER TABLE usage_log ADD COLUMN ended_at TEXT NOT NULL DEFAULT '';
UPDATE usage_log SET ended_at = strftime('%Y-%m-%dT%H:%M:%fZ', json_extract(record, '$.ended_at'));
CREATE INDEX usage_log_by_end ON usage_log (ended_at);
