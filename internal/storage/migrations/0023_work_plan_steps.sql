-- A work plan can split its work into several sessions, one per result.
ALTER TABLE work_plans ADD COLUMN steps TEXT NOT NULL DEFAULT '[]';
