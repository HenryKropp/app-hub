-- name: CountRecentLoginChallenges :one
SELECT count(*) FROM login_challenges WHERE person_id = $1 AND created_at > now() - interval '15 minutes';

-- name: CreateLoginChallenge :exec
INSERT INTO login_challenges (id, person_id, code_hash, expires_at) VALUES ($1, $2, $3, $4);

-- name: ReserveLoginCodeTry :one
-- A wrong try is counted before comparing, so parallel guesses cannot pass 5.
UPDATE login_challenges SET wrong_tries = wrong_tries + 1
WHERE id = $1 AND used_at IS NULL AND expires_at > now() AND wrong_tries < 5
RETURNING code_hash, person_id;

-- name: UseLoginChallenge :execrows
UPDATE login_challenges SET used_at = now(), wrong_tries = wrong_tries - 1
WHERE id = $1 AND used_at IS NULL;

-- name: ResendLoginChallenge :one
UPDATE login_challenges SET code_hash = sqlc.arg(code_hash), expires_at = sqlc.arg(expires_at), sends = sends + 1
WHERE id = sqlc.arg(id) AND used_at IS NULL AND wrong_tries < 5 AND sends < 6
RETURNING person_id;

-- name: CreateTrustedBrowser :exec
INSERT INTO trusted_browsers (token, person_id, user_agent) VALUES ($1, $2, $3);

-- name: TouchTrustedBrowser :execrows
UPDATE trusted_browsers SET last_used_at = now() WHERE token = $1 AND person_id = $2;

-- name: DeletePersonTrustedBrowsers :exec
DELETE FROM trusted_browsers WHERE person_id = $1;

-- name: DeletePersonTrustedBrowsersExcept :exec
DELETE FROM trusted_browsers WHERE person_id = sqlc.arg(person_id)
  AND token <> encode(sha256(convert_to(sqlc.arg(keep_token)::text,'UTF8')),'hex');
