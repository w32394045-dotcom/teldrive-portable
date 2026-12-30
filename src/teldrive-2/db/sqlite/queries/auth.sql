-- name: UpsertUser :one
INSERT INTO users (
    user_id,
    display_name,
    username,
    premium,
    role
) VALUES (
    sqlc.arg(user_id),
    sqlc.narg(display_name),
    sqlc.narg(username),
    sqlc.arg(premium),
    CASE
        WHEN EXISTS (SELECT 1 FROM users) THEN 'user'
        ELSE 'owner'
    END
)
ON CONFLICT (user_id) DO UPDATE
SET display_name = EXCLUDED.display_name,
    username = EXCLUDED.username,
    premium = EXCLUDED.premium,
    updated_at = td_now()
RETURNING *;

-- name: GetUser :one
SELECT *
FROM users
WHERE user_id = sqlc.arg(user_id);

-- name: ListUsers :many
SELECT *
FROM users
WHERE (
    sqlc.narg(search) IS NULL
    OR lower(display_name) LIKE '%' || lower(sqlc.narg(search)) || '%'
    OR lower(username) LIKE '%' || lower(sqlc.narg(search)) || '%'
    OR CAST(user_id AS TEXT) = sqlc.narg(search)
)
ORDER BY created_at ASC, user_id ASC
LIMIT sqlc.arg(page_size);

-- name: UpdateUserRole :one
UPDATE users
SET role = sqlc.arg(role), updated_at = td_now()
WHERE user_id = sqlc.arg(user_id)
  AND role <> 'owner'
  AND sqlc.arg(role) IN ('admin', 'user')
RETURNING *;

-- name: SetUserDisabled :one
UPDATE users
SET disabled_at = CASE WHEN sqlc.arg(disabled) = 1 THEN COALESCE(disabled_at, td_now()) ELSE NULL END,
    updated_at = td_now()
WHERE user_id = sqlc.arg(user_id)
  AND role <> 'owner'
RETURNING *;

-- name: RevokeAllSessionsForUser :execrows
UPDATE sessions
SET revoked_at = COALESCE(revoked_at, td_now())
WHERE user_id = sqlc.arg(user_id)
  AND revoked_at IS NULL;

-- name: RevokeAllAPIKeysForUser :execrows
UPDATE api_keys
SET revoked_at = COALESCE(revoked_at, td_now())
WHERE user_id = sqlc.arg(user_id)
  AND revoked_at IS NULL;

-- name: CreateTelegramLoginFlow :one
INSERT INTO telegram_login_flows (
    id,
    method,
    phone_number_ciphertext,
    telegram_state_ciphertext,
    password_required,
    expires_at
) VALUES (
    sqlc.arg(id),
    sqlc.arg(method),
    sqlc.narg(phone_number_ciphertext),
    sqlc.arg(telegram_state_ciphertext),
    sqlc.arg(password_required),
    sqlc.arg(expires_at)
)
RETURNING *;

-- name: GetTelegramLoginFlowForUpdate :one
SELECT *
FROM telegram_login_flows
WHERE id = sqlc.arg(id)
  AND completed_at IS NULL
  AND expires_at > td_now();

-- name: UpdateTelegramLoginFlowState :one
UPDATE telegram_login_flows
SET telegram_state_ciphertext = sqlc.arg(telegram_state_ciphertext),
    password_required = sqlc.arg(password_required)
WHERE id = sqlc.arg(id)
  AND completed_at IS NULL
  AND expires_at > td_now()
RETURNING *;

-- name: CompleteTelegramLoginFlow :one
UPDATE telegram_login_flows
SET completed_at = td_now()
WHERE id = sqlc.arg(id)
  AND completed_at IS NULL
RETURNING *;

-- name: DeleteExpiredTelegramLoginFlows :execrows
DELETE FROM telegram_login_flows
WHERE expires_at <= td_now();

-- name: CreateSession :one
INSERT INTO sessions (
    id,
    user_id,
    telegram_session,
    refresh_token_hash,
    expires_at
) VALUES (
    sqlc.arg(id),
    sqlc.arg(user_id),
    sqlc.arg(telegram_session),
    sqlc.arg(refresh_token_hash),
    sqlc.arg(expires_at)
)
RETURNING *;

-- name: GetSessionByRefreshTokenHash :one
SELECT *
FROM sessions
WHERE refresh_token_hash = sqlc.arg(refresh_token_hash)
  AND revoked_at IS NULL
  AND expires_at > td_now();

-- name: RotateSessionRefreshToken :one
UPDATE sessions
SET refresh_token_hash = sqlc.arg(new_refresh_token_hash),
    last_used_at = td_now()
WHERE id = sqlc.arg(session_id)
  AND refresh_token_hash = sqlc.arg(old_refresh_token_hash)
  AND revoked_at IS NULL
  AND expires_at > td_now()
RETURNING *;

-- name: RevokeSession :execrows
UPDATE sessions
SET revoked_at = COALESCE(revoked_at, td_now())
WHERE id = sqlc.arg(session_id)
  AND user_id = sqlc.arg(user_id);

-- name: ListSessions :many
SELECT *
FROM sessions
WHERE user_id = sqlc.arg(user_id)
  AND revoked_at IS NULL
  AND expires_at > td_now()
  AND (
    sqlc.narg(after_created_at) IS NULL
    OR created_at < sqlc.narg(after_created_at)
    OR (created_at = sqlc.narg(after_created_at) AND id < sqlc.narg(after_id))
  )
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_size);

-- name: CreateAPIKey :one
INSERT INTO api_keys (
    id,
    user_id,
    name,
    key_prefix,
    secret_hash,
    expires_at
) VALUES (
    sqlc.arg(id),
    sqlc.arg(user_id),
    sqlc.arg(name),
    sqlc.arg(key_prefix),
    sqlc.arg(secret_hash),
    sqlc.narg(expires_at)
)
RETURNING *;

-- name: ListAPIKeys :many
SELECT *
FROM api_keys
WHERE user_id = sqlc.arg(user_id)
  AND (
    sqlc.narg(after_created_at) IS NULL
    OR created_at < sqlc.narg(after_created_at)
    OR (created_at = sqlc.narg(after_created_at) AND id < sqlc.narg(after_id))
  )
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_size);

-- name: GetActiveAPIKeyByHash :one
SELECT *
FROM api_keys
WHERE secret_hash = sqlc.arg(secret_hash)
  AND revoked_at IS NULL
  AND (expires_at IS NULL OR expires_at > td_now());

-- name: TouchAPIKey :exec
UPDATE api_keys
SET last_used_at = td_now()
WHERE id = sqlc.arg(id);

-- name: RevokeAPIKey :execrows
UPDATE api_keys
SET revoked_at = td_now()
WHERE id = sqlc.arg(id)
  AND user_id = sqlc.arg(user_id)
  AND revoked_at IS NULL;

-- name: GetTelegramLoginFlow :one
SELECT *
FROM telegram_login_flows
WHERE id = sqlc.arg(id)
  AND completed_at IS NULL
  AND expires_at > td_now();

-- name: GetActiveSession :one
SELECT *
FROM sessions
WHERE id = sqlc.arg(session_id)
  AND user_id = sqlc.arg(user_id)
  AND revoked_at IS NULL
  AND expires_at > td_now();

-- name: GetLatestActiveSessionForUser :one
SELECT *
FROM sessions
WHERE user_id = sqlc.arg(user_id)
  AND revoked_at IS NULL
  AND expires_at > td_now()
ORDER BY last_used_at DESC NULLS LAST, created_at DESC
LIMIT 1;

-- name: TouchSession :exec
UPDATE sessions
SET last_used_at = td_now()
WHERE id = sqlc.arg(session_id)
  AND revoked_at IS NULL;

-- name: UpdateSessionTelegramSession :execrows
UPDATE sessions
SET telegram_session = sqlc.arg(telegram_session),
    last_used_at = td_now()
WHERE id = sqlc.arg(session_id)
  AND revoked_at IS NULL
  AND expires_at > td_now();

-- name: SearchUsersForShare :many
SELECT *
FROM users
WHERE user_id <> sqlc.arg(exclude_user_id)
  AND disabled_at IS NULL
  AND (
    lower(display_name) LIKE '%' || lower(sqlc.arg(search)) || '%'
    OR lower(username) LIKE '%' || lower(sqlc.arg(search)) || '%'
    OR CAST(user_id AS TEXT) = sqlc.arg(search)
  )
ORDER BY username ASC NULLS LAST, display_name ASC NULLS LAST, user_id ASC
LIMIT sqlc.arg(page_size);
