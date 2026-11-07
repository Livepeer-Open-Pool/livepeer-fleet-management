-- Redemptions the redemption reader delivered, one per ticket, each booked
-- in a window: the one it settled in, or the one still open when that one
-- closed. Their face values make the window's pot.
CREATE TABLE redemptions (
  ticket_id      TEXT PRIMARY KEY, -- the ticket's signature
  node_id        TEXT NOT NULL,
  face_value_wei TEXT NOT NULL, -- exact, a decimal integer
  sender         TEXT NOT NULL,
  recipient      TEXT NOT NULL,
  tx_hash        TEXT NOT NULL,
  settled_at     TEXT NOT NULL, -- fixed-width UTC
  window_start   TEXT NOT NULL  -- YYYY-MM-DD
);
CREATE INDEX redemptions_by_window ON redemptions (window_start, settled_at, ticket_id);
