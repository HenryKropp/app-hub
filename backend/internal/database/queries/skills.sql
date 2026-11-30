-- name: CreateSkill :one
INSERT INTO skills (name, description, tags, area_id, owner_id, restricted, origin, created_by)
VALUES ($1, $2, $3, $4, $5, true, $6, $7)
RETURNING *;

-- name: GetSkill :one
SELECT * FROM skills WHERE id = $1;

-- name: GetSkillByName :one
SELECT * FROM skills WHERE lower(name) = lower(sqlc.arg(name)::text);

-- name: ListSkills :many
SELECT s.id, s.name, s.description, s.tags, s.area_id, ar.name AS area_name,
       s.owner_id, o.name AS owner_name, s.backup_id, s.restricted, s.updated_at,
       COALESCE((SELECT max(v.number) FROM skill_versions v WHERE v.skill_id = s.id), 0)::int AS current_version,
       COALESCE((SELECT v.has_script FROM skill_versions v WHERE v.skill_id = s.id ORDER BY v.number DESC LIMIT 1), false)::boolean AS has_script,
       (SELECT count(DISTINCT u.person_id) FROM skill_uses u WHERE u.skill_id = s.id AND u.created_at > now() - interval '30 days')::int AS users_30d
FROM skills s
JOIN areas ar ON ar.id = s.area_id
JOIN people o ON o.id = s.owner_id
ORDER BY s.name;

-- name: UpdateSkillName :exec
UPDATE skills SET name = $2, description = $3, updated_at = now() WHERE id = $1;

-- name: UpdateSkillFicha :exec
UPDATE skills SET tags = $2, backup_id = $3, updated_at = now() WHERE id = $1;

-- name: SetSkillArea :exec
UPDATE skills SET area_id = $2, updated_at = now() WHERE id = $1;

-- name: SetSkillRestricted :exec
UPDATE skills SET restricted = $2, updated_at = now() WHERE id = $1;

-- name: LockSkill :exec
SELECT id FROM skills WHERE id = $1 FOR UPDATE;

-- name: TouchSkill :exec
UPDATE skills SET updated_at = now() WHERE id = $1;

-- name: DeleteSkill :exec
DELETE FROM skills WHERE id = $1;

-- name: CreateSkillVersion :one
INSERT INTO skill_versions (skill_id, number, blob_sha256, size, file_count, has_script, note, restored_from, author_id, channel)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: ListSkillVersions :many
SELECT v.id, v.skill_id, v.number, v.blob_sha256, v.size, v.file_count, v.has_script, v.note,
       v.restored_from, v.author_id, p.name AS author_name, v.created_at
FROM skill_versions v
LEFT JOIN people p ON p.id = v.author_id
WHERE v.skill_id = $1
ORDER BY v.number DESC;

-- name: GetSkillVersion :one
SELECT * FROM skill_versions WHERE skill_id = $1 AND number = $2;

-- name: LatestSkillVersion :one
SELECT * FROM skill_versions WHERE skill_id = $1 ORDER BY number DESC LIMIT 1;

-- name: ClearSkillViewers :exec
DELETE FROM skill_viewers WHERE skill_id = $1;

-- name: AddSkillViewerArea :exec
INSERT INTO skill_viewers (skill_id, area_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: RemoveSkillViewerArea :exec
DELETE FROM skill_viewers WHERE skill_id = $1 AND area_id = $2;

-- name: AddSkillViewerPerson :exec
INSERT INTO skill_viewers (skill_id, person_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: ListSkillViewers :many
SELECT v.area_id, ar.name AS area_name, v.person_id, p.name AS person_name
FROM skill_viewers v
LEFT JOIN areas ar ON ar.id = v.area_id
LEFT JOIN people p ON p.id = v.person_id
WHERE v.skill_id = $1
ORDER BY ar.name, p.name;

-- name: ListViewerSkillIDs :many
SELECT DISTINCT v.skill_id FROM skill_viewers v
WHERE v.person_id = sqlc.arg(person_id)
   OR v.area_id IN (SELECT m.area_id FROM area_members m WHERE m.person_id = sqlc.arg(person_id));

-- name: ListSkillGrants :many
SELECT g.person_id, p.name AS person_name, g.permission
FROM skill_grants g JOIN people p ON p.id = g.person_id
WHERE g.skill_id = $1 ORDER BY p.name, g.permission;

-- name: ClearPersonSkillGrants :exec
DELETE FROM skill_grants WHERE skill_id = $1 AND person_id = $2;

-- name: AddSkillGrant :exec
INSERT INTO skill_grants (skill_id, person_id, permission) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING;

-- name: ListPersonSkillGrants :many
SELECT skill_id, permission FROM skill_grants WHERE person_id = $1;

-- name: InsertSkillUse :exec
INSERT INTO skill_uses (skill_id, version, person_id, channel) VALUES ($1, $2, $3, $4);

-- name: SetSkillOpenRequest :exec
UPDATE skills SET open_request_by = sqlc.narg(by_person),
       open_request_at = CASE WHEN sqlc.narg(by_person)::bigint IS NULL THEN NULL ELSE now() END
WHERE id = sqlc.arg(id);

-- name: ListSkillOpenRequests :many
SELECT s.id, s.name, s.area_id, ar.name AS area_name, p.name AS requested_by, s.open_request_at
FROM skills s
JOIN areas ar ON ar.id = s.area_id
JOIN people p ON p.id = s.open_request_by
WHERE s.open_request_by IS NOT NULL AND s.restricted
ORDER BY s.open_request_at;
