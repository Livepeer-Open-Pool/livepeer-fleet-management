-- What each closed window pays: its batch, written in the transaction that
-- closes it, and one line per owner whose servers served in it.
CREATE TABLE batches (
  window_start    TEXT PRIMARY KEY, -- YYYY-MM-DD, a closed window
  pot_wei         TEXT NOT NULL,    -- its redemptions and the pot carried in
  carried_in_wei  TEXT NOT NULL,
  commission      TEXT NOT NULL,    -- a fraction, such as 0.15
  commission_wei  TEXT NOT NULL,
  payable_wei     TEXT NOT NULL,
  usage_usd       TEXT NOT NULL,    -- every owner's usage value together
  remainder_wei   TEXT NOT NULL,    -- what rounding left of the payable
  carried_out_wei TEXT NOT NULL     -- the pot, when there was no usage
);

CREATE TABLE batch_lines (
  window_start TEXT NOT NULL,
  owner_id     TEXT NOT NULL,
  usage_usd    TEXT NOT NULL,
  payment_wei  TEXT NOT NULL,
  paid         INTEGER NOT NULL, -- 0 for the operator's own line, which it keeps
  PRIMARY KEY (window_start, owner_id)
);
