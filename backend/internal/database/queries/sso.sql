-- name: GetSSODomain :one
SELECT * FROM sso_domains WHERE domain = $1;

-- name: ListSSODomains :many
SELECT * FROM sso_domains ORDER BY domain;

-- name: SetSSODomainRequired :execrows
UPDATE sso_domains SET required = sqlc.arg(required) WHERE domain = sqlc.arg(domain);

-- name: DeleteSSODomain :execrows
DELETE FROM sso_domains WHERE domain = $1;

-- name: DropRequiredPasswordSessions :execrows
-- When a domain becomes required, password sessions of people with an
-- e-mail in it end, except for those who manage people.
DELETE FROM sessions s
USING people p JOIN roles r ON r.id = p.role_id
WHERE s.person_id = p.id AND s.method = 'password'
  AND right(lower(p.email), length(sqlc.arg(domain)::text) + 1) = '@' || sqlc.arg(domain)::text
  AND NOT ('manage_people' = ANY(r.permissions));

-- name: CreateSSORequest :exec
INSERT INTO sso_requests (state, provider, nonce, verifier, purpose, company, domain, person_id, invite_token, volta, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);
