-- The people who operate the fleet, each with a token of their own, kept as
-- its SHA-256. The owner, whose token is in fleet control's config, is not
-- among them.
CREATE TABLE operators (
  name         TEXT PRIMARY KEY,
  token_sha256 TEXT NOT NULL UNIQUE,
  created_at   TEXT NOT NULL
);
