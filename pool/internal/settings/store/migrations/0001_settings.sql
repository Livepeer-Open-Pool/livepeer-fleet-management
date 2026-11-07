-- The settings in force: one row, seeded from config the first time.
CREATE TABLE settings (
  id                    INTEGER PRIMARY KEY CHECK (id = 1),
  commission            TEXT NOT NULL,
  batches_need_approval INTEGER NOT NULL CHECK (batches_need_approval IN (0, 1)),
  changed_at            TEXT NOT NULL
);
