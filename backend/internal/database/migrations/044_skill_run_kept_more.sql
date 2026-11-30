-- Revisão final (I3): a skill run lists at most 1000 files left on the PC;
-- this counts the rest.
ALTER TABLE skill_runs ADD COLUMN IF NOT EXISTS kept_on_pc_more INT NOT NULL DEFAULT 0;
