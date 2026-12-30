-- name: ListUserEventsAfter :many
SELECT id, user_id, event_type, resource_type, resource_id, generation, payload, occurred_at
FROM user_events
WHERE user_id = sqlc.arg(user_id)
  AND id > sqlc.arg(after_id)
  AND (
    sqlc.arg(event_types_empty) = 1
    OR event_type IN (sqlc.slice('event_types'))
  )
ORDER BY id
LIMIT sqlc.arg(event_limit);

-- name: GetUserEventCursorState :one
SELECT
    CAST(EXISTS (
        SELECT 1
        FROM user_events AS cursor_event
        WHERE cursor_event.user_id = sqlc.arg(cursor_user_id)
          AND cursor_event.id = sqlc.arg(after_id)
    ) AS INTEGER) AS cursor_exists,
    CAST(COALESCE(MIN(event_rows.id), 0) AS INTEGER) AS oldest_id,
    CAST(COALESCE(MAX(event_rows.id), 0) AS INTEGER) AS newest_id,
    CAST(COALESCE((
        SELECT stream_state.last_event_id
        FROM user_event_stream_state AS stream_state
        WHERE stream_state.user_id = sqlc.arg(cursor_user_id)
    ), 0) AS INTEGER) AS last_event_id
FROM user_events AS event_rows
WHERE event_rows.user_id = sqlc.arg(cursor_user_id);

-- name: ListEventStreamStates :many
SELECT user_id, last_event_id
FROM user_event_stream_state;

-- name: InsertUserEvent :one
INSERT INTO user_events (
    user_id, event_type, resource_type, resource_id, generation, payload
) VALUES (
    sqlc.arg(user_id),
    sqlc.arg(event_type),
    sqlc.arg(resource_type),
    sqlc.narg(resource_id),
    sqlc.narg(generation),
    sqlc.arg(payload)
)
RETURNING id, user_id, event_type, resource_type, resource_id, generation, payload, occurred_at;

-- name: DeleteUserEventsBefore :execrows
DELETE FROM user_events
WHERE occurred_at < sqlc.arg(cutoff);

-- name: CreateEventStreamTicket :exec
INSERT INTO event_stream_tickets (token_hash, user_id, expires_at)
VALUES (sqlc.arg(token_hash), sqlc.arg(user_id), sqlc.arg(expires_at));

-- name: GetEventStreamTicketUser :one
SELECT user_id
FROM event_stream_tickets
WHERE token_hash = sqlc.arg(token_hash)
  AND expires_at > td_now();

-- name: DeleteExpiredEventStreamTickets :execrows
DELETE FROM event_stream_tickets
WHERE expires_at <= td_now();
