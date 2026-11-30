-- name: CreateRun :one
INSERT INTO runs (app_id, person_id, computer_id, output_folder, version_id, origin, schedule_id, inputs)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: CreateMissedRun :one
INSERT INTO runs (app_id, person_id, computer_id, output_folder, version_id, origin, schedule_id, status, error_message, started_at, finished_at)
VALUES ($1, $2, $3, $4, $5, 'schedule', $6, 'missed', $7, now(), now())
RETURNING *;

-- name: StartRun :exec
UPDATE runs SET status = 'running', started_at = now(), app_version = $2
WHERE id = $1 AND status = 'waiting';

-- name: FinishRun :exec
UPDATE runs SET status = $2, exit_code = $3, error_message = $4, finished_at = now(),
    started_at = COALESCE(started_at, now())
WHERE id = $1 AND status IN ('waiting', 'running');

-- name: AddRunFile :exec
INSERT INTO run_files (run_id, rel_path, size, modified_at, change, group_index, group_label)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: GetRun :one
SELECT r.*, a.name AS app_name, a.manifest AS app_manifest, p.name AS person_name, c.name AS computer_name,
       c.can_stop AS computer_can_stop, v.number AS version_number
FROM runs r
JOIN apps a ON a.id = r.app_id
JOIN people p ON p.id = r.person_id
JOIN computers c ON c.id = r.computer_id
LEFT JOIN app_versions v ON v.id = r.version_id
WHERE r.id = $1;

-- name: ListAppRuns :many
SELECT r.id, r.status, r.origin, r.created_at, r.started_at, r.finished_at, r.person_id, p.name AS person_name,
       (SELECT count(*) FROM run_files f WHERE f.run_id = r.id) AS file_count
FROM runs r
JOIN people p ON p.id = r.person_id
WHERE r.app_id = sqlc.arg(app_id) AND (sqlc.arg(see_all)::boolean OR r.person_id = sqlc.arg(person_id))
ORDER BY r.id DESC
LIMIT 20;

-- name: ListRunFiles :many
SELECT * FROM run_files WHERE run_id = $1 ORDER BY rel_path;

-- name: GetRunFile :one
SELECT * FROM run_files WHERE id = $1 AND run_id = $2;

-- name: ListActiveRuns :many
SELECT r.id, r.app_id, a.name AS app_name, a.folder_path AS app_folder_path, r.status, r.error_message, r.output_folder, r.created_at, r.started_at, r.finished_at,
       c.name AS computer_name,
       (SELECT count(*) FROM run_files f WHERE f.run_id = r.id) AS file_count,
       (SELECT count(*) FROM run_files f WHERE f.run_id = r.id AND f.rel_path ~ '(^|/)\.apphub-console\.txt$') AS console_count,
       c.can_stop AS computer_can_stop
FROM runs r
JOIN apps a ON a.id = r.app_id
JOIN computers c ON c.id = r.computer_id
WHERE r.person_id = $1 AND r.dismissed_at IS NULL
  -- A schedule's runs show here only while live; the rest stay in the
  -- history, and a paused schedule warns on the Home (ADR 024).
  AND (r.origin <> 'schedule' OR r.status IN ('waiting', 'running'))
ORDER BY r.id DESC
LIMIT 10;

-- name: DismissRun :execrows
UPDATE runs SET dismissed_at = now()
WHERE id = $1 AND person_id = $2 AND dismissed_at IS NULL;

-- name: ListRuns :many
-- App runs and skill runs in one history, newest first (they share runs_id_seq).
-- Skill rows carry the skill id in app_id and the skill name in app_name;
-- with_skills=false leaves them out (the Home shows apps only).
SELECT u.id, u.app_id, u.app_name, u.status, u.output_folder, u.created_at, u.started_at, u.finished_at,
       u.person_id, u.person_name, u.origin, u.file_count, u.kind
FROM (
    SELECT r.id, r.app_id, a.name AS app_name, r.status, r.output_folder, r.created_at, r.started_at, r.finished_at,
           r.person_id, p.name AS person_name, r.origin,
           (SELECT count(*) FROM run_files f WHERE f.run_id = r.id) AS file_count,
           'app'::text AS kind
    FROM runs r
    JOIN apps a ON a.id = r.app_id
    JOIN people p ON p.id = r.person_id
    WHERE (r.person_id = sqlc.arg(person_id) OR r.app_id = ANY(sqlc.arg(app_ids)::bigint[]))
      AND (sqlc.arg(before)::bigint = 0 OR r.id < sqlc.arg(before)::bigint)
    UNION ALL
    SELECT sr.id, sr.skill_id AS app_id, s.name AS app_name, sr.status, sr.folder AS output_folder, sr.created_at, sr.started_at, sr.finished_at,
           sr.person_id, sp.name AS person_name, 'manual'::text AS origin,
           (SELECT count(*) FROM skill_run_files f WHERE f.skill_run_id = sr.id) AS file_count,
           'skill'::text AS kind
    FROM skill_runs sr
    JOIN skills s ON s.id = sr.skill_id
    JOIN people sp ON sp.id = sr.person_id
    WHERE sqlc.arg(with_skills)::boolean
      AND (sr.person_id = sqlc.arg(person_id) OR sr.skill_id = ANY(sqlc.arg(skill_ids)::bigint[]))
      AND (sqlc.arg(before)::bigint = 0 OR sr.id < sqlc.arg(before)::bigint)
) u
ORDER BY u.id DESC
LIMIT sqlc.arg(lim);

-- name: GetRunFolder :one
SELECT folder FROM run_folders WHERE person_id = $1 AND app_id = $2;

-- name: ListRunFolders :many
SELECT app_id, folder FROM run_folders WHERE person_id = $1;

-- name: SetRunFolder :exec
INSERT INTO run_folders (person_id, app_id, folder) VALUES ($1, $2, $3)
ON CONFLICT (person_id, app_id) DO UPDATE SET folder = EXCLUDED.folder, updated_at = now();

-- name: ClearRunFolder :exec
DELETE FROM run_folders WHERE person_id = $1 AND app_id = $2;

-- name: ListLiveRunsOnComputer :many
-- Runs waiting or open on one computer, to refuse a second app in the same folder.
SELECT r.id, r.output_folder, a.name AS app_name, (a.manifest->>'kind') = 'script' AS is_script
FROM runs r
JOIN apps a ON a.id = r.app_id
WHERE r.computer_id = $1 AND r.status IN ('waiting', 'running');
