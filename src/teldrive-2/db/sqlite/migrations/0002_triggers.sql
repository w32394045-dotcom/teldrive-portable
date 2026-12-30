-- Triggers that keep the replayable user event log in sync with the catalog.
-- These replace the PostgreSQL PL/pgSQL functions from migration 000003.

CREATE TRIGGER user_events_stream_state_after_insert
AFTER INSERT ON user_events
FOR EACH ROW
BEGIN
    UPDATE user_event_stream_state
       SET last_event_id = NEW.id,
           updated_at = td_now()
     WHERE user_id = NEW.user_id;
    INSERT INTO user_event_stream_state (user_id, last_event_id, updated_at)
    SELECT NEW.user_id, NEW.id, td_now()
     WHERE NOT EXISTS (SELECT 1 FROM user_event_stream_state WHERE user_id = NEW.user_id);
END;

CREATE TRIGGER files_emit_event_after_insert
AFTER INSERT ON files
FOR EACH ROW
BEGIN
    INSERT INTO user_events (user_id, event_type, resource_type, resource_id, generation, payload)
    VALUES (NEW.user_id, 'file.created', 'file', NEW.id, NEW.generation,
            json_object('parentId', NEW.parent_id, 'name', NEW.name, 'kind', NEW.kind, 'status', NEW.status));
END;

CREATE TRIGGER files_emit_event_after_update
AFTER UPDATE ON files
FOR EACH ROW
WHEN OLD.parent_id IS NOT NEW.parent_id
  OR OLD.name IS NOT NEW.name
  OR OLD.kind IS NOT NEW.kind
  OR OLD.mime_type IS NOT NEW.mime_type
  OR OLD.size IS NOT NEW.size
  OR OLD.hash_algorithm IS NOT NEW.hash_algorithm
  OR OLD.hash_value IS NOT NEW.hash_value
  OR OLD.encryption IS NOT NEW.encryption
  OR OLD.encryption_key_version IS NOT NEW.encryption_key_version
  OR OLD.status IS NOT NEW.status
  OR OLD.mod_time IS NOT NEW.mod_time
  OR OLD.generation IS NOT NEW.generation
  OR OLD.deleted_at IS NOT NEW.deleted_at
BEGIN
    INSERT INTO user_events (user_id, event_type, resource_type, resource_id, generation, payload)
    VALUES (NEW.user_id,
            CASE
                WHEN OLD.status IS NOT NEW.status AND NEW.status = 'trashed' THEN 'file.trashed'
                WHEN OLD.status IS NOT NEW.status AND NEW.status = 'deletion_pending' THEN 'file.deletion_pending'
                WHEN OLD.status IS NOT NEW.status AND NEW.status = 'active' THEN 'file.restored'
                ELSE 'file.updated'
            END,
            'file', NEW.id, NEW.generation,
            json_object('parentId', NEW.parent_id, 'name', NEW.name, 'kind', NEW.kind, 'status', NEW.status));
END;

CREATE TRIGGER files_emit_event_after_delete
AFTER DELETE ON files
FOR EACH ROW
BEGIN
    INSERT INTO user_events (user_id, event_type, resource_type, resource_id, generation, payload)
    VALUES (OLD.user_id, 'file.purged', 'file', OLD.id, OLD.generation,
            json_object('parentId', OLD.parent_id, 'name', OLD.name, 'kind', OLD.kind, 'status', OLD.status));
END;

CREATE TRIGGER upload_sessions_emit_event_after_insert
AFTER INSERT ON upload_sessions
FOR EACH ROW
BEGIN
    INSERT INTO user_events (user_id, event_type, resource_type, resource_id, generation, payload)
    VALUES (NEW.user_id, 'upload.created', 'upload', NEW.id, NULL,
            json_object('state', NEW.state, 'fileId', NEW.file_id, 'name', NEW.name));
END;

CREATE TRIGGER upload_sessions_emit_event_after_update
AFTER UPDATE OF state ON upload_sessions
FOR EACH ROW
WHEN OLD.state IS NOT NEW.state
BEGIN
    INSERT INTO user_events (user_id, event_type, resource_type, resource_id, generation, payload)
    VALUES (NEW.user_id, 'upload.' || NEW.state, 'upload', NEW.id, NULL,
            json_object('state', NEW.state, 'fileId', NEW.file_id, 'name', NEW.name));
END;

CREATE TRIGGER file_shares_emit_event_after_insert
AFTER INSERT ON file_shares
FOR EACH ROW
BEGIN
    INSERT INTO user_events (user_id, event_type, resource_type, resource_id, generation, payload)
    VALUES (NEW.owner_id, 'share.created', 'share', NEW.id, NULL,
            json_object('fileId', NEW.file_id, 'expiresAt', NEW.expires_at, 'revokedAt', NEW.revoked_at));
END;

CREATE TRIGGER file_shares_emit_event_after_update
AFTER UPDATE ON file_shares
FOR EACH ROW
WHEN OLD.password_hash IS NOT NEW.password_hash
  OR OLD.expires_at IS NOT NEW.expires_at
  OR OLD.max_downloads IS NOT NEW.max_downloads
  OR OLD.revoked_at IS NOT NEW.revoked_at
BEGIN
    INSERT INTO user_events (user_id, event_type, resource_type, resource_id, generation, payload)
    VALUES (NEW.owner_id,
            CASE WHEN OLD.revoked_at IS NULL AND NEW.revoked_at IS NOT NULL THEN 'share.revoked' ELSE 'share.updated' END,
            'share', NEW.id, NULL,
            json_object('fileId', NEW.file_id, 'expiresAt', NEW.expires_at, 'revokedAt', NEW.revoked_at));
END;

CREATE TRIGGER file_shares_emit_event_after_delete
AFTER DELETE ON file_shares
FOR EACH ROW
BEGIN
    INSERT INTO user_events (user_id, event_type, resource_type, resource_id, generation, payload)
    VALUES (OLD.owner_id, 'share.deleted', 'share', OLD.id, NULL,
            json_object('fileId', OLD.file_id, 'expiresAt', OLD.expires_at, 'revokedAt', OLD.revoked_at));
END;

CREATE TRIGGER channels_emit_event_after_insert
AFTER INSERT ON channels
FOR EACH ROW
BEGIN
    INSERT INTO user_events (user_id, event_type, resource_type, resource_id, generation, payload)
    VALUES (NEW.user_id, 'channel.created', 'channel', CAST(NEW.channel_id AS TEXT), NULL,
            json_object('name', NEW.name, 'selected', json(CASE WHEN NEW.selected THEN 'true' ELSE 'false' END), 'health', NEW.health));
END;

CREATE TRIGGER channels_emit_event_after_update
AFTER UPDATE ON channels
FOR EACH ROW
WHEN OLD.name IS NOT NEW.name OR OLD.selected IS NOT NEW.selected OR OLD.health IS NOT NEW.health
BEGIN
    INSERT INTO user_events (user_id, event_type, resource_type, resource_id, generation, payload)
    VALUES (NEW.user_id, 'channel.updated', 'channel', CAST(NEW.channel_id AS TEXT), NULL,
            json_object('name', NEW.name, 'selected', json(CASE WHEN NEW.selected THEN 'true' ELSE 'false' END), 'health', NEW.health));
END;

CREATE TRIGGER channels_emit_event_after_delete
AFTER DELETE ON channels
FOR EACH ROW
BEGIN
    INSERT INTO user_events (user_id, event_type, resource_type, resource_id, generation, payload)
    VALUES (OLD.user_id, 'channel.deleted', 'channel', CAST(OLD.channel_id AS TEXT), NULL,
            json_object('name', OLD.name, 'selected', json(CASE WHEN OLD.selected THEN 'true' ELSE 'false' END), 'health', OLD.health));
END;
