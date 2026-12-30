-- name: GetStorageDashboardTotals :one
SELECT
    COALESCE(sum(CASE WHEN f.kind = 'file' AND f.status = 'active' THEN f.size END), 0) AS logical_bytes,
    count(CASE WHEN f.kind = 'file' AND f.status = 'active' THEN 1 END) AS active_files,
    count(CASE WHEN f.kind = 'folder' AND f.status = 'active' THEN 1 END) AS active_folders,
    count(CASE WHEN f.kind = 'file' AND f.status = 'trashed' THEN 1 END) AS trashed_files,
    COALESCE(sum(CASE WHEN f.kind = 'file' AND f.status = 'trashed' THEN f.size END), 0) AS trash_bytes
FROM files f
WHERE f.user_id = sqlc.arg(user_id);

-- name: GetStorageCleanupStatistics :one
SELECT
    COALESCE((
        SELECT sum(fp.stored_size)
        FROM file_parts fp
        JOIN files f ON f.id = fp.file_id
        WHERE f.user_id = sqlc.arg(user_id)
          AND f.kind = 'file'
          AND f.status = 'trashed'
    ), 0) AS trash_bytes,
    COALESCE((
        SELECT sum(up.stored_size)
        FROM upload_parts up
        JOIN upload_sessions us ON us.id = up.upload_id
        WHERE us.user_id = sqlc.arg(user_id)
          AND us.state IN ('open', 'completing')
          AND us.expires_at <= td_now()
          AND up.state = 'stored'
    ), 0) AS stale_upload_bytes,
    COALESCE((
        SELECT count(*)
        FROM upload_sessions us
        WHERE us.user_id = sqlc.arg(user_id)
          AND us.state IN ('open', 'completing')
          AND us.expires_at <= td_now()
    ), 0) AS stale_uploads;

-- name: ListStorageGrowth :many
WITH RECURSIVE days AS (
    SELECT date('now', '-29 days') AS day
    UNION ALL
    SELECT date(days.day, '+1 day') AS day FROM days WHERE days.day < date('now')
), daily AS (
    SELECT
        date(f.created_at) AS day,
        COALESCE(sum(f.size), 0) AS added_bytes
    FROM files f
    WHERE f.user_id = sqlc.arg(user_id)
      AND f.kind = 'file'
      AND f.status = 'active'
      AND f.created_at >= date('now', '-29 days')
    GROUP BY date(f.created_at)
), baseline AS (
    SELECT COALESCE(sum(f.size), 0) AS bytes
    FROM files f
    WHERE f.user_id = sqlc.arg(user_id)
      AND f.kind = 'file'
      AND f.status = 'active'
      AND f.created_at < date('now', '-29 days')
)
SELECT
    days.day,
    COALESCE(daily.added_bytes, 0) AS added_bytes,
    (baseline.bytes + sum(COALESCE(daily.added_bytes, 0)) OVER (ORDER BY days.day)) AS logical_bytes
FROM days
CROSS JOIN baseline
LEFT JOIN daily USING (day)
ORDER BY days.day;

-- name: ListStorageChannelStatistics :many
SELECT
    c.channel_id,
    c.name,
    c.selected,
    c.health AS health,
    c.last_checked_at,
    COALESCE(count(f.id), 0) AS part_count,
    COALESCE(sum(CASE WHEN f.id IS NOT NULL THEN fp.stored_size END), 0) AS stored_bytes
FROM channels c
LEFT JOIN file_parts fp ON fp.channel_id = c.channel_id
LEFT JOIN files f ON f.id = fp.file_id AND f.user_id = c.user_id AND f.status = 'active'
WHERE c.user_id = sqlc.arg(user_id)
GROUP BY c.channel_id, c.name, c.selected, c.health, c.last_checked_at
ORDER BY c.selected DESC, stored_bytes DESC, c.channel_id;

-- name: ListRecentStorageActivity :many
SELECT id, event_type, resource_type, resource_id, payload, occurred_at
FROM user_events
WHERE user_id = sqlc.arg(user_id)
  AND event_type IN (
    'file.created', 'file.trashed', 'file.restored', 'file.purged',
    'upload.completed', 'upload.aborted', 'upload.expired',
    'share.created', 'share.deleted',
    'channel.created', 'channel.updated', 'channel.deleted'
  )
ORDER BY id DESC
LIMIT sqlc.arg(activity_limit);
