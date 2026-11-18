-- The image a server's fleet agent runs, as its relay last reported it;
-- empty when the agent does not say.
ALTER TABLE server_status ADD COLUMN agent_image TEXT NOT NULL DEFAULT '';
