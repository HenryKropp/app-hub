-- Segurança Fase 1 (ADR 049): revisão de acessos a cada 3 meses.
-- A review lists every active person; each one gets "keep" or "remove"
-- (remove = disable, which can be undone). Finishing needs all decisions.
CREATE TABLE IF NOT EXISTS access_reviews (
    id          BIGSERIAL PRIMARY KEY,
    started_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_by  BIGINT REFERENCES people(id) ON DELETE SET NULL,
    finished_at TIMESTAMPTZ,
    finished_by BIGINT REFERENCES people(id) ON DELETE SET NULL
);
-- At most one review open at a time.
CREATE UNIQUE INDEX IF NOT EXISTS access_reviews_one_open ON access_reviews ((true)) WHERE finished_at IS NULL;
CREATE TABLE IF NOT EXISTS access_review_items (
    review_id  BIGINT NOT NULL REFERENCES access_reviews(id) ON DELETE CASCADE,
    person_id  BIGINT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    decision   TEXT NOT NULL CHECK (decision IN ('keep','remove')),
    decided_by BIGINT REFERENCES people(id) ON DELETE SET NULL,
    decided_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (review_id, person_id)
);
-- The reminder e-mail goes once per due date (claimed here, so two server
-- processes never send it twice).
CREATE TABLE IF NOT EXISTS access_review_reminders (
    due_at  TIMESTAMPTZ PRIMARY KEY,
    sent_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
