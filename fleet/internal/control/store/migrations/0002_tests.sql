-- Each deployment's test, as JSON in the form fleet/internal/apptest/types
-- keeps it. A test goes with its deployment.
CREATE TABLE deployment_tests (
  deployment_id TEXT PRIMARY KEY REFERENCES deployments (id) ON DELETE CASCADE,
  test          TEXT NOT NULL
);
