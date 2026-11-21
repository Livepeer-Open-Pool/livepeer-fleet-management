-- Whether fleet control said a server held for its agent's move was slow to
-- empty: once a hold, so that a server of live streams, waited for longer,
-- is seen without a word every pass.
ALTER TABLE agent_moves ADD COLUMN warned INTEGER NOT NULL DEFAULT 0;
