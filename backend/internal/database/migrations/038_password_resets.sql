-- Segurança Fase 1 (ADR 049): "Esqueci minha senha". A link valid for 30
-- minutes, used once. Only the hash of the token is stored.
CREATE TABLE IF NOT EXISTS password_resets (
    token      TEXT PRIMARY KEY, -- sha256 of the token in the link
    person_id  BIGINT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS password_resets_person ON password_resets(person_id, created_at);
