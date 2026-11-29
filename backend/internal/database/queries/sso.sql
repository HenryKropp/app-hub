-- name: GetSSODomain :one
SELECT * FROM sso_domains WHERE domain = $1;

-- name: ListSSODomains :many
SELECT * FROM sso_domains ORDER BY domain;

-- name: SetSSODomainRequired :execrows
UPDATE sso_domains SET required = sqlc.arg(required) WHERE domain = sqlc.arg(domain);

-- name: DeleteSSODomain :execrows
DELETE FROM sso_domains WHERE domain = $1;

-- name: DropRequiredPasswordSessions :execrows
-- When a domain becomes required, every session of people with an e-mail
-- in it that did not come from Microsoft/Google ends (password, code,
-- invitation, reset...), except for those who manage people.
DELETE FROM sessions s
USING people p JOIN roles r ON r.id = p.role_id
WHERE s.person_id = p.id AND s.method NOT IN ('microsoft', 'google')
  AND right(lower(p.email), length(sqlc.arg(domain)::text) + 1) = '@' || sqlc.arg(domain)::text
  AND NOT ('manage_people' = ANY(r.permissions));

-- name: CreateSSORequest :exec
INSERT INTO sso_requests (state, provider, nonce, verifier, purpose, company, domain, person_id, invite_token, volta, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);

-- name: UseSSORequest :one
-- Takes a pending sign-in once: a used or expired state answers no rows.
UPDATE sso_requests SET used_at = now()
WHERE state = $1 AND used_at IS NULL AND expires_at > now()
RETURNING *;

-- name: UpsertSSODomain :exec
INSERT INTO sso_domains (domain, provider, tenant_id, linked_by)
VALUES ($1, $2, $3, $4)
ON CONFLICT (domain) DO UPDATE SET provider = EXCLUDED.provider, tenant_id = EXCLUDED.tenant_id,
    linked_by = EXCLUDED.linked_by, linked_at = now();

-- name: GetPersonByEmailFold :one
SELECT * FROM people WHERE lower(email) = lower(sqlc.arg(email)::text) ORDER BY id LIMIT 1;

-- name: BindPersonSSOSubject :execrows
UPDATE people SET sso_subject = sqlc.arg(subject)::text WHERE id = sqlc.arg(id) AND sso_subject IS NULL;

-- name: ReleasePersonSSOSubject :execrows
UPDATE people SET sso_subject = NULL WHERE id = $1;
