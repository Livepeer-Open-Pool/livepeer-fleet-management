-- The terms of service, one row per published version of each scope.
CREATE TABLE terms (
  scope        TEXT NOT NULL CHECK (scope IN ('global', 'regional')),
  version      INTEGER NOT NULL CHECK (version >= 1),
  body         TEXT NOT NULL,
  hash         TEXT NOT NULL,
  published_at TEXT NOT NULL,
  PRIMARY KEY (scope, version)
);
