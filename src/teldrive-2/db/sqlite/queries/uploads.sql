-- name: CreateUploadSession :one
INSERT INTO upload_sessions (
    id,
    user_id,
    parent_id,
    name,
    expected_size,
    expected_hash_algorithm,
    expected_hash_value,
    mime_type,
    mod_time,
    encryption,
    encryption_key_version,
    conflict_policy,
    part_size,
    state,
    expires_at
) VALUES (
    sqlc.arg(id),
    sqlc.arg(user_id),
    sqlc.narg(parent_id),
    sqlc.arg(name),
    sqlc.arg(expected_size),
    sqlc.narg(expected_hash_algorithm),
    sqlc.narg(expected_hash_value),
    sqlc.narg(mime_type),
    sqlc.arg(mod_time),
    sqlc.arg(encryption),
    sqlc.narg(encryption_key_version),
    sqlc.arg(conflict_policy),
    sqlc.arg(part_size),
    'open',
    sqlc.arg(expires_at)
)
RETURNING *;

-- name: GetUploadSessionForUser :one
SELECT *
FROM upload_sessions
WHERE id = sqlc.arg(upload_id)
  AND user_id = sqlc.arg(user_id);

-- name: GetUploadSessionAnyOwner :one
SELECT *
FROM upload_sessions
WHERE id = sqlc.arg(upload_id);

-- name: ListUploadSessions :many
SELECT *
FROM upload_sessions
WHERE user_id = sqlc.arg(user_id)
  AND (sqlc.narg(state) IS NULL OR state = sqlc.narg(state))
  AND (
    sqlc.narg(after_created_at) IS NULL
    OR created_at < sqlc.narg(after_created_at)
    OR (created_at = sqlc.narg(after_created_at) AND id < sqlc.narg(after_id))
  )
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_size);

-- name: FindResumableUploadSessions :many
SELECT *
FROM upload_sessions
WHERE user_id = sqlc.arg(user_id)
  AND parent_id IS sqlc.narg(parent_id)
  AND name = sqlc.arg(name)
  AND expected_size = sqlc.arg(expected_size)
  AND encryption = sqlc.arg(encryption)
  AND conflict_policy = sqlc.arg(conflict_policy)
  AND expires_at > td_now()
  AND state = 'open'
  AND mime_type IS sqlc.narg(mime_type)
  AND (
    sqlc.arg(has_mod_time) = 0
    OR abs((julianday(mod_time) - julianday(sqlc.arg(mod_time))) * 86400.0) <= 1
  )
ORDER BY created_at DESC, id DESC;

-- name: GetUploadPart :one
SELECT *
FROM upload_parts
WHERE upload_id = sqlc.arg(upload_id)
  AND part_no = sqlc.arg(part_no);

-- name: ClaimUploadPart :one
INSERT INTO upload_parts (
    upload_id,
    part_no,
    channel_id,
    plain_size,
    checksum,
    state,
    lease_token,
    lease_expires_at
) VALUES (
    sqlc.arg(upload_id),
    sqlc.arg(part_no),
    sqlc.arg(channel_id),
    sqlc.arg(plain_size),
    sqlc.narg(checksum),
    'uploading',
    sqlc.arg(lease_token),
    sqlc.arg(lease_expires_at)
)
ON CONFLICT (upload_id, part_no) DO UPDATE
SET channel_id = EXCLUDED.channel_id,
    plain_size = EXCLUDED.plain_size,
    checksum = EXCLUDED.checksum,
    state = 'uploading',
    lease_token = EXCLUDED.lease_token,
    lease_expires_at = EXCLUDED.lease_expires_at,
    last_error_code = NULL,
    updated_at = td_now()
WHERE upload_parts.state <> 'stored'
  AND (
    upload_parts.lease_expires_at IS NULL
    OR upload_parts.lease_expires_at < td_now()
  )
RETURNING *;

-- name: MarkUploadPartStored :one
UPDATE upload_parts
SET message_id = sqlc.arg(message_id),
    stored_size = sqlc.arg(stored_size),
    checksum = sqlc.narg(checksum),
    salt = sqlc.narg(salt),
    block_hashes = sqlc.narg(block_hashes),
    state = 'stored',
    lease_token = NULL,
    lease_expires_at = NULL,
    last_error_code = NULL,
    updated_at = td_now()
WHERE upload_id = sqlc.arg(upload_id)
  AND part_no = sqlc.arg(part_no)
  AND state = 'uploading'
  AND lease_token = sqlc.arg(lease_token)
RETURNING *;

-- name: RenewUploadPartLease :execrows
UPDATE upload_parts
SET lease_expires_at = sqlc.arg(lease_expires_at),
    updated_at = td_now()
WHERE upload_id = sqlc.arg(upload_id)
  AND part_no = sqlc.arg(part_no)
  AND state = 'uploading'
  AND lease_token = sqlc.arg(lease_token);

-- name: MarkUploadPartFailed :one
UPDATE upload_parts
SET state = 'failed',
    lease_token = NULL,
    lease_expires_at = NULL,
    last_error_code = sqlc.arg(error_code),
    updated_at = td_now()
WHERE upload_id = sqlc.arg(upload_id)
  AND part_no = sqlc.arg(part_no)
  AND lease_token = sqlc.arg(lease_token)
RETURNING *;

-- name: ListUploadParts :many
SELECT *
FROM upload_parts
WHERE upload_id = sqlc.arg(upload_id)
  AND (
    sqlc.narg(after_part_no) IS NULL
    OR part_no > sqlc.narg(after_part_no)
  )
ORDER BY part_no
LIMIT sqlc.arg(page_size);

-- name: ListUploadPartsByUploadIDs :many
SELECT *
FROM upload_parts
WHERE upload_id IN (sqlc.slice('upload_ids'))
ORDER BY upload_id, part_no;

-- name: LockUploadSessionForCompletion :one
SELECT *
FROM upload_sessions
WHERE id = sqlc.arg(upload_id)
  AND user_id = sqlc.arg(user_id);

-- name: MarkUploadCompleting :one
UPDATE upload_sessions
SET state = 'completing',
    updated_at = td_now()
WHERE id = sqlc.arg(upload_id)
  AND user_id = sqlc.arg(user_id)
  AND state = 'open'
RETURNING *;

-- name: FinalizeUploadExpectedSize :one
UPDATE upload_sessions
SET expected_size = sqlc.arg(expected_size),
    updated_at = td_now()
WHERE id = sqlc.arg(upload_id)
  AND user_id = sqlc.arg(user_id)
  AND expected_size = -1
  AND state = 'open'
RETURNING *;

-- name: GetStoredUploadPartSummary :one
SELECT
    count(*) AS part_count,
    COALESCE(sum(plain_size), 0) AS plain_size,
    COALESCE(sum(stored_size), 0) AS stored_size,
    COALESCE(min(part_no), 0) AS min_part_no,
    COALESCE(max(part_no), 0) AS max_part_no
FROM upload_parts
WHERE upload_id = sqlc.arg(upload_id)
  AND state = 'stored';

-- name: ListStoredUploadPartHashes :many
SELECT block_hashes
FROM upload_parts
WHERE upload_id = sqlc.arg(upload_id)
  AND state = 'stored'
ORDER BY part_no;

-- name: InsertFileFromUpload :one
INSERT INTO files (
    id,
    user_id,
    parent_id,
    name,
    kind,
    mime_type,
    size,
    hash_algorithm,
    hash_value,
    encryption,
    encryption_key_version,
    status,
    mod_time
)
SELECT
    sqlc.arg(file_id),
    user_id,
    parent_id,
    name,
    'file',
    mime_type,
    expected_size,
    sqlc.narg(hash_algorithm),
    sqlc.narg(hash_value),
    encryption,
    encryption_key_version,
    'active',
    mod_time
FROM upload_sessions us
WHERE us.id = sqlc.arg(upload_id)
  AND us.user_id = sqlc.arg(user_id)
  AND us.state = 'completing'
RETURNING *;

-- name: InsertFilePartsFromUpload :execrows
INSERT INTO file_parts (
    file_id,
    part_no,
    channel_id,
    message_id,
    plain_size,
    stored_size,
    checksum,
    salt,
    block_hashes
)
SELECT
    sqlc.arg(file_id),
    part_no,
    channel_id,
    message_id,
    plain_size,
    stored_size,
    checksum,
    salt,
    block_hashes
FROM upload_parts
WHERE upload_id = sqlc.arg(upload_id)
  AND state = 'stored'
ORDER BY part_no;

-- name: CompleteUploadSession :one
UPDATE upload_sessions
SET state = 'completed',
    file_id = sqlc.arg(file_id),
    completed_at = td_now(),
    updated_at = td_now()
WHERE id = sqlc.arg(upload_id)
  AND user_id = sqlc.arg(user_id)
  AND state = 'completing'
RETURNING *;

-- name: AbortUploadSession :one
UPDATE upload_sessions
SET state = 'aborted',
    updated_at = td_now()
WHERE id = sqlc.arg(upload_id)
  AND user_id = sqlc.arg(user_id)
  AND state IN ('open', 'completing')
RETURNING *;

-- name: ExpireUploadSessions :many
UPDATE upload_sessions
SET state = 'expired',
    updated_at = td_now()
WHERE id IN (
    SELECT id
    FROM upload_sessions
    WHERE state IN ('open', 'completing')
      AND expires_at <= td_now()
    ORDER BY expires_at
    LIMIT 1000
)
RETURNING *;

-- name: ListUploadPartsForCleanupMany :many
SELECT up.*
FROM upload_parts AS up
JOIN upload_sessions AS us ON us.id = up.upload_id
WHERE us.id IN (sqlc.slice('upload_ids'))
  AND us.state IN ('aborted', 'expired')
  AND up.message_id IS NOT NULL
ORDER BY up.upload_id, up.channel_id, up.part_no;

-- name: ListUploadSessionsPendingCleanup :many
SELECT DISTINCT us.*
FROM upload_sessions us
JOIN upload_parts up ON up.upload_id = us.id
WHERE us.state IN ('aborted', 'expired')
  AND up.message_id IS NOT NULL
ORDER BY us.updated_at, us.id
LIMIT 1000;

-- name: DeleteUploadPartForCleanup :execrows
DELETE FROM upload_parts
WHERE upload_id = sqlc.arg(upload_id)
  AND part_no = sqlc.arg(part_no)
  AND message_id = sqlc.arg(message_id)
  AND EXISTS (
    SELECT 1 FROM upload_sessions s
    WHERE s.id = upload_parts.upload_id
      AND s.state IN ('aborted', 'expired')
  );

-- name: LockUploadDestinationConflict :one
SELECT *
FROM files
WHERE user_id = sqlc.arg(user_id)
  AND parent_id IS sqlc.narg(parent_id)
  AND name = sqlc.arg(name)
  AND status = 'active';

-- name: MarkActiveFileDeletionPendingForReplace :execrows
UPDATE files
SET status = 'deletion_pending',
    deleted_at = COALESCE(deleted_at, td_now()),
    updated_at = td_now(),
    generation = generation + 1
WHERE id = sqlc.arg(file_id)
  AND user_id = sqlc.arg(user_id)
  AND status = 'active';

-- name: RevokeActiveSharesForFile :exec
UPDATE file_shares
SET revoked_at = COALESCE(revoked_at, td_now())
WHERE file_id = sqlc.arg(file_id)
  AND owner_id = sqlc.arg(user_id)
  AND revoked_at IS NULL;

-- name: RenameUploadSession :execrows
UPDATE upload_sessions
SET name = sqlc.arg(name),
    updated_at = td_now()
WHERE id = sqlc.arg(upload_id)
  AND user_id = sqlc.arg(user_id);

-- name: GetAllUploadPartSummary :one
SELECT
    count(*) AS total_parts,
    count(CASE WHEN state = 'stored' THEN 1 END) AS stored_parts,
    COALESCE(sum(CASE WHEN state = 'stored' THEN plain_size ELSE 0 END), 0) AS stored_plain_size,
    COALESCE(min(CASE WHEN state = 'stored' THEN part_no END), 0) AS min_part_no,
    COALESCE(max(CASE WHEN state = 'stored' THEN part_no END), 0) AS max_part_no
FROM upload_parts
WHERE upload_id = sqlc.arg(upload_id);

-- name: CountInvalidOpenEndedUploadParts :one
WITH final_part AS (
    SELECT COALESCE(max(part_no), 0) AS part_no
    FROM upload_parts
    WHERE upload_id = sqlc.arg(upload_id)
      AND state = 'stored'
)
SELECT count(*)
FROM upload_parts parts
CROSS JOIN final_part
WHERE parts.upload_id = sqlc.arg(upload_id)
  AND parts.state = 'stored'
  AND parts.part_no < final_part.part_no
  AND parts.plain_size <> sqlc.arg(part_size);

-- name: ListUploadDailyStatistics :many
WITH RECURSIVE days AS (
  SELECT date('now', '-' || (sqlc.arg(days) - 1) || ' days') AS day
  UNION ALL
  SELECT date(days.day, '+1 day') AS day FROM days WHERE days.day < date('now')
), totals AS (
  SELECT completed_at,
         COALESCE(sum(expected_size), 0) AS uploaded_bytes,
         count(*) AS completed_files,
         date(completed_at) AS day
  FROM upload_sessions
  WHERE user_id = sqlc.arg(user_id)
    AND state = 'completed'
    AND date(completed_at) >= date('now', '-' || (sqlc.arg(days) - 1) || ' days')
  GROUP BY date(completed_at)
)
SELECT d.day, COALESCE(t.uploaded_bytes, 0) AS uploaded_bytes,
       COALESCE(t.completed_files, 0) AS completed_files
FROM days d
LEFT JOIN (SELECT day, sum(uploaded_bytes) AS uploaded_bytes, sum(completed_files) AS completed_files FROM totals GROUP BY day) t ON t.day = d.day
ORDER BY d.day;
