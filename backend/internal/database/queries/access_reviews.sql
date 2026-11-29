-- name: AccessReviewBase :one
-- The review is due 90 days after the last finished one, or after the
-- company was created (its first person) when none was finished yet.
SELECT (SELECT max(finished_at) FROM access_reviews WHERE finished_at IS NOT NULL)::timestamptz AS last_finished_at,
       (SELECT min(created_at) FROM people)::timestamptz AS company_created_at;

-- name: GetOpenAccessReview :one
SELECT * FROM access_reviews WHERE finished_at IS NULL;

-- name: GetAccessReview :one
SELECT * FROM access_reviews WHERE id = $1;

-- name: StartAccessReview :one
INSERT INTO access_reviews (started_by) VALUES ($1)
ON CONFLICT DO NOTHING
RETURNING *;

-- name: AccessReviewPeople :many
-- Active people, plus anyone already decided in this review (a removed
-- person stays on the list with her decision).
SELECT p.id, p.name, p.email, r.name AS role_name, p.sso_subject, p.last_login_at,
       i.decision, i.decided_at, d.name AS decided_by_name
FROM people p
JOIN roles r ON r.id = p.role_id
LEFT JOIN access_review_items i ON i.person_id = p.id AND i.review_id = sqlc.arg(review_id)
LEFT JOIN people d ON d.id = i.decided_by
WHERE p.disabled_at IS NULL OR i.person_id IS NOT NULL
ORDER BY p.name, p.id;

-- name: GetAccessReviewDecision :one
SELECT decision FROM access_review_items WHERE review_id = $1 AND person_id = $2;

-- name: SetAccessReviewDecision :exec
INSERT INTO access_review_items (review_id, person_id, decision, decided_by)
VALUES ($1, $2, $3, $4)
ON CONFLICT (review_id, person_id) DO UPDATE
SET decision = EXCLUDED.decision, decided_by = EXCLUDED.decided_by, decided_at = now();

-- name: CountUndecidedPeople :one
SELECT count(*) FROM people p
WHERE p.disabled_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM access_review_items i WHERE i.review_id = $1 AND i.person_id = p.id);

-- name: FinishAccessReview :execrows
UPDATE access_reviews SET finished_at = now(), finished_by = $2
WHERE id = $1 AND finished_at IS NULL;

-- name: ClaimAccessReviewReminder :execrows
INSERT INTO access_review_reminders (due_at) VALUES ($1) ON CONFLICT DO NOTHING;

-- name: ListActivePeopleManagers :many
-- Active people who may manage people (they receive the review reminder).
SELECT p.* FROM people p JOIN roles r ON r.id = p.role_id
WHERE p.disabled_at IS NULL AND 'manage_people' = ANY(r.permissions)
ORDER BY p.id;
