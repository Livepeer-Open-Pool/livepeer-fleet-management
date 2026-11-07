-- The most sessions an instance takes, as the operator capped it; 0 for its
-- deployment's capacity.
ALTER TABLE assignments ADD COLUMN capacity INTEGER NOT NULL DEFAULT 0;
