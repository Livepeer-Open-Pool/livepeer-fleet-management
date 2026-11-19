-- When a relay last reported a server that none has now. A server a relay
-- still lists has it in its status; this keeps it once the relay lists the
-- server no longer, so a rollout can tell a server on its way back from one
-- that is gone. Empty until a relay drops the server.
ALTER TABLE servers ADD COLUMN last_seen_at TEXT NOT NULL DEFAULT '';
