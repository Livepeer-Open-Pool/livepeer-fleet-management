-- Payouts gain a paid status, when they were paid, and what holds them up.
-- SQLite cannot change a CHECK, so the table is made again.
CREATE TABLE payouts_new (
  window_start TEXT PRIMARY KEY,
  status       TEXT NOT NULL CHECK (status IN ('waiting', 'approved', 'paid', 'empty')),
  payable_wei  TEXT NOT NULL,
  created_at   TEXT NOT NULL,
  approved_at  TEXT,
  approved_by  TEXT NOT NULL DEFAULT '',
  paid_at      TEXT,
  problem      TEXT NOT NULL DEFAULT ''
);
INSERT INTO payouts_new (window_start, status, payable_wei, created_at, approved_at, approved_by)
  SELECT window_start, status, payable_wei, created_at, approved_at, approved_by FROM payouts;
DROP TABLE payouts;
ALTER TABLE payouts_new RENAME TO payouts;

-- Each included line of an approved payout, as the payout wallet pays it.
CREATE TABLE payments (
  window_start TEXT NOT NULL,
  owner_id     TEXT NOT NULL,
  state        TEXT NOT NULL CHECK (state IN ('to_pay', 'sending', 'paid', 'failed')),
  nonce        INTEGER UNIQUE, -- the wallet's nonce, once signed: no two payments share one
  tx_hash      TEXT NOT NULL DEFAULT '', -- the transaction that paid it
  problem      TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (window_start, owner_id),
  FOREIGN KEY (window_start, owner_id) REFERENCES payout_lines (window_start, owner_id)
);

-- Every transaction signed for a payment, kept before it is broadcast. They
-- share the payment's nonce, so at most one of them can be mined.
CREATE TABLE payment_txs (
  hash          TEXT PRIMARY KEY,
  window_start  TEXT NOT NULL,
  owner_id      TEXT NOT NULL,
  raw           TEXT NOT NULL, -- the signed transaction, as hex
  gas_price_wei TEXT NOT NULL,
  signed_at     TEXT NOT NULL,
  FOREIGN KEY (window_start, owner_id) REFERENCES payments (window_start, owner_id)
);
CREATE INDEX payment_txs_by_payment ON payment_txs (window_start, owner_id, signed_at);
