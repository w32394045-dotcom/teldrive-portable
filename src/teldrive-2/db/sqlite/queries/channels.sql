-- name: ListChannels :many
SELECT *
FROM channels
WHERE user_id = sqlc.arg(user_id)
  AND (
    sqlc.narg(after_created_at) IS NULL
    OR created_at < sqlc.narg(after_created_at)
    OR (created_at = sqlc.narg(after_created_at) AND channel_id < sqlc.narg(after_channel_id))
  )
ORDER BY created_at DESC, channel_id DESC
LIMIT sqlc.arg(page_size);

-- name: GetChannelForUser :one
SELECT *
FROM channels
WHERE user_id = sqlc.arg(user_id)
  AND channel_id = sqlc.arg(channel_id);

-- name: GetSelectedChannel :one
SELECT *
FROM channels
WHERE user_id = sqlc.arg(user_id)
  AND selected;

-- name: CreateChannel :one
INSERT INTO channels (
    channel_id,
    user_id,
    name,
    selected
) VALUES (
    sqlc.arg(channel_id),
    sqlc.arg(user_id),
    sqlc.arg(name),
    FALSE
)
RETURNING *;

-- name: ClearSelectedChannel :exec
UPDATE channels
SET selected = FALSE,
    updated_at = td_now()
WHERE user_id = sqlc.arg(user_id)
  AND selected;

-- name: SelectChannel :one
UPDATE channels
SET selected = TRUE,
    updated_at = td_now()
WHERE user_id = sqlc.arg(user_id)
  AND channel_id = sqlc.arg(channel_id)
RETURNING *;

-- name: UpdateChannelHealth :one
UPDATE channels
SET health = sqlc.arg(health),
    last_checked_at = td_now(),
    updated_at = td_now()
WHERE user_id = sqlc.arg(user_id)
  AND channel_id = sqlc.arg(channel_id)
RETURNING *;

-- name: DeleteChannel :execrows
DELETE FROM channels
WHERE user_id = sqlc.arg(user_id)
  AND channel_id = sqlc.arg(channel_id)
  AND NOT selected;

-- name: ListBots :many
SELECT *
FROM bots
WHERE user_id = sqlc.arg(user_id)
  AND (
    sqlc.narg(after_created_at) IS NULL
    OR created_at < sqlc.narg(after_created_at)
    OR (created_at = sqlc.narg(after_created_at) AND bot_id < sqlc.narg(after_bot_id))
  )
ORDER BY created_at DESC, bot_id DESC
LIMIT sqlc.arg(page_size);

-- name: InsertPendingBot :one
INSERT INTO bots (bot_id, user_id, token_ciphertext, enabled)
VALUES (sqlc.arg(bot_id), sqlc.arg(user_id), sqlc.arg(token_ciphertext), FALSE)
ON CONFLICT (user_id, bot_id) DO NOTHING
RETURNING *;

-- name: GetBot :one
SELECT *
FROM bots
WHERE user_id = sqlc.arg(user_id)
  AND bot_id = sqlc.arg(bot_id);

-- name: ActivateBot :one
UPDATE bots
SET username = sqlc.arg(username),
    enabled = TRUE,
    consecutive_failures = 0,
    last_error = NULL,
    retry_after = NULL,
    updated_at = td_now()
WHERE user_id = sqlc.arg(user_id)
  AND bot_id = sqlc.arg(bot_id)
RETURNING *;

-- name: MarkBotProvisionFailure :execrows
UPDATE bots
SET enabled = FALSE,
    consecutive_failures = consecutive_failures + 1,
    last_error = sqlc.arg(last_error),
    updated_at = td_now()
WHERE user_id = sqlc.arg(user_id)
  AND bot_id = sqlc.arg(bot_id);

-- name: DeleteBot :execrows
DELETE FROM bots
WHERE user_id = sqlc.arg(user_id)
  AND bot_id = sqlc.arg(bot_id);

-- name: ListEnabledBots :many
SELECT *
FROM bots
WHERE user_id = sqlc.arg(user_id)
  AND enabled
ORDER BY bot_id;

-- name: ListUploadEligibleBots :many
SELECT *
FROM bots
WHERE user_id = sqlc.arg(user_id)
  AND enabled
  AND (retry_after IS NULL OR retry_after <= td_now())
ORDER BY bot_id;

-- name: NextBotSelectionValue :one
INSERT INTO bot_selection_counters (
    user_id,
    operation,
    next_value
) VALUES (
    sqlc.arg(user_id),
    sqlc.arg(operation),
    1
)
ON CONFLICT (user_id, operation) DO UPDATE
SET next_value = next_value + 1,
    updated_at = td_now()
RETURNING next_value - 1 AS selection_value;

-- name: CountChannelReferences :one
SELECT (
    (SELECT count(*) FROM file_parts fp WHERE fp.channel_id = sqlc.arg(target_channel_id)) +
    (SELECT count(*) FROM upload_parts up WHERE up.channel_id = sqlc.arg(target_channel_id))
) AS reference_count;

-- name: CountChannelStoredMessages :one
SELECT count(*)
FROM (
    SELECT fp.channel_id, fp.message_id
    FROM file_parts fp
    WHERE fp.channel_id = sqlc.arg(target_channel_id)
    UNION
    SELECT up.channel_id, up.message_id
    FROM upload_parts up
    WHERE up.channel_id = sqlc.arg(target_channel_id)
      AND message_id IS NOT NULL
) AS stored_messages;

-- name: ListChannelsForOrphanCleanup :many
SELECT *
FROM channels
ORDER BY user_id, channel_id;

-- name: ListReferencedMessageIDs :many
SELECT message_id
FROM (
    SELECT fp.message_id
    FROM file_parts fp
    WHERE fp.channel_id = sqlc.arg(target_channel_id)
      AND fp.message_id IN (sqlc.slice('message_ids'))
    UNION
    SELECT up.message_id
    FROM upload_parts up
    WHERE up.channel_id = sqlc.arg(target_channel_id)
      AND up.message_id IN (sqlc.slice('message_ids'))
) AS referenced_messages;

-- name: ListChannelReferencedParts :many
SELECT fp.message_id AS message_id, f.id AS file_id, f.name AS file_name, f.size AS file_size
FROM file_parts fp
JOIN files f ON f.id = fp.file_id
WHERE fp.channel_id = sqlc.arg(target_channel_id)
  AND f.user_id = sqlc.arg(target_user_id)
  AND f.status = 'active'
ORDER BY f.name, fp.message_id;

-- name: UpsertDiscoveredChannel :one
INSERT INTO channels (channel_id, user_id, name, selected, health)
VALUES (sqlc.arg(channel_id), sqlc.arg(user_id), sqlc.arg(name), FALSE, 'unknown')
ON CONFLICT (user_id, channel_id) DO UPDATE
SET name = EXCLUDED.name,
    updated_at = td_now()
RETURNING *;

-- name: UpdateBotSession :execrows
UPDATE bots
SET session = sqlc.arg(session),
    updated_at = td_now()
WHERE user_id = sqlc.arg(user_id)
  AND bot_id = sqlc.arg(bot_id);

-- name: MarkBotUploadSuccess :execrows
UPDATE bots
SET consecutive_failures = 0,
    last_error = NULL,
    last_used_at = td_now(),
    retry_after = NULL,
    updated_at = td_now()
WHERE user_id = sqlc.arg(user_id)
  AND bot_id = sqlc.arg(bot_id);

-- name: MarkBotUploadFailure :execrows
UPDATE bots
SET consecutive_failures = consecutive_failures + 1,
    last_error = substr(sqlc.arg(last_error), 1, 1000),
    retry_after = td_now_plus(30),
    updated_at = td_now()
WHERE user_id = sqlc.arg(user_id)
  AND bot_id = sqlc.arg(bot_id);
