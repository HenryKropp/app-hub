-- Apps acessando fora: trava, sites proibidos, liberados e uso.

-- name: GetEgressSettings :one
SELECT egress_block, egress_test_new_sites FROM security_settings WHERE id;

-- name: SetEgressSettings :exec
UPDATE security_settings
SET egress_block = sqlc.arg(egress_block), egress_test_new_sites = sqlc.arg(egress_test_new_sites)
WHERE id;

-- name: ListForbiddenSites :many
SELECT host, note, added_by, added_at FROM forbidden_sites ORDER BY host;

-- name: AddForbiddenSite :exec
INSERT INTO forbidden_sites (host, note, added_by)
VALUES (sqlc.arg(host), sqlc.arg(note), sqlc.narg(added_by))
ON CONFLICT (host) DO UPDATE SET note = EXCLUDED.note;

-- name: RemoveForbiddenSite :execrows
DELETE FROM forbidden_sites WHERE host = sqlc.arg(host);

-- name: GetAppAllowedSites :one
SELECT COALESCE((SELECT external_domains FROM app_security WHERE app_id = sqlc.arg(app_id)), '{}')::TEXT[] AS hosts;

-- name: AddAppAllowedSites :exec
INSERT INTO app_security (app_id, external_domains)
VALUES (sqlc.arg(app_id), sqlc.arg(hosts)::TEXT[])
ON CONFLICT (app_id) DO UPDATE SET external_domains =
    ARRAY(SELECT DISTINCT unnest(app_security.external_domains || EXCLUDED.external_domains) ORDER BY 1);

-- name: UpsertSiteUse :exec
INSERT INTO app_site_use (app_id, host, port, origin, day, decision, connections, bytes_out, bytes_in, first_at, last_at, run_id)
VALUES (sqlc.arg(app_id), sqlc.arg(host), sqlc.arg(port), sqlc.arg(origin), sqlc.arg(day), sqlc.arg(decision),
        sqlc.arg(connections), sqlc.arg(bytes_out), sqlc.arg(bytes_in), sqlc.arg(first_at), sqlc.arg(last_at), sqlc.narg(run_id))
ON CONFLICT (app_id, host, port, origin, day, decision) DO UPDATE SET
    connections = app_site_use.connections + EXCLUDED.connections,
    bytes_out = app_site_use.bytes_out + EXCLUDED.bytes_out,
    bytes_in = app_site_use.bytes_in + EXCLUDED.bytes_in,
    first_at = LEAST(app_site_use.first_at, EXCLUDED.first_at),
    last_at = GREATEST(app_site_use.last_at, EXCLUDED.last_at),
    run_id = COALESCE(EXCLUDED.run_id, app_site_use.run_id);

-- name: ListAppSiteUse :many
SELECT host, port, origin, decision,
       SUM(connections)::BIGINT AS connections, SUM(bytes_out)::BIGINT AS bytes_out, SUM(bytes_in)::BIGINT AS bytes_in,
       MIN(first_at)::TIMESTAMPTZ AS first_at, MAX(last_at)::TIMESTAMPTZ AS last_at
FROM app_site_use
WHERE app_id = sqlc.arg(app_id) AND day >= sqlc.arg(since)
GROUP BY host, port, origin, decision
ORDER BY MAX(last_at) DESC;

-- name: ListUndecidedSiteUse :many
-- Sites que algum app tentou e não estão liberados para ele nem proibidos.
SELECT u.app_id, a.name AS app_name, u.host,
       SUM(u.connections)::BIGINT AS connections, SUM(u.bytes_out)::BIGINT AS bytes_out, SUM(u.bytes_in)::BIGINT AS bytes_in,
       MAX(u.last_at)::TIMESTAMPTZ AS last_at
FROM app_site_use u
JOIN apps a ON a.id = u.app_id
LEFT JOIN app_security s ON s.app_id = u.app_id
WHERE u.day >= sqlc.arg(since) AND u.decision IN ('passou', 'barrado_fora_da_lista')
  AND NOT (u.host = ANY(COALESCE(s.external_domains, '{}')))
GROUP BY u.app_id, a.name, u.host
ORDER BY MAX(u.last_at) DESC;

-- name: DeleteSiteUseBefore :execrows
DELETE FROM app_site_use WHERE day < sqlc.arg(day);

-- name: ListAllowedSitesByApp :many
SELECT app_id, external_domains FROM app_security WHERE cardinality(external_domains) > 0;
