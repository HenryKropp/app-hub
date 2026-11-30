-- Rodar skill no meu Claude (spec 2026-11-30): a skill run shares the id
-- sequence of app runs, so one history can list both newest first.
CREATE TABLE IF NOT EXISTS skill_runs (
    id              BIGINT PRIMARY KEY DEFAULT nextval('runs_id_seq'),
    skill_id        BIGINT NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
    version         INT NOT NULL,
    person_id       BIGINT NOT NULL REFERENCES people(id),
    computer_id     BIGINT NOT NULL REFERENCES computers(id),
    folder          TEXT NOT NULL,
    mode            TEXT NOT NULL CHECK (mode IN ('window')),
    status          TEXT NOT NULL DEFAULT 'waiting'
                    CHECK (status IN ('waiting', 'running', 'done', 'error', 'interrupted')),
    extra           TEXT NOT NULL DEFAULT '',
    request         TEXT NOT NULL DEFAULT '',
    final_text      TEXT NOT NULL DEFAULT '',
    text_unreadable BOOLEAN NOT NULL DEFAULT false,
    error_message   TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at      TIMESTAMPTZ,
    finished_at     TIMESTAMPTZ,
    dismissed_at    TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS skill_runs_skill_idx ON skill_runs(skill_id, id DESC);
CREATE INDEX IF NOT EXISTS skill_runs_person_idx ON skill_runs(person_id, id DESC);
CREATE INDEX IF NOT EXISTS skill_runs_computer_idx ON skill_runs(computer_id, folder) WHERE status IN ('waiting', 'running');

CREATE TABLE IF NOT EXISTS skill_run_files (
    id           BIGSERIAL PRIMARY KEY,
    skill_run_id BIGINT NOT NULL REFERENCES skill_runs(id) ON DELETE CASCADE,
    rel_path     TEXT NOT NULL,
    size         BIGINT NOT NULL,
    change       TEXT NOT NULL CHECK (change IN ('new', 'changed')),
    kept_on_pc   BOOLEAN NOT NULL DEFAULT false,
    content      BYTEA,
    deleted_at   TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS skill_run_files_run_idx ON skill_run_files(skill_run_id);

CREATE TABLE IF NOT EXISTS skill_run_folders (
    person_id  BIGINT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    skill_id   BIGINT NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
    folder     TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (person_id, skill_id)
);

ALTER TABLE agent_jobs ADD COLUMN IF NOT EXISTS skill_run_id BIGINT REFERENCES skill_runs(id) ON DELETE CASCADE;
ALTER TABLE agent_jobs DROP CONSTRAINT IF EXISTS agent_jobs_kind_check;
ALTER TABLE agent_jobs ADD CONSTRAINT agent_jobs_kind_check
    CHECK (kind IN ('run', 'choose_folder', 'send_file', 'update', 'stop', 'test', 'claude'));
