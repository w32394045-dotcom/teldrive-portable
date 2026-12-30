-- name: CreateFileShare :one
INSERT INTO file_shares (
    id,
    file_id,
    owner_id,
    token_prefix,
    token_hash,
    password_hash,
    expires_at,
    max_downloads,
    permission
) VALUES (
    sqlc.arg(id),
    sqlc.arg(file_id),
    sqlc.arg(owner_id),
    sqlc.arg(token_prefix),
    sqlc.arg(token_hash),
    sqlc.narg(password_hash),
    sqlc.narg(expires_at),
    sqlc.narg(max_downloads),
    sqlc.arg(permission)
)
RETURNING *;

-- name: ListFileShares :many
SELECT *
FROM file_shares
WHERE owner_id = sqlc.arg(owner_id)
  AND file_id = sqlc.arg(file_id)
  AND (
    sqlc.narg(after_created_at) IS NULL
    OR created_at < sqlc.narg(after_created_at)
    OR (created_at = sqlc.narg(after_created_at) AND id < sqlc.narg(after_id))
  )
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_size);

-- name: GetFileShareForOwner :one
SELECT *
FROM file_shares
WHERE id = sqlc.arg(id)
  AND owner_id = sqlc.arg(owner_id);

-- name: UpdateFileShare :one
UPDATE file_shares
SET password_hash = CASE
      WHEN sqlc.arg(clear_password) = 1 THEN NULL
      ELSE COALESCE(sqlc.narg(password_hash), password_hash)
    END,
    expires_at = CASE
      WHEN sqlc.arg(clear_expires_at) = 1 THEN NULL
      ELSE COALESCE(sqlc.narg(expires_at), expires_at)
    END,
    max_downloads = CASE
      WHEN sqlc.arg(clear_max_downloads) = 1 THEN NULL
      ELSE COALESCE(sqlc.narg(max_downloads), max_downloads)
    END,
    permission = COALESCE(NULLIF(sqlc.narg(permission), ''), permission)
WHERE id = sqlc.arg(id)
  AND owner_id = sqlc.arg(owner_id)
  AND revoked_at IS NULL
  AND (
    sqlc.arg(clear_max_downloads) = 1
    OR sqlc.narg(max_downloads) IS NULL
    OR sqlc.narg(max_downloads) >= download_count
  )
RETURNING *;

-- name: GetActiveShareByTokenHash :one
SELECT fs.*, f.name AS file_name, f.kind AS file_kind, f.status AS file_status
FROM file_shares fs
JOIN files f ON f.id = fs.file_id
WHERE fs.token_hash = sqlc.arg(token_hash)
  AND fs.revoked_at IS NULL
  AND (fs.expires_at IS NULL OR fs.expires_at > td_now())
  AND (fs.max_downloads IS NULL OR fs.download_count < fs.max_downloads)
  AND f.status = 'active';

-- name: IncrementShareDownloadCount :one
UPDATE file_shares
SET download_count = download_count + 1
WHERE id = sqlc.arg(id)
  AND revoked_at IS NULL
  AND (expires_at IS NULL OR expires_at > td_now())
  AND (max_downloads IS NULL OR download_count < max_downloads)
RETURNING *;

-- name: RevokeFileShare :execrows
UPDATE file_shares
SET revoked_at = td_now()
WHERE id = sqlc.arg(id)
  AND owner_id = sqlc.arg(owner_id)
  AND revoked_at IS NULL;

-- name: RevokeExpiredShares :execrows
UPDATE file_shares
SET revoked_at = td_now()
WHERE revoked_at IS NULL
  AND expires_at IS NOT NULL
  AND expires_at <= td_now();

-- name: CreateFileAccessGrant :one
INSERT INTO file_access_grants (
    id, file_id, owner_id, grantee_id, permission, expires_at
) VALUES (
    sqlc.arg(id), sqlc.arg(file_id), sqlc.arg(owner_id), sqlc.arg(grantee_id),
    sqlc.arg(permission), sqlc.narg(expires_at)
)
ON CONFLICT (file_id, grantee_id) WHERE revoked_at IS NULL
DO UPDATE SET
    permission = EXCLUDED.permission,
    expires_at = EXCLUDED.expires_at,
    updated_at = td_now()
RETURNING *;

-- name: ListFileAccessGrantsForOwner :many
SELECT g.*, u.display_name AS grantee_display_name, u.username AS grantee_username
FROM file_access_grants g
JOIN users u ON u.user_id = g.grantee_id
WHERE g.owner_id = sqlc.arg(owner_id)
  AND g.file_id = sqlc.arg(file_id)
  AND g.revoked_at IS NULL
ORDER BY g.created_at DESC, g.id DESC;

-- name: ListShared :many
SELECT f.*
FROM files f
WHERE f.user_id = sqlc.arg(owner_id)
  AND f.status = 'active'
  AND (
    EXISTS (
      SELECT 1
      FROM file_access_grants g
      WHERE g.owner_id = f.user_id
        AND g.file_id = f.id
        AND g.revoked_at IS NULL
        AND (g.expires_at IS NULL OR g.expires_at > td_now())
    )
    OR EXISTS (
      SELECT 1
      FROM file_shares fs
      WHERE fs.owner_id = f.user_id
        AND fs.file_id = f.id
        AND fs.revoked_at IS NULL
        AND (fs.expires_at IS NULL OR fs.expires_at > td_now())
        AND (fs.max_downloads IS NULL OR fs.download_count < fs.max_downloads)
    )
  )
ORDER BY f.updated_at DESC, f.id DESC
LIMIT sqlc.arg(page_size);

-- name: ListSharedWithMe :many
SELECT f.*, g.permission
FROM file_access_grants g
JOIN files f ON f.id = g.file_id AND f.user_id = g.owner_id
WHERE g.grantee_id = sqlc.arg(grantee_id)
  AND g.revoked_at IS NULL
  AND (g.expires_at IS NULL OR g.expires_at > td_now())
  AND f.status = 'active'
ORDER BY g.updated_at DESC, g.id DESC
LIMIT sqlc.arg(page_size);

-- name: UpdateFileAccessGrant :one
UPDATE file_access_grants
SET permission = COALESCE(NULLIF(sqlc.narg(permission), ''), permission),
    expires_at = CASE
      WHEN sqlc.arg(clear_expires_at) = 1 THEN NULL
      ELSE COALESCE(sqlc.narg(expires_at), expires_at)
    END,
    updated_at = td_now()
WHERE id = sqlc.arg(id)
  AND owner_id = sqlc.arg(owner_id)
  AND revoked_at IS NULL
RETURNING *;

-- name: RevokeFileAccessGrant :execrows
UPDATE file_access_grants
SET revoked_at = td_now(), updated_at = td_now()
WHERE id = sqlc.arg(id)
  AND owner_id = sqlc.arg(owner_id)
  AND revoked_at IS NULL;

-- name: GetFileAccessGrantForOwner :one
SELECT *
FROM file_access_grants
WHERE id = sqlc.arg(id)
  AND owner_id = sqlc.arg(owner_id)
  AND revoked_at IS NULL;

-- name: GetActiveFileAnyOwner :one
SELECT *
FROM files
WHERE id = sqlc.arg(file_id)
  AND status = 'active';

-- name: ListActiveFileIDsAnyOwner :many
SELECT id
FROM files
WHERE id IN (sqlc.slice('file_ids'))
  AND status = 'active';
