-- name: CreateSkillRun :one
INSERT INTO skill_runs (skill_id, version, person_id, computer_id, folder, mode, extra)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetSkillRun :one
SELECT r.*, s.name AS skill_name, p.name AS person_name, c.name AS computer_name
FROM skill_runs r
JOIN skills s ON s.id = r.skill_id
JOIN people p ON p.id = r.person_id
JOIN computers c ON c.id = r.computer_id
WHERE r.id = $1;

-- name: StartSkillRun :exec
UPDATE skill_runs SET status = 'running', started_at = now()
WHERE id = $1 AND status = 'waiting';

-- name: FinishSkillRun :exec
UPDATE skill_runs SET status = sqlc.arg(status), request = sqlc.arg(request), final_text = sqlc.arg(final_text),
    text_unreadable = sqlc.arg(text_unreadable), error_message = sqlc.arg(error_message),
    kept_on_pc_more = sqlc.arg(kept_on_pc_more), finished_at = now(),
    started_at = COALESCE(started_at, now())
WHERE id = sqlc.arg(id) AND status IN ('waiting', 'running');

-- name: AddSkillRunFile :one
INSERT INTO skill_run_files (skill_run_id, rel_path, size, change, kept_on_pc, content)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id;

-- name: ListSkillRunFiles :many
SELECT id, skill_run_id, rel_path, size, change, kept_on_pc, deleted_at
FROM skill_run_files WHERE skill_run_id = $1 ORDER BY rel_path;

-- name: GetSkillRunFileContent :one
SELECT id, skill_run_id, rel_path, size, content, deleted_at
FROM skill_run_files WHERE id = $1 AND skill_run_id = $2;

-- name: ListSkillRuns :many
SELECT r.id, r.status, r.version, r.folder, r.created_at, r.started_at, r.finished_at, r.person_id, p.name AS person_name,
       (SELECT count(*) FROM skill_run_files f WHERE f.skill_run_id = r.id) AS file_count
FROM skill_runs r
JOIN people p ON p.id = r.person_id
WHERE r.skill_id = sqlc.arg(skill_id)
  AND (sqlc.arg(see_all)::boolean OR r.person_id = sqlc.arg(person_id))
  AND (sqlc.arg(before)::bigint = 0 OR r.id < sqlc.arg(before)::bigint)
ORDER BY r.id DESC
LIMIT sqlc.arg(lim);

-- name: GetSkillRunFolder :one
SELECT folder FROM skill_run_folders WHERE person_id = $1 AND skill_id = $2;

-- name: SetSkillRunFolder :exec
INSERT INTO skill_run_folders (person_id, skill_id, folder) VALUES ($1, $2, $3)
ON CONFLICT (person_id, skill_id) DO UPDATE SET folder = EXCLUDED.folder, updated_at = now();

-- name: ListLiveSkillRunFolders :many
SELECT r.folder, s.name AS skill_name FROM skill_runs r
JOIN skills s ON s.id = r.skill_id
WHERE r.computer_id = $1 AND r.status IN ('waiting', 'running');

-- name: ExpireStaleSkillRuns :exec
UPDATE skill_runs SET status = 'interrupted', finished_at = now(),
    error_message = 'O computador não abriu o Claude a tempo. Confira se ele está ligado e tente de novo.'
WHERE status = 'waiting' AND id IN (
    SELECT j.skill_run_id FROM agent_jobs j
    WHERE j.skill_run_id IS NOT NULL AND j.kind = 'claude' AND (
        (j.status = 'pending' AND j.created_at <= now() - interval '2 minutes')
        -- claimed but the agent never said "started" (connection lost)
        OR (j.status = 'taken' AND j.taken_at <= now() - interval '1 minute')
    )
);

-- name: InterruptTakenSkillRuns :exec
UPDATE skill_runs SET status = 'interrupted', finished_at = now(),
    error_message = 'O Agente reiniciou com o Claude aberto (o computador pode ter sido desligado).'
WHERE status IN ('waiting', 'running') AND id IN (
    SELECT j.skill_run_id FROM agent_jobs j
    WHERE j.computer_id = $1 AND j.status = 'taken' AND j.skill_run_id IS NOT NULL
);

-- name: ClearOldSkillRunFiles :execrows
-- Files kept in the Hub are dropped after the cutoff; the row stays for the history.
UPDATE skill_run_files SET content = NULL, deleted_at = now()
WHERE deleted_at IS NULL AND content IS NOT NULL
  AND skill_run_id IN (SELECT id FROM skill_runs WHERE created_at < sqlc.arg(cutoff)::timestamptz);

-- name: CreateClaudeJob :one
INSERT INTO agent_jobs (computer_id, skill_run_id, kind, payload)
VALUES ($1, $2, 'claude', $3)
RETURNING *;

-- name: SetSkillRunFileChange :exec
UPDATE skill_run_files SET change = sqlc.arg(change)
WHERE skill_run_id = sqlc.arg(skill_run_id) AND rel_path = sqlc.arg(rel_path) AND NOT kept_on_pc;
