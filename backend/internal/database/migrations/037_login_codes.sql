-- Segurança Fase 1 (ADR 050): a 6-digit code by e-mail after the password,
-- asked once per browser. Only hashes are stored.
CREATE TABLE IF NOT EXISTS login_challenges (
    id          TEXT PRIMARY KEY, -- sha256 of the challenge handed to the browser
    person_id   BIGINT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    code_hash   TEXT NOT NULL,
    wrong_tries INT NOT NULL DEFAULT 0,
    sends       INT NOT NULL DEFAULT 1,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS login_challenges_person ON login_challenges(person_id, created_at);

CREATE TABLE IF NOT EXISTS trusted_browsers (
    token        TEXT PRIMARY KEY, -- sha256 of the hub_trusted cookie
    person_id    BIGINT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    user_agent   TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS trusted_browsers_person ON trusted_browsers(person_id);
