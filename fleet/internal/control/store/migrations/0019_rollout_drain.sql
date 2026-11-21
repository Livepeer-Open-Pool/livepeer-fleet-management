-- What a rollout keeps of an instance it held that was slow to empty:
-- whether it said so, as it does once a hold, and when it last put the
-- instance back on the spec it runs for not emptying in time, so that it is
-- not held again at once. Empty when it never did.
ALTER TABLE assignments ADD COLUMN drain_warned INTEGER NOT NULL DEFAULT 0;
ALTER TABLE assignments ADD COLUMN rollout_gave_up_at TEXT NOT NULL DEFAULT '';
