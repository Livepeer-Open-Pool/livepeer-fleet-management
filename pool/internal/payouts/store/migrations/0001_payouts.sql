-- Each closed week's payout, made from its batch.
CREATE TABLE payouts (
  window_start TEXT PRIMARY KEY, -- the Monday, as 2026-11-02
  status       TEXT NOT NULL CHECK (status IN ('waiting', 'approved', 'empty')),
  payable_wei  TEXT NOT NULL,
  created_at   TEXT NOT NULL,
  approved_at  TEXT,
  approved_by  TEXT NOT NULL DEFAULT ''
);

-- One line per owner the batch pays, never left without a state.
CREATE TABLE payout_lines (
  window_start    TEXT NOT NULL REFERENCES payouts (window_start),
  owner_id        TEXT NOT NULL,
  member_id       TEXT NOT NULL,
  display_name    TEXT NOT NULL,
  address         TEXT NOT NULL,
  amount_wei      TEXT NOT NULL,
  state           TEXT NOT NULL CHECK (state IN ('included', 'excluded')),
  reason          TEXT NOT NULL DEFAULT '',
  set_by_operator INTEGER NOT NULL DEFAULT 0 CHECK (set_by_operator IN (0, 1)),
  PRIMARY KEY (window_start, owner_id)
);
