-- name: CountRecentPasswordResets :one
SELECT count(*) FROM password_resets WHERE person_id = $1 AND created_at > now() - interval '1 hour';

-- name: CreatePasswordReset :exec
INSERT INTO password_resets (token, person_id, expires_at) VALUES ($1, $2, $3);

-- name: UsePasswordReset :one
-- Marks the link used and answers whose it was; a used or expired link matches nothing.
UPDATE password_resets SET used_at = now()
WHERE token = $1 AND used_at IS NULL AND expires_at > now()
RETURNING person_id;

-- name: CancelPersonPasswordResets :exec
UPDATE password_resets SET used_at = now() WHERE person_id = $1 AND used_at IS NULL;

-- name: SetPersonPassword :exec
UPDATE people SET password_hash = sqlc.arg(password_hash) WHERE id = sqlc.arg(id);
