-- name: GetFileForUser :one
SELECT *
FROM files
WHERE id = sqlc.arg(file_id)
  AND user_id = sqlc.arg(user_id);

-- name: GetActiveFolderForUser :one
SELECT *
FROM files
WHERE id = sqlc.arg(folder_id)
  AND user_id = sqlc.arg(user_id)
  AND kind = 'folder'
  AND status = 'active';

-- name: ListFiles :many
SELECT *
FROM files
WHERE files.user_id = sqlc.arg(user_id)
  AND (
    files.parent_id IS sqlc.narg(parent_id)
    OR (
      sqlc.arg(status) = 'trashed'
      AND sqlc.narg(parent_id) IS NULL
      AND files.parent_id IS NOT NULL
      AND NOT EXISTS (
        SELECT 1
        FROM files parent
        WHERE parent.id = files.parent_id
          AND parent.user_id = files.user_id
          AND parent.status = 'trashed'
      )
    )
  )
  AND files.status = sqlc.arg(status)
  AND (sqlc.narg(kind) IS NULL OR files.kind = sqlc.narg(kind))
  AND (
    sqlc.narg(search) IS NULL
    OR td_similarity(files.name, sqlc.narg(search)) > 0.3
    OR files.name LIKE '%' || sqlc.narg(search) || '%'
  )
  AND (
    sqlc.narg(after_name) IS NULL
    OR name > sqlc.narg(after_name)
    OR (name = sqlc.narg(after_name) AND id > sqlc.narg(after_id))
  )
ORDER BY name, id
LIMIT sqlc.arg(page_size);

-- name: CreateFolder :one
INSERT INTO files (
    id,
    user_id,
    parent_id,
    name,
    kind,
    mime_type,
    size,
    encryption,
    status,
    mod_time
) VALUES (
    sqlc.arg(id),
    sqlc.arg(user_id),
    sqlc.narg(parent_id),
    sqlc.arg(name),
    'folder',
    'inode/directory',
    NULL,
    false,
    'active',
    sqlc.arg(mod_time)
)
RETURNING *;

-- name: UpdateFileMetadata :one
UPDATE files
SET name = COALESCE(sqlc.narg(name), name),
    mod_time = COALESCE(sqlc.narg(mod_time), mod_time),
    generation = generation + 1,
    updated_at = td_now()
WHERE id = sqlc.arg(file_id)
  AND user_id = sqlc.arg(user_id)
  AND status = 'active'
  AND (
    sqlc.narg(expected_generation) IS NULL
    OR generation = sqlc.narg(expected_generation)
  )
RETURNING *;

-- name: MoveFile :one
UPDATE files
SET parent_id = sqlc.narg(parent_id),
    generation = generation + 1,
    updated_at = td_now()
WHERE id = sqlc.arg(file_id)
  AND user_id = sqlc.arg(user_id)
  AND status = 'active'
  AND (
    sqlc.narg(expected_generation) IS NULL
    OR generation = sqlc.narg(expected_generation)
  )
RETURNING *;

-- name: MoveFileWithName :one
UPDATE files
SET parent_id = sqlc.narg(parent_id),
    name = sqlc.arg(name),
    generation = generation + 1,
    updated_at = td_now()
WHERE id = sqlc.arg(file_id)
  AND user_id = sqlc.arg(user_id)
  AND status = 'active'
  AND (
    sqlc.narg(expected_generation) IS NULL
    OR generation = sqlc.narg(expected_generation)
  )
RETURNING *;

-- name: TrashFile :one
UPDATE files
SET status = 'trashed',
    deleted_at = td_now(),
    generation = generation + 1,
    updated_at = td_now()
WHERE id = sqlc.arg(file_id)
  AND user_id = sqlc.arg(user_id)
  AND status = 'active'
RETURNING *;

-- name: MarkFileDeletionPending :one
UPDATE files
SET status = 'deletion_pending',
    deleted_at = COALESCE(deleted_at, td_now()),
    generation = generation + 1,
    updated_at = td_now()
WHERE id = sqlc.arg(file_id)
  AND user_id = sqlc.arg(user_id)
  AND status = 'trashed'
RETURNING *;

-- name: DeleteFileCatalogRowsByIDs :execrows
DELETE FROM files
WHERE id IN (sqlc.slice('file_ids'))
  AND user_id = sqlc.arg(user_id)
  AND status = 'deletion_pending';

-- name: ListFileParts :many
SELECT *
FROM file_parts
WHERE file_id = sqlc.arg(file_id)
ORDER BY part_no;

-- name: ListFilePartsByFileIDs :many
SELECT *
FROM file_parts
WHERE file_id IN (sqlc.slice('file_ids'))
ORDER BY file_id, part_no;

-- name: SumFilePartSizes :one
SELECT
    COALESCE(sum(plain_size), 0) AS plain_size,
    COALESCE(sum(stored_size), 0) AS stored_size,
    count(*) AS part_count
FROM file_parts
WHERE file_id = sqlc.arg(file_id);

-- name: ResolveActiveChildFolder :one
SELECT id
FROM files
WHERE user_id = sqlc.arg(user_id)
  AND parent_id IS sqlc.narg(parent_id)
  AND name = sqlc.arg(name)
  AND kind = 'folder'
  AND status = 'active';

-- name: ResolveActiveChild :one
SELECT *
FROM files
WHERE user_id = sqlc.arg(user_id)
  AND parent_id IS sqlc.narg(parent_id)
  AND name = sqlc.arg(name)
  AND status = 'active';

-- name: ListFileCategoryStatistics :many
SELECT category, count(*) AS total_files, COALESCE(sum(size), 0) AS total_size
FROM (
  SELECT CASE
    WHEN lower(COALESCE(f.mime_type, '')) LIKE 'image/%' THEN 'image'
    WHEN lower(COALESCE(f.mime_type, '')) LIKE 'audio/%' THEN 'audio'
    WHEN lower(COALESCE(f.mime_type, '')) LIKE 'video/%' THEN 'video'
    WHEN lower(COALESCE(f.mime_type, '')) LIKE 'text/%'
      OR lower(COALESCE(f.mime_type, '')) IN (
        'application/pdf', 'application/json', 'application/xml',
        'application/msword', 'application/rtf',
        'application/vnd.ms-excel', 'application/vnd.ms-powerpoint',
        'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
        'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
        'application/vnd.openxmlformats-officedocument.presentationml.presentation'
      ) THEN 'document'
    WHEN lower(COALESCE(f.mime_type, '')) IN (
        'application/zip', 'application/x-rar-compressed', 'application/x-7z-compressed',
        'application/x-tar', 'application/gzip', 'application/x-bzip2', 'application/x-xz'
      ) OR td_regexp('\.(zip|rar|7z|tar|gz|tgz|bz2|xz)$', lower(f.name)) THEN 'archive'
    ELSE 'other'
  END AS category, f.size
  FROM files f
  WHERE f.user_id = sqlc.arg(user_id)
    AND f.kind = 'file'
    AND f.status = 'active'
) categorized
GROUP BY category
ORDER BY category;

-- name: GetDriveStatistics :one
SELECT
  count(CASE WHEN kind = 'file' AND status = 'active' THEN 1 END) AS total_files,
  count(CASE WHEN kind = 'folder' AND status = 'active' THEN 1 END) AS total_folders,
  COALESCE(sum(CASE WHEN kind = 'file' AND status = 'active' THEN size END), 0) AS total_bytes,
  count(CASE WHEN status = 'trashed' THEN 1 END) AS trashed_files,
  (SELECT count(*) FROM file_shares WHERE owner_id = sqlc.arg(user_id) AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > td_now())) AS active_shares,
  (SELECT count(*) FROM upload_sessions WHERE user_id = sqlc.arg(user_id) AND state IN ('open', 'completing')) AS open_uploads
FROM files
WHERE user_id = sqlc.arg(user_id);

-- name: LockActiveFiles :many
SELECT *
FROM files
WHERE user_id = sqlc.arg(user_id)
  AND id IN (sqlc.slice('file_ids'))
  AND status = 'active';

-- name: LockActiveFolder :one
SELECT *
FROM files
WHERE id = sqlc.arg(folder_id)
  AND user_id = sqlc.arg(user_id)
  AND kind = 'folder'
  AND status = 'active';

-- name: LockActiveDestinationEntries :many
SELECT id, name
FROM files
WHERE user_id = sqlc.arg(user_id)
  AND parent_id IS sqlc.narg(parent_id)
  AND status = 'active';

-- name: ListFileAncestorIDs :many
WITH RECURSIVE ancestors AS (
  SELECT file.id, file.parent_id
  FROM files AS file
  WHERE file.id = sqlc.arg(file_id)
    AND file.user_id = sqlc.arg(user_id)
  UNION ALL
  SELECT parent.id, parent.parent_id
  FROM files AS parent
  JOIN ancestors AS child ON parent.id = child.parent_id
  WHERE parent.user_id = sqlc.arg(user_id)
)
SELECT id FROM ancestors;

-- name: ListFileSubtreeIDs :many
WITH RECURSIVE subtree AS (
  SELECT root.id FROM files root WHERE root.id = sqlc.arg(file_id) AND root.user_id = sqlc.arg(user_id)
  UNION ALL
  SELECT f.id FROM files f JOIN subtree s ON f.parent_id = s.id WHERE f.user_id = sqlc.arg(user_id)
)
SELECT id FROM subtree;

-- name: ListActiveNames :many
SELECT name
FROM files
WHERE user_id = sqlc.arg(user_id)
  AND parent_id IS sqlc.narg(parent_id)
  AND status = 'active'
  AND (sqlc.narg(exclude_id) IS NULL OR id <> sqlc.narg(exclude_id));

-- name: LoadFileSubtree :many
WITH RECURSIVE tree AS (
    SELECT f.*, 0 AS depth
    FROM files f
    WHERE f.id = sqlc.arg(root_id) AND f.user_id = sqlc.arg(user_id)
    UNION ALL
    SELECT child.*, tree.depth + 1
    FROM files child
    JOIN tree ON child.parent_id = tree.id
    WHERE child.user_id = sqlc.arg(user_id)
)
SELECT id, user_id, parent_id, name, kind, mime_type, size,
       hash_algorithm, hash_value, encryption, encryption_key_version, status,
       mod_time, generation, created_at, updated_at, deleted_at, depth
FROM tree
ORDER BY depth, id;

-- name: LoadFileSubtrees :many
WITH RECURSIVE tree AS (
    SELECT f.*, 0 AS depth
    FROM files f
    WHERE f.id IN (sqlc.slice('root_ids'))
      AND f.user_id = sqlc.arg(user_id)
    UNION ALL
    SELECT child.*, tree.depth + 1
    FROM files child
    JOIN tree ON child.parent_id = tree.id
    WHERE child.user_id = sqlc.arg(user_id)
)
SELECT id, user_id, parent_id, name, kind, mime_type, size,
       hash_algorithm, hash_value, encryption, encryption_key_version, status,
       mod_time, generation, created_at, updated_at, deleted_at, depth
FROM tree
ORDER BY depth, id;

-- name: InsertCopiedFile :one
INSERT INTO files (
    id, user_id, parent_id, name, kind, mime_type, size,
    hash_algorithm, hash_value, encryption, encryption_key_version,
    status, mod_time, generation
) VALUES (
    sqlc.arg(id), sqlc.arg(user_id), sqlc.narg(parent_id), sqlc.arg(name),
    sqlc.arg(kind), sqlc.narg(mime_type), sqlc.narg(size),
    sqlc.narg(hash_algorithm), sqlc.narg(hash_value), sqlc.arg(encryption),
    sqlc.narg(encryption_key_version), 'active', sqlc.arg(mod_time), 1
)
RETURNING *;

-- name: InsertCopiedFilePart :exec
INSERT INTO file_parts (
    file_id, part_no, channel_id, message_id, plain_size, stored_size,
    checksum, salt, block_hashes
) VALUES (
    sqlc.arg(file_id), sqlc.arg(part_no), sqlc.arg(channel_id), sqlc.arg(message_id),
    sqlc.narg(plain_size), sqlc.narg(stored_size), sqlc.narg(checksum), sqlc.narg(salt),
    sqlc.narg(block_hashes)
);

-- name: MarkFileIDsDeletionPending :exec
UPDATE files
SET status = 'deletion_pending',
    deleted_at = COALESCE(deleted_at, td_now()),
    updated_at = td_now()
WHERE user_id = sqlc.arg(user_id)
  AND id IN (sqlc.slice('file_ids'));

-- name: MarkAllTrashedDeletionPending :execrows
UPDATE files
SET status = 'deletion_pending',
    deleted_at = COALESCE(deleted_at, td_now()),
    updated_at = td_now()
WHERE user_id = sqlc.arg(user_id)
  AND status = 'trashed';

-- name: ListFilePartMessageRefs :many
SELECT channel_id, message_id
FROM file_parts
WHERE file_id IN (sqlc.slice('file_ids'))
ORDER BY channel_id, message_id;

-- name: DeleteFilePartsByFileIDs :exec
DELETE FROM file_parts
WHERE file_id IN (sqlc.slice('file_ids'));

-- name: ClearUploadSessionParentsByFileIDs :exec
UPDATE upload_sessions
SET parent_id = NULL,
    updated_at = td_now()
WHERE user_id = sqlc.arg(user_id)
  AND parent_id IN (sqlc.slice('file_ids'));

-- name: UpdateFilePartSizes :execrows
UPDATE file_parts
SET plain_size = sqlc.arg(plain_size),
    stored_size = sqlc.arg(stored_size)
WHERE file_id = sqlc.arg(file_id)
  AND part_no = sqlc.arg(part_no)
  AND (plain_size IS NULL OR stored_size IS NULL);
