-- The servers whose fleet agents fleet control is moving to a new image: held
-- out of rotation since the revision named, and, once idle, offered the
-- image in their signed desired state. A move given up on is kept, with
-- when, so that it is not tried again at once.
CREATE TABLE agent_moves (
  server_id  TEXT PRIMARY KEY REFERENCES servers (id) ON DELETE CASCADE,
  image      TEXT NOT NULL,              -- the image the agent is to run
  since      TEXT NOT NULL,              -- when it was held out; then when it was offered; then when it was released
  revision   INTEGER NOT NULL,           -- the revision that held its instances out
  offered    INTEGER NOT NULL DEFAULT 0, -- whether its desired state names the image
  released   INTEGER NOT NULL DEFAULT 0, -- whether its agent came back, and its instances were let go to be tested
  gave_up_at TEXT NOT NULL DEFAULT ''    -- when fleet control stopped waiting for it; empty while it moves
);
