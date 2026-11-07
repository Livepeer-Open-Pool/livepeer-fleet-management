-- Files tests upload, as the operator uploaded them, named by their content.
-- The samples fleet control comes with are not kept here.
CREATE TABLE test_files (
  id           TEXT PRIMARY KEY CHECK (id GLOB 'sha256:*'),
  name         TEXT NOT NULL,
  content_type TEXT NOT NULL,
  size         INTEGER NOT NULL CHECK (size > 0),
  data         BLOB NOT NULL,
  created_at   TEXT NOT NULL
);
