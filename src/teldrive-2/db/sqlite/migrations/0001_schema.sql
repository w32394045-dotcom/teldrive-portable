-- Teldrive v3 SQLite schema.
-- The column type names (UUID, TIMESTAMPTZ, JSONB) are kept from the
-- PostgreSQL era on purpose: sqlc maps them to pgtype types, and the Go
-- driver wrapper stores UUIDs as canonical text and timestamps as
-- fixed-width UTC text so they sort chronologically.

CREATE TABLE users (
    user_id BIGINT PRIMARY KEY,
    display_name TEXT,
    username TEXT,
    premium BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    role TEXT NOT NULL DEFAULT 'user',
    disabled_at TIMESTAMPTZ
);
CREATE INDEX users_role_idx ON users (role, created_at, user_id);

CREATE TABLE telegram_login_flows (
    id UUID PRIMARY KEY DEFAULT (td_uuid()),
    method TEXT NOT NULL,
    phone_number_ciphertext BLOB,
    telegram_state_ciphertext BLOB NOT NULL,
    password_required BOOLEAN NOT NULL DEFAULT FALSE,
    expires_at TIMESTAMPTZ NOT NULL,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    CONSTRAINT telegram_login_flows_phone_required CHECK (
        (method = 'phone' AND phone_number_ciphertext IS NOT NULL)
        OR (method = 'qr' AND phone_number_ciphertext IS NULL)
    )
);
CREATE INDEX telegram_login_flows_expiry_idx
    ON telegram_login_flows (expires_at)
    WHERE completed_at IS NULL;

CREATE TABLE sessions (
    id UUID PRIMARY KEY DEFAULT (td_uuid()),
    user_id BIGINT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    telegram_session BLOB NOT NULL,
    refresh_token_hash BLOB NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    last_used_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT (td_now())
);
CREATE INDEX sessions_user_active_idx
    ON sessions (user_id, created_at DESC)
    WHERE revoked_at IS NULL;

CREATE TABLE api_keys (
    id UUID PRIMARY KEY DEFAULT (td_uuid()),
    user_id BIGINT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    key_prefix TEXT NOT NULL,
    secret_hash BLOB NOT NULL UNIQUE,
    last_used_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    CONSTRAINT api_keys_name_not_blank CHECK (length(trim(name)) > 0)
);
CREATE INDEX api_keys_user_active_idx
    ON api_keys (user_id, created_at DESC)
    WHERE revoked_at IS NULL;

CREATE TABLE bots (
    bot_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    username TEXT,
    token_ciphertext BLOB NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    session BLOB,
    consecutive_failures INTEGER NOT NULL DEFAULT 0,
    last_error TEXT,
    last_used_at TIMESTAMPTZ,
    retry_after TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    PRIMARY KEY (user_id, bot_id),
    CONSTRAINT bots_consecutive_failures_nonnegative CHECK (consecutive_failures >= 0)
);
CREATE INDEX bots_upload_eligible_idx
    ON bots (user_id, bot_id)
    WHERE enabled;

CREATE TABLE bot_selection_counters (
    user_id BIGINT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    operation TEXT NOT NULL,
    next_value BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    PRIMARY KEY (user_id, operation),
    CONSTRAINT bot_selection_operation_valid CHECK (operation IN ('upload', 'download')),
    CONSTRAINT bot_selection_next_value_nonnegative CHECK (next_value >= 0)
);

CREATE TABLE channels (
    channel_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    selected BOOLEAN NOT NULL DEFAULT FALSE,
    health TEXT NOT NULL DEFAULT 'unknown',
    last_checked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    PRIMARY KEY (user_id, channel_id),
    CONSTRAINT channels_name_not_blank CHECK (length(trim(name)) > 0)
);
CREATE UNIQUE INDEX channels_one_selected_per_user_idx
    ON channels (user_id)
    WHERE selected;

CREATE TABLE files (
    id UUID PRIMARY KEY DEFAULT (td_uuid()),
    user_id BIGINT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    parent_id UUID,
    name TEXT NOT NULL,
    kind TEXT NOT NULL,
    mime_type TEXT,
    size BIGINT,
    hash_algorithm TEXT,
    hash_value TEXT,
    encryption BOOLEAN NOT NULL DEFAULT FALSE,
    encryption_key_version INTEGER,
    status TEXT NOT NULL DEFAULT 'active',
    mod_time TIMESTAMPTZ NOT NULL,
    generation BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    deleted_at TIMESTAMPTZ,
    UNIQUE (id, user_id),
    FOREIGN KEY (parent_id, user_id)
        REFERENCES files(id, user_id)
        ON DELETE RESTRICT,
    CONSTRAINT files_name_not_blank CHECK (length(trim(name)) > 0),
    CONSTRAINT files_kind_size_check CHECK (
        (kind = 'folder' AND size IS NULL)
        OR
        (kind = 'file' AND size IS NOT NULL AND size >= 0)
    ),
    CONSTRAINT files_encryption_key_check CHECK (
        (NOT encryption AND encryption_key_version IS NULL)
        OR
        (encryption AND encryption_key_version IS NOT NULL)
    ),
    CONSTRAINT files_hash_pair_check CHECK (
        (hash_algorithm IS NULL AND hash_value IS NULL)
        OR (hash_algorithm IS NOT NULL AND hash_value IS NOT NULL)
    ),
    CONSTRAINT files_deleted_at_check CHECK (
        (status = 'active' AND deleted_at IS NULL)
        OR (status <> 'active' AND deleted_at IS NOT NULL)
    )
);
CREATE UNIQUE INDEX files_unique_active_root_name_idx
    ON files (user_id, name)
    WHERE parent_id IS NULL AND status = 'active';
CREATE UNIQUE INDEX files_unique_active_child_name_idx
    ON files (user_id, parent_id, name)
    WHERE parent_id IS NOT NULL AND status = 'active';
CREATE INDEX files_list_idx
    ON files (user_id, parent_id, status, kind, name, id);

CREATE TABLE file_parts (
    file_id UUID NOT NULL REFERENCES files(id) ON DELETE CASCADE,
    part_no INTEGER NOT NULL,
    channel_id BIGINT NOT NULL,
    message_id BIGINT NOT NULL,
    plain_size BIGINT,
    stored_size BIGINT,
    checksum TEXT,
    salt TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    block_hashes BLOB,
    PRIMARY KEY (file_id, part_no),
    UNIQUE (channel_id, message_id),
    CONSTRAINT file_parts_part_no_positive CHECK (part_no > 0),
    CONSTRAINT file_parts_plain_size_nonnegative CHECK (plain_size >= 0),
    CONSTRAINT file_parts_stored_size_nonnegative CHECK (stored_size >= 0)
);
CREATE INDEX file_parts_channel_idx
    ON file_parts (channel_id, message_id);

CREATE TABLE upload_sessions (
    id UUID PRIMARY KEY DEFAULT (td_uuid()),
    user_id BIGINT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    parent_id UUID,
    name TEXT NOT NULL,
    expected_size BIGINT NOT NULL,
    expected_hash_algorithm TEXT,
    expected_hash_value TEXT,
    mime_type TEXT,
    mod_time TIMESTAMPTZ NOT NULL,
    encryption BOOLEAN NOT NULL DEFAULT FALSE,
    encryption_key_version INTEGER,
    conflict_policy TEXT NOT NULL DEFAULT 'fail',
    part_size BIGINT NOT NULL,
    state TEXT NOT NULL DEFAULT 'open',
    file_id UUID REFERENCES files(id) ON DELETE SET NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    completed_at TIMESTAMPTZ,
    FOREIGN KEY (parent_id, user_id)
        REFERENCES files(id, user_id)
        ON DELETE RESTRICT,
    CONSTRAINT upload_sessions_name_not_blank CHECK (length(trim(name)) > 0),
    CONSTRAINT upload_sessions_expected_size_valid CHECK (expected_size >= -1),
    CONSTRAINT upload_sessions_part_size_positive CHECK (part_size > 0),
    CONSTRAINT upload_sessions_hash_pair_check CHECK (
        (expected_hash_algorithm IS NULL AND expected_hash_value IS NULL)
        OR (expected_hash_algorithm IS NOT NULL AND expected_hash_value IS NOT NULL)
    ),
    CONSTRAINT upload_sessions_encryption_key_check CHECK (
        (NOT encryption AND encryption_key_version IS NULL)
        OR (encryption AND encryption_key_version IS NOT NULL)
    ),
    CONSTRAINT upload_sessions_completion_check CHECK (
        (state = 'completed' AND completed_at IS NOT NULL)
        OR (state <> 'completed' AND completed_at IS NULL)
    )
);
CREATE INDEX upload_sessions_user_state_idx
    ON upload_sessions (user_id, state, created_at DESC, id);
CREATE INDEX upload_sessions_expiry_idx
    ON upload_sessions (expires_at)
    WHERE state IN ('open', 'completing');

CREATE TABLE upload_parts (
    upload_id UUID NOT NULL REFERENCES upload_sessions(id) ON DELETE CASCADE,
    part_no INTEGER NOT NULL,
    channel_id BIGINT NOT NULL,
    message_id BIGINT,
    plain_size BIGINT NOT NULL,
    stored_size BIGINT,
    checksum TEXT,
    salt TEXT,
    state TEXT NOT NULL DEFAULT 'reserved',
    lease_token UUID,
    lease_expires_at TIMESTAMPTZ,
    last_error_code TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    block_hashes BLOB,
    PRIMARY KEY (upload_id, part_no),
    CONSTRAINT upload_parts_part_no_positive CHECK (part_no > 0),
    CONSTRAINT upload_parts_plain_size_nonnegative CHECK (plain_size >= 0),
    CONSTRAINT upload_parts_stored_size_nonnegative CHECK (stored_size IS NULL OR stored_size >= 0),
    CONSTRAINT upload_parts_storage_state_check CHECK (
        (state = 'stored' AND message_id IS NOT NULL AND stored_size IS NOT NULL)
        OR (state <> 'stored')
    ),
    CONSTRAINT upload_parts_lease_pair_check CHECK (
        (lease_token IS NULL AND lease_expires_at IS NULL)
        OR (lease_token IS NOT NULL AND lease_expires_at IS NOT NULL)
    )
);
CREATE UNIQUE INDEX upload_parts_unique_message_idx
    ON upload_parts (channel_id, message_id)
    WHERE message_id IS NOT NULL;
CREATE INDEX upload_parts_expired_lease_idx
    ON upload_parts (lease_expires_at)
    WHERE state IN ('reserved', 'uploading') AND lease_expires_at IS NOT NULL;

CREATE TABLE file_shares (
    id UUID PRIMARY KEY DEFAULT (td_uuid()),
    file_id UUID NOT NULL REFERENCES files(id) ON DELETE CASCADE,
    owner_id BIGINT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    token_prefix TEXT NOT NULL,
    token_hash BLOB NOT NULL UNIQUE,
    password_hash TEXT,
    expires_at TIMESTAMPTZ,
    max_downloads BIGINT,
    download_count BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    revoked_at TIMESTAMPTZ,
    permission TEXT NOT NULL DEFAULT 'read',
    CONSTRAINT file_shares_max_downloads_positive CHECK (max_downloads IS NULL OR max_downloads > 0),
    CONSTRAINT file_shares_download_count_nonnegative CHECK (download_count >= 0)
);
CREATE INDEX file_shares_owner_active_idx
    ON file_shares (owner_id, file_id, created_at DESC)
    WHERE revoked_at IS NULL;
CREATE INDEX file_shares_expiry_idx
    ON file_shares (expires_at)
    WHERE revoked_at IS NULL AND expires_at IS NOT NULL;

CREATE TABLE idempotency_keys (
    user_id BIGINT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    scope TEXT NOT NULL,
    key UUID NOT NULL,
    request_hash BLOB NOT NULL,
    resource_type TEXT,
    resource_id TEXT,
    response_ciphertext BLOB,
    completed_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    PRIMARY KEY (user_id, scope, key),
    CONSTRAINT idempotency_scope_not_blank CHECK (length(trim(scope)) > 0)
);
CREATE INDEX idempotency_keys_expiry_idx
    ON idempotency_keys (expires_at);

CREATE TABLE audit_events (
    id UUID PRIMARY KEY DEFAULT (td_uuid()),
    user_id BIGINT REFERENCES users(user_id) ON DELETE SET NULL,
    action TEXT NOT NULL,
    resource_type TEXT NOT NULL,
    resource_id TEXT,
    metadata JSONB,
    request_id TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    CONSTRAINT audit_events_action_not_blank CHECK (length(trim(action)) > 0),
    CONSTRAINT audit_events_resource_type_not_blank CHECK (length(trim(resource_type)) > 0)
);
CREATE INDEX audit_events_user_created_idx
    ON audit_events (user_id, created_at DESC, id);

CREATE TABLE user_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id BIGINT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    event_type TEXT NOT NULL,
    resource_type TEXT NOT NULL,
    resource_id TEXT,
    generation BIGINT,
    payload JSONB NOT NULL DEFAULT '{}',
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    CONSTRAINT user_events_event_type_not_blank CHECK (length(trim(event_type)) > 0),
    CONSTRAINT user_events_resource_type_not_blank CHECK (length(trim(resource_type)) > 0)
);
CREATE INDEX user_events_user_cursor_idx ON user_events (user_id, id);
CREATE INDEX user_events_retention_idx ON user_events (occurred_at, id);

CREATE TABLE user_event_stream_state (
    user_id BIGINT PRIMARY KEY REFERENCES users(user_id) ON DELETE CASCADE,
    last_event_id BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT (td_now())
);

CREATE TABLE event_stream_tickets (
    token_hash BLOB PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT (td_now())
);
CREATE INDEX event_stream_tickets_expiry_idx ON event_stream_tickets (expires_at);

CREATE TABLE file_view_states (
    user_id BIGINT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    file_id UUID NOT NULL,
    viewer_kind TEXT NOT NULL,
    position JSONB NOT NULL DEFAULT '{}',
    preferences JSONB NOT NULL DEFAULT '{}',
    bookmarks JSONB NOT NULL DEFAULT '[]',
    created_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    PRIMARY KEY (user_id, file_id),
    FOREIGN KEY (file_id, user_id)
        REFERENCES files(id, user_id)
        ON DELETE CASCADE,
    CONSTRAINT file_view_states_kind_valid CHECK (
        viewer_kind IN ('image', 'video', 'audio', 'pdf', 'ebook', 'text')
    ),
    CONSTRAINT file_view_states_position_object CHECK (json_valid(position) AND json_type(position) = 'object'),
    CONSTRAINT file_view_states_preferences_object CHECK (json_valid(preferences) AND json_type(preferences) = 'object'),
    CONSTRAINT file_view_states_bookmarks_array CHECK (json_valid(bookmarks) AND json_type(bookmarks) = 'array'),
    CONSTRAINT file_view_states_bookmarks_limit CHECK (json_array_length(bookmarks) <= 500)
);

CREATE TABLE file_access_grants (
    id UUID PRIMARY KEY DEFAULT (td_uuid()),
    file_id UUID NOT NULL REFERENCES files(id) ON DELETE CASCADE,
    owner_id BIGINT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    grantee_id BIGINT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    permission TEXT NOT NULL DEFAULT 'read',
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    revoked_at TIMESTAMPTZ,
    CONSTRAINT file_access_grants_not_self CHECK (owner_id <> grantee_id),
    CONSTRAINT file_access_grants_owner_file FOREIGN KEY (file_id, owner_id)
        REFERENCES files(id, user_id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX file_access_grants_active_recipient_idx
    ON file_access_grants (file_id, grantee_id)
    WHERE revoked_at IS NULL;
CREATE INDEX file_access_grants_grantee_idx
    ON file_access_grants (grantee_id, created_at DESC, id)
    WHERE revoked_at IS NULL;
CREATE INDEX file_access_grants_owner_idx
    ON file_access_grants (owner_id, file_id, created_at DESC, id)
    WHERE revoked_at IS NULL;

-- ---------------------------------------------------------------------------
-- Durable job queue (replaces River / RiverPro).
-- ---------------------------------------------------------------------------
CREATE TABLE jobs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    kind TEXT NOT NULL,
    queue TEXT NOT NULL DEFAULT 'default',
    state TEXT NOT NULL DEFAULT 'available',
    args BLOB NOT NULL DEFAULT '{}',
    priority INTEGER NOT NULL DEFAULT 1,
    attempt INTEGER NOT NULL DEFAULT 0,
    max_attempts INTEGER NOT NULL DEFAULT 25,
    scheduled_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    attempted_at TIMESTAMPTZ,
    finalized_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    lease_expires_at TIMESTAMPTZ,
    cancel_requested BOOLEAN NOT NULL DEFAULT FALSE,
    metadata BLOB NOT NULL DEFAULT '{}',
    errors BLOB NOT NULL DEFAULT '[]',
    tags BLOB NOT NULL DEFAULT '[]',
    periodic_id TEXT,
    progress REAL NOT NULL DEFAULT 0,
    output BLOB
);
CREATE INDEX jobs_claim_idx ON jobs (state, queue, priority, scheduled_at, id);
CREATE INDEX jobs_periodic_idx ON jobs (periodic_id);

CREATE TABLE job_queues (
    name TEXT PRIMARY KEY,
    paused_at TIMESTAMPTZ
);

CREATE TABLE periodic_jobs (
    id TEXT PRIMARY KEY,
    kind TEXT NOT NULL,
    args BLOB NOT NULL DEFAULT '{}',
    queue TEXT NOT NULL DEFAULT 'default',
    priority INTEGER NOT NULL DEFAULT 1,
    max_attempts INTEGER NOT NULL DEFAULT 25,
    tags BLOB NOT NULL DEFAULT '[]',
    cron_expression TEXT NOT NULL,
    cron_timezone TEXT NOT NULL DEFAULT 'UTC',
    next_run_at TIMESTAMPTZ NOT NULL,
    paused_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT (td_now()),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT (td_now())
);
