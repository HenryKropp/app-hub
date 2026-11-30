-- Skills do Claude guardadas no Ziv (ADR 052). Same owner/area/access model
-- as artifacts, without approval: a new skill is restricted to its own area
-- and only the area leader (or manage_areas) opens it wider.

CREATE TABLE IF NOT EXISTS skills (
    id              BIGSERIAL PRIMARY KEY,
    name            TEXT NOT NULL,
    description     TEXT NOT NULL DEFAULT '',
    tags            TEXT[] NOT NULL DEFAULT '{}',
    area_id         BIGINT NOT NULL REFERENCES areas(id),
    owner_id        BIGINT NOT NULL REFERENCES people(id),
    backup_id       BIGINT REFERENCES people(id),
    restricted      BOOLEAN NOT NULL DEFAULT true,
    origin          TEXT NOT NULL DEFAULT 'manual' CHECK (origin IN ('manual', 'mcp')),
    open_request_by BIGINT REFERENCES people(id),
    open_request_at TIMESTAMPTZ,
    created_by      BIGINT NOT NULL REFERENCES people(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS skills_name_idx ON skills (lower(name));
CREATE INDEX IF NOT EXISTS skills_area_idx ON skills(area_id);

CREATE TABLE IF NOT EXISTS skill_versions (
    id            BIGSERIAL PRIMARY KEY,
    skill_id      BIGINT NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
    number        INT NOT NULL,
    blob_sha256   TEXT NOT NULL REFERENCES code_blobs(sha256),
    size          BIGINT NOT NULL DEFAULT 0,
    file_count    INT NOT NULL DEFAULT 0,
    has_script    BOOLEAN NOT NULL DEFAULT false,
    note          TEXT NOT NULL DEFAULT '',
    restored_from INT,
    author_id     BIGINT REFERENCES people(id),
    channel       TEXT NOT NULL DEFAULT 'manual',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (skill_id, number)
);

CREATE TABLE IF NOT EXISTS skill_viewers (
    id        BIGSERIAL PRIMARY KEY,
    skill_id  BIGINT NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
    area_id   BIGINT REFERENCES areas(id) ON DELETE CASCADE,
    person_id BIGINT REFERENCES people(id) ON DELETE CASCADE,
    CHECK ((area_id IS NULL) <> (person_id IS NULL))
);
CREATE UNIQUE INDEX IF NOT EXISTS skill_viewers_area_idx ON skill_viewers(skill_id, area_id) WHERE area_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS skill_viewers_person_idx ON skill_viewers(skill_id, person_id) WHERE person_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS skill_grants (
    skill_id   BIGINT NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
    person_id  BIGINT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    permission TEXT NOT NULL CHECK (permission IN ('edit', 'restore')),
    PRIMARY KEY (skill_id, person_id, permission)
);

CREATE TABLE IF NOT EXISTS skill_uses (
    id         BIGSERIAL PRIMARY KEY,
    skill_id   BIGINT NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
    version    INT NOT NULL,
    person_id  BIGINT NOT NULL REFERENCES people(id),
    channel    TEXT NOT NULL DEFAULT 'mcp',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS skill_uses_skill_idx ON skill_uses(skill_id, created_at DESC);
