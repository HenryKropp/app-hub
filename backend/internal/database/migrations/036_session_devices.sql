-- Segurança Fase 1 (ADR 049): each session knows its browser, address and how
-- the person signed in, so people can see and end their connected devices.
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS id BIGSERIAL NOT NULL UNIQUE;
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS ip TEXT NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS user_agent TEXT NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS method TEXT NOT NULL DEFAULT 'password';
ALTER TABLE people ADD COLUMN IF NOT EXISTS last_login_at TIMESTAMPTZ;
