-- Every change an operator made through the Control API: who, when, what and
-- to what. Written in the transaction that makes the change.
CREATE TABLE audit_log (
  seq     INTEGER PRIMARY KEY AUTOINCREMENT,
  at      TEXT NOT NULL,
  actor   TEXT NOT NULL CHECK (actor <> ''),
  action  TEXT NOT NULL CHECK (action <> ''),
  subject TEXT NOT NULL,
  detail  TEXT NOT NULL
);
