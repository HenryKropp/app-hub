-- Segurança Fase 1 (ADR 049): entrar com Microsoft ou Google.
-- sso_domains: the e-mail domains this company linked (first company to
-- link a domain keeps it; the portal checks the other companies).
CREATE TABLE IF NOT EXISTS sso_domains (
    domain    TEXT PRIMARY KEY,
    provider  TEXT NOT NULL CHECK (provider IN ('microsoft','google')),
    tenant_id TEXT NOT NULL DEFAULT '', -- Microsoft tid
    required  BOOLEAN NOT NULL DEFAULT FALSE,
    linked_by BIGINT REFERENCES people(id) ON DELETE SET NULL,
    linked_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- sso_requests: sign-ins in progress (10 minutes). Only used in the
-- principal schema, where the callback lands.
CREATE TABLE IF NOT EXISTS sso_requests (
    state        TEXT PRIMARY KEY, -- sha256 of the state sent to the provider
    provider     TEXT NOT NULL,
    nonce        TEXT NOT NULL,
    verifier     TEXT NOT NULL,
    purpose      TEXT NOT NULL CHECK (purpose IN ('login','link','invite')),
    company      TEXT NOT NULL DEFAULT '',
    domain       TEXT NOT NULL DEFAULT '',
    person_id    BIGINT,
    invite_token TEXT NOT NULL DEFAULT '',
    volta        TEXT NOT NULL DEFAULT '',
    expires_at   TIMESTAMPTZ NOT NULL,
    used_at      TIMESTAMPTZ
);
ALTER TABLE people ADD COLUMN IF NOT EXISTS sso_subject TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS people_sso_subject ON people(sso_subject) WHERE sso_subject IS NOT NULL;
ALTER TABLE membership_invitations ADD COLUMN IF NOT EXISTS area_ids BIGINT[] NOT NULL DEFAULT '{}';
-- Provider name when the e-mail was proven by Microsoft/Google.
ALTER TABLE membership_requests ADD COLUMN IF NOT EXISTS via_sso TEXT NOT NULL DEFAULT '';
