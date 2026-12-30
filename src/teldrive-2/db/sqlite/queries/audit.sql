-- name: InsertAuditEvent :one
INSERT INTO audit_events (
    id,
    user_id,
    action,
    resource_type,
    resource_id,
    metadata,
    request_id
) VALUES (
    sqlc.arg(id),
    sqlc.narg(user_id),
    sqlc.arg(action),
    sqlc.arg(resource_type),
    sqlc.narg(resource_id),
    sqlc.narg(metadata),
    sqlc.narg(request_id)
)
RETURNING *;

-- name: ListAuditEvents :many
SELECT *
FROM audit_events
WHERE user_id = sqlc.arg(user_id)
  AND (
    sqlc.narg(after_created_at) IS NULL
    OR created_at < sqlc.narg(after_created_at)
    OR (created_at = sqlc.narg(after_created_at) AND id < sqlc.narg(after_id))
  )
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_size);
