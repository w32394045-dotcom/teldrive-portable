// Handwritten companion to the sqlc-generated SQLite queries.
//
// The sqlc SQLite parser cannot analyse a few queries that use a recursive
// CTE as the source of an UPDATE, a LEFT JOIN inside the recursive term, or a
// dynamic category filter. They are implemented here against the same
// Queries.db handle so callers see the same methods, parameter structs and
// row types as before. Parameters are SQLite named parameters (:name), which
// keeps the many repeated references in these statements readable.

package sqlcgen

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/tgdrive/teldrive/v2/internal/dbtypes"
)

func named(name string, value any) any { return sql.Named(name, value) }

// uuidNames turns a slice of ids into named parameters (:id0, :id1, ...) and
// returns the argument list plus the SQL list for an IN (...) clause.
func uuidNames(prefix string, ids []pgtype.UUID) (string, []any) {
	if len(ids) == 0 {
		return "NULL", nil
	}
	holders := make([]string, 0, len(ids))
	args := make([]any, 0, len(ids))
	for i, id := range ids {
		name := fmt.Sprintf("%s%d", prefix, i)
		holders = append(holders, ":"+name)
		args = append(args, sql.Named(name, id))
	}
	return strings.Join(holders, ", "), args
}

func boolInt(v bool) int64 {
	if v {
		return 1
	}
	return 0
}

func scanFiles(ctx context.Context, db DBTX, query string, args ...any) ([]*File, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []*File{}
	for rows.Next() {
		var i File
		if err := rows.Scan(
			&i.ID, &i.UserID, &i.ParentID, &i.Name, &i.Kind, &i.MimeType, &i.Size,
			&i.HashAlgorithm, &i.HashValue, &i.Encryption, &i.EncryptionKeyVersion,
			&i.Status, &i.ModTime, &i.Generation, &i.CreatedAt, &i.UpdatedAt, &i.DeletedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, &i)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

type RestoreFileSubtreeParams struct {
	UserID int64       `json:"user_id"`
	FileID pgtype.UUID `json:"file_id"`
}

type TrashFileSubtreesParams struct {
	UserID  int64         `json:"user_id"`
	FileIds []pgtype.UUID `json:"file_ids"`
}

type RevokeSharesForFileSubtreesParams struct {
	UserID  int64         `json:"user_id"`
	FileIds []pgtype.UUID `json:"file_ids"`
}

type MarkFileSubtreeDeletionPendingParams struct {
	UserID int64       `json:"user_id"`
	FileID pgtype.UUID `json:"file_id"`
}

type MarkFileSubtreesDeletionPendingParams struct {
	UserID  int64         `json:"user_id"`
	FileIds []pgtype.UUID `json:"file_ids"`
}

type RevokeSharesForFileSubtreeParams struct {
	UserID int64       `json:"user_id"`
	FileID pgtype.UUID `json:"file_id"`
}

type QueueFileSubtreePurgeParams struct {
	UserID int64       `json:"user_id"`
	FileID pgtype.UUID `json:"file_id"`
}

const restoreFileSubtreeSQL = `-- name: RestoreFileSubtree :many
WITH RECURSIVE target AS (
  SELECT root.id
  FROM files root
  WHERE root.id = :file_id
    AND root.user_id = :user_id
    AND root.status = 'trashed'
    AND (
      root.parent_id IS NULL
      OR EXISTS (
        SELECT 1
        FROM files parent
        WHERE parent.id = root.parent_id
          AND parent.user_id = root.user_id
          AND parent.status = 'active'
      )
    )
  UNION ALL
  SELECT child.id
  FROM files child
  JOIN target parent ON child.parent_id = parent.id
  WHERE child.user_id = :user_id
    AND child.status = 'trashed'
)
UPDATE files
SET status = 'active',
    deleted_at = NULL,
    generation = generation + 1,
    updated_at = td_now()
WHERE files.user_id = :user_id
  AND files.id IN (SELECT target.id FROM target)
RETURNING *`

func (q *Queries) RestoreFileSubtree(ctx context.Context, arg RestoreFileSubtreeParams) ([]*File, error) {
	return scanFiles(ctx, q.db, restoreFileSubtreeSQL, named("file_id", arg.FileID), named("user_id", arg.UserID))
}

const trashFileSubtreesSQL = `-- name: TrashFileSubtrees :many
WITH RECURSIVE target AS (
  SELECT root.id
  FROM files root
  WHERE root.user_id = :user_id
    AND root.id IN (%s)
    AND root.status = 'active'
  UNION
  SELECT child.id
  FROM files child
  JOIN target parent ON child.parent_id = parent.id
  WHERE child.user_id = :user_id
    AND child.status = 'active'
)
UPDATE files
SET status = 'trashed',
    deleted_at = td_now(),
    generation = generation + 1,
    updated_at = td_now()
WHERE files.user_id = :user_id
  AND files.id IN (SELECT target.id FROM target)
RETURNING *`

func (q *Queries) TrashFileSubtrees(ctx context.Context, arg TrashFileSubtreesParams) ([]*File, error) {
	in, idArgs := uuidNames("id", arg.FileIds)
	query := strings.Replace(trashFileSubtreesSQL, "%s", in, 1)
	args := append([]any{named("user_id", arg.UserID)}, idArgs...)
	return scanFiles(ctx, q.db, query, args...)
}

const revokeSharesForFileSubtreesSQL = `-- name: RevokeSharesForFileSubtrees :exec
WITH RECURSIVE target AS (
  SELECT root.id FROM files root WHERE root.user_id = :user_id AND root.id IN (%s)
  UNION
  SELECT child.id FROM files child JOIN target parent ON child.parent_id = parent.id WHERE child.user_id = :user_id
)
UPDATE file_shares
SET revoked_at = COALESCE(file_shares.revoked_at, td_now())
WHERE file_shares.owner_id = :user_id
  AND file_shares.revoked_at IS NULL
  AND file_shares.file_id IN (SELECT target.id FROM target)`

func (q *Queries) RevokeSharesForFileSubtrees(ctx context.Context, arg RevokeSharesForFileSubtreesParams) error {
	in, idArgs := uuidNames("id", arg.FileIds)
	query := strings.Replace(revokeSharesForFileSubtreesSQL, "%s", in, 1)
	args := append([]any{named("user_id", arg.UserID)}, idArgs...)
	_, err := q.db.ExecContext(ctx, query, args...)
	return err
}

const markFileSubtreeDeletionPendingSQL = `-- name: MarkFileSubtreeDeletionPending :exec
WITH RECURSIVE target AS (
  SELECT root.id FROM files root WHERE root.id = :file_id AND root.user_id = :user_id AND root.status = 'active'
  UNION ALL
  SELECT child.id FROM files child JOIN target parent ON child.parent_id = parent.id WHERE child.user_id = :user_id AND child.status = 'active'
)
UPDATE files
SET status = 'deletion_pending',
    deleted_at = COALESCE(files.deleted_at, td_now()),
    generation = files.generation + 1,
    updated_at = td_now()
WHERE files.user_id = :user_id AND files.id IN (SELECT target.id FROM target)`

func (q *Queries) MarkFileSubtreeDeletionPending(ctx context.Context, arg MarkFileSubtreeDeletionPendingParams) error {
	_, err := q.db.ExecContext(ctx, markFileSubtreeDeletionPendingSQL, named("file_id", arg.FileID), named("user_id", arg.UserID))
	return err
}

const markFileSubtreesDeletionPendingSQL = `-- name: MarkFileSubtreesDeletionPending :exec
WITH RECURSIVE target AS (
  SELECT root.id
  FROM files AS root
  WHERE root.id IN (%s)
    AND root.user_id = :user_id
    AND root.status = 'active'
  UNION
  SELECT child.id
  FROM files AS child
  JOIN target AS parent ON child.parent_id = parent.id
  WHERE child.user_id = :user_id
    AND child.status = 'active'
)
UPDATE files
SET status = 'deletion_pending',
    deleted_at = COALESCE(files.deleted_at, td_now()),
    generation = files.generation + 1,
    updated_at = td_now()
WHERE files.user_id = :user_id
  AND files.id IN (SELECT target.id FROM target)`

func (q *Queries) MarkFileSubtreesDeletionPending(ctx context.Context, arg MarkFileSubtreesDeletionPendingParams) error {
	in, idArgs := uuidNames("id", arg.FileIds)
	query := strings.Replace(markFileSubtreesDeletionPendingSQL, "%s", in, 1)
	args := append([]any{named("user_id", arg.UserID)}, idArgs...)
	_, err := q.db.ExecContext(ctx, query, args...)
	return err
}

const revokeSharesForFileSubtreeSQL = `-- name: RevokeSharesForFileSubtree :exec
WITH RECURSIVE target AS (
  SELECT root.id FROM files root WHERE root.id = :file_id AND root.user_id = :user_id
  UNION ALL
  SELECT child.id FROM files child JOIN target parent ON child.parent_id = parent.id WHERE child.user_id = :user_id
)
UPDATE file_shares
SET revoked_at = COALESCE(file_shares.revoked_at, td_now())
WHERE file_shares.owner_id = :user_id
  AND file_shares.revoked_at IS NULL
  AND file_shares.file_id IN (SELECT target.id FROM target)`

func (q *Queries) RevokeSharesForFileSubtree(ctx context.Context, arg RevokeSharesForFileSubtreeParams) error {
	_, err := q.db.ExecContext(ctx, revokeSharesForFileSubtreeSQL, named("file_id", arg.FileID), named("user_id", arg.UserID))
	return err
}

const queueFileSubtreePurgeSQL = `-- name: QueueFileSubtreePurge :many
WITH RECURSIVE target AS (
  SELECT root.id
  FROM files root
  WHERE root.id = :file_id
    AND root.user_id = :user_id
    AND root.status = 'trashed'
  UNION ALL
  SELECT child.id
  FROM files child
  JOIN target parent ON child.parent_id = parent.id
  WHERE child.user_id = :user_id
)
UPDATE files
SET status = 'deletion_pending',
    deleted_at = COALESCE(files.deleted_at, td_now()),
    updated_at = td_now()
WHERE files.user_id = :user_id
  AND files.id IN (SELECT target.id FROM target)
RETURNING *`

func (q *Queries) QueueFileSubtreePurge(ctx context.Context, arg QueueFileSubtreePurgeParams) ([]*File, error) {
	return scanFiles(ctx, q.db, queueFileSubtreePurgeSQL, named("file_id", arg.FileID), named("user_id", arg.UserID))
}

type ListFileParentPathsParams struct {
	UserID  int64         `json:"user_id"`
	FileIds []pgtype.UUID `json:"file_ids"`
}

type ListFileParentPathsRow struct {
	FileID     pgtype.UUID `json:"file_id"`
	ParentPath string      `json:"parent_path"`
}

const listFileParentPathsSQL = `-- name: ListFileParentPaths :many
WITH RECURSIVE chain(listed_id, ancestor_id, name_path) AS (
  SELECT f.id, f.parent_id, ''
  FROM files f
  WHERE f.user_id = :user_id AND f.id IN (%s)
  UNION ALL
  SELECT c.listed_id, p.parent_id,
         CASE
           WHEN p.id IS NULL THEN c.name_path
           WHEN c.name_path = '' THEN p.name
           ELSE p.name || '/' || c.name_path
         END
  FROM chain c
  LEFT JOIN files p ON p.id = c.ancestor_id AND p.user_id = :user_id
  WHERE c.ancestor_id IS NOT NULL
)
SELECT listed_id AS file_id,
       CASE WHEN name_path = '' THEN '/' ELSE '/' || name_path END AS parent_path
FROM chain
WHERE ancestor_id IS NULL`

func (q *Queries) ListFileParentPaths(ctx context.Context, arg ListFileParentPathsParams) ([]*ListFileParentPathsRow, error) {
	in, idArgs := uuidNames("id", arg.FileIds)
	query := strings.Replace(listFileParentPathsSQL, "%s", in, 1)
	args := append([]any{named("user_id", arg.UserID)}, idArgs...)
	rows, err := q.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []*ListFileParentPathsRow{}
	for rows.Next() {
		var i ListFileParentPathsRow
		if err := rows.Scan(&i.FileID, &i.ParentPath); err != nil {
			return nil, err
		}
		items = append(items, &i)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

type ResolveFileAccessManyParams struct {
	FileIds     []pgtype.UUID `json:"file_ids"`
	ActorID     int64         `json:"actor_id"`
	RequireEdit bool          `json:"require_edit"`
}

type ResolveFileAccessManyRow struct {
	TargetFileID pgtype.UUID             `json:"target_file_id"`
	OwnerID      int64                   `json:"owner_id"`
	RootFileID   pgtype.UUID             `json:"root_file_id"`
	Permission   dbtypes.SharePermission `json:"permission"`
	Owned        bool                    `json:"owned"`
}

const resolveFileAccessManySQL = `-- name: ResolveFileAccessMany :many
WITH RECURSIVE ancestors AS (
  SELECT target.id AS target_file_id,
         target.id AS ancestor_file_id,
         target.parent_id,
         target.user_id AS owner_id
  FROM files AS target
  WHERE target.id IN (%s)
    AND target.status = 'active'
  UNION ALL
  SELECT ancestors.target_file_id,
         parent.id,
         parent.parent_id,
         ancestors.owner_id
  FROM files AS parent
  JOIN ancestors ON parent.id = ancestors.parent_id
  WHERE parent.user_id = ancestors.owner_id
), candidates AS (
  SELECT ancestors.target_file_id,
         ancestors.owner_id,
         ancestors.target_file_id AS root_file_id,
         'edit' AS permission,
         'true' AS owned,
         NULL AS grant_created_at
  FROM ancestors
  WHERE ancestors.target_file_id = ancestors.ancestor_file_id
    AND ancestors.owner_id = :actor_id
  UNION ALL
  SELECT ancestors.target_file_id,
         ancestors.owner_id,
         access_grant.file_id AS root_file_id,
         access_grant.permission,
         'false' AS owned,
         access_grant.created_at AS grant_created_at
  FROM ancestors
  JOIN file_access_grants AS access_grant
    ON access_grant.file_id = ancestors.ancestor_file_id
   AND access_grant.owner_id = ancestors.owner_id
  WHERE access_grant.grantee_id = :actor_id
    AND access_grant.revoked_at IS NULL
    AND (access_grant.expires_at IS NULL OR access_grant.expires_at > td_now())
    AND (NOT :require_edit OR access_grant.permission = 'edit')
), ranked AS (
  SELECT target_file_id, owner_id, root_file_id, permission, owned,
         ROW_NUMBER() OVER (
           PARTITION BY target_file_id
           ORDER BY CASE WHEN owned = 'true' THEN 1 ELSE 0 END DESC,
                    CASE WHEN permission = 'edit' THEN 1 ELSE 0 END DESC,
                    grant_created_at DESC
         ) AS rn
  FROM candidates
)
SELECT target_file_id, owner_id, root_file_id, permission, owned
FROM ranked
WHERE rn = 1`

func (q *Queries) ResolveFileAccessMany(ctx context.Context, arg ResolveFileAccessManyParams) ([]*ResolveFileAccessManyRow, error) {
	in, idArgs := uuidNames("id", arg.FileIds)
	query := strings.Replace(resolveFileAccessManySQL, "%s", in, 1)
	args := append([]any{named("actor_id", arg.ActorID), named("require_edit", boolInt(arg.RequireEdit))}, idArgs...)
	rows, err := q.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []*ResolveFileAccessManyRow{}
	for rows.Next() {
		var i ResolveFileAccessManyRow
		var owned string
		if err := rows.Scan(&i.TargetFileID, &i.OwnerID, &i.RootFileID, &i.Permission, &owned); err != nil {
			return nil, err
		}
		i.Owned = owned == "true" || owned == "1" || owned == "t"
		items = append(items, &i)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

// ListFilesAdvancedParams keeps the PostgreSQL-era field types so every caller
// and test compiles unchanged.
type ListFilesAdvancedParams struct {
	UserID         int64              `json:"user_id"`
	Scope          string             `json:"scope"`
	ParentID       pgtype.UUID        `json:"parent_id"`
	Status         dbtypes.FileStatus `json:"status"`
	Kind           NullFileKind       `json:"kind"`
	Search         pgtype.Text        `json:"search"`
	SearchType     string             `json:"search_type"`
	Categories     []string           `json:"categories"`
	UpdatedAfter   pgtype.Timestamptz `json:"updated_after"`
	UpdatedBefore  pgtype.Timestamptz `json:"updated_before"`
	AfterID        pgtype.UUID        `json:"after_id"`
	SortBy         string             `json:"sort_by"`
	AfterName      pgtype.Text        `json:"after_name"`
	SortOrder      string             `json:"sort_order"`
	AfterUpdatedAt pgtype.Timestamptz `json:"after_updated_at"`
	AfterSize      pgtype.Int8        `json:"after_size"`
	PageSize       int64              `json:"page_size"`
	ScopeFolder    pgtype.UUID        `json:"scope_folder"`
}

const listFilesAdvancedSQL = `-- name: ListFilesAdvanced :many
WITH RECURSIVE scope_files AS (
  SELECT root.id
  FROM files root
  WHERE :scope IN ('drive', 'recursive')
    AND :scope_folder IS NULL
    AND root.user_id = :user_id AND root.parent_id IS NULL
  UNION ALL
  SELECT child.id
  FROM files child
  JOIN files selected ON selected.id = :scope_folder
  WHERE :scope = 'recursive'
    AND selected.user_id = :user_id
    AND selected.kind = 'folder' AND selected.status = 'active'
    AND child.parent_id = selected.id AND child.user_id = :user_id
  UNION ALL
  SELECT child.id
  FROM files child
  JOIN scope_files parent ON child.parent_id = parent.id
  WHERE :scope IN ('drive', 'recursive')
    AND child.user_id = :user_id
)
SELECT f.*
FROM files f
WHERE f.user_id = :user_id
  AND (
    (:scope = 'folder' AND f.parent_id IS :parent_id)
    OR (:scope <> 'folder' AND f.id IN (SELECT id FROM scope_files))
    OR (
      :status = 'trashed'
      AND :parent_id IS NULL
      AND f.parent_id IS NOT NULL
      AND NOT EXISTS (
        SELECT 1
        FROM files parent
        WHERE parent.id = f.parent_id
          AND parent.user_id = f.user_id
          AND parent.status = 'trashed'
      )
    )
  )
  AND f.status = :status
  AND (:kind IS NULL OR f.kind = :kind)
  AND (
    :search IS NULL
    OR (:search_type = 'regex' AND td_regexp(:search, f.name))
    OR (
      :search_type = 'text'
      AND (
        td_similarity(f.name, :search) > 0.3
        OR f.name LIKE '%' || :search || '%'
      )
    )
  )
  AND (:all_categories = 1 OR (CASE
      WHEN f.kind = 'folder' THEN 'other'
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
    END) IN (%s))
  AND (:updated_after IS NULL OR f.updated_at >= :updated_after)
  AND (:updated_before IS NULL OR f.updated_at < :updated_before)
  AND (
    :after_id IS NULL
    OR (
      :sort_by = 'name'
      AND :after_name IS NOT NULL
      AND (
        (:sort_order = 'asc' AND (f.name > :after_name OR (f.name = :after_name AND f.id > :after_id)))
        OR (:sort_order = 'desc' AND (f.name < :after_name OR (f.name = :after_name AND f.id < :after_id)))
      )
    )
    OR (
      :sort_by = 'updatedAt'
      AND :after_updated_at IS NOT NULL
      AND (
        (:sort_order = 'asc' AND (f.updated_at > :after_updated_at OR (f.updated_at = :after_updated_at AND f.id > :after_id)))
        OR (:sort_order = 'desc' AND (f.updated_at < :after_updated_at OR (f.updated_at = :after_updated_at AND f.id < :after_id)))
      )
    )
    OR (
      :sort_by = 'size'
      AND :after_size IS NOT NULL
      AND (
        (:sort_order = 'asc' AND (COALESCE(f.size, -1) > :after_size OR (COALESCE(f.size, -1) = :after_size AND f.id > :after_id)))
        OR (:sort_order = 'desc' AND (COALESCE(f.size, -1) < :after_size OR (COALESCE(f.size, -1) = :after_size AND f.id < :after_id)))
      )
    )
    OR (
      :sort_by = 'id'
      AND (
        (:sort_order = 'asc' AND f.id > :after_id)
        OR (:sort_order = 'desc' AND f.id < :after_id)
      )
    )
  )
ORDER BY
  CASE WHEN :sort_by = 'name' AND :sort_order = 'asc' THEN f.name END ASC,
  CASE WHEN :sort_by = 'name' AND :sort_order = 'desc' THEN f.name END DESC,
  CASE WHEN :sort_by = 'updatedAt' AND :sort_order = 'asc' THEN f.updated_at END ASC,
  CASE WHEN :sort_by = 'updatedAt' AND :sort_order = 'desc' THEN f.updated_at END DESC,
  CASE WHEN :sort_by = 'size' AND :sort_order = 'asc' THEN COALESCE(f.size, -1) END ASC,
  CASE WHEN :sort_by = 'size' AND :sort_order = 'desc' THEN COALESCE(f.size, -1) END DESC,
  CASE WHEN :sort_by = 'id' AND :sort_order = 'asc' THEN f.id END ASC,
  CASE WHEN :sort_by = 'id' AND :sort_order = 'desc' THEN f.id END DESC,
  CASE WHEN :sort_order = 'asc' THEN f.id END ASC,
  CASE WHEN :sort_order = 'desc' THEN f.id END DESC
LIMIT :page_size`

var allFileCategories = []string{"image", "audio", "video", "document", "archive", "other"}

func (q *Queries) ListFilesAdvanced(ctx context.Context, arg ListFilesAdvancedParams) ([]*File, error) {
	allCategories := int64(0)
	if len(arg.Categories) == 0 {
		allCategories = 1
	}
	catHolders := make([]string, 0, len(arg.Categories))
	catArgs := make([]any, 0, len(arg.Categories))
	for i, category := range arg.Categories {
		name := fmt.Sprintf("cat%d", i)
		catHolders = append(catHolders, ":"+name)
		catArgs = append(catArgs, sql.Named(name, category))
	}
	in := "NULL"
	if len(catHolders) > 0 {
		in = strings.Join(catHolders, ", ")
	}
	query := strings.Replace(listFilesAdvancedSQL, "%s", in, 1)
	args := []any{
		named("user_id", arg.UserID),
		named("scope", arg.Scope),
		named("scope_folder", arg.ScopeFolder),
		named("parent_id", arg.ParentID),
		named("status", string(arg.Status)),
		named("kind", arg.Kind),
		named("search", arg.Search),
		named("search_type", arg.SearchType),
		named("all_categories", allCategories),
		named("updated_after", arg.UpdatedAfter),
		named("updated_before", arg.UpdatedBefore),
		named("after_id", arg.AfterID),
		named("sort_by", arg.SortBy),
		named("after_name", arg.AfterName),
		named("sort_order", arg.SortOrder),
		named("after_updated_at", arg.AfterUpdatedAt),
		named("after_size", arg.AfterSize),
		named("page_size", arg.PageSize),
	}
	args = append(args, catArgs...)
	return scanFiles(ctx, q.db, query, args...)
}

// ---------------------------------------------------------------------------
// Queries that sqlc's SQLite slice support cannot generate correctly:
//   * sqlc.slice followed by more parameters breaks its ?N numbering;
//   * the same slice used twice in one statement is only expanded once.
// They live here with named parameters instead.
// ---------------------------------------------------------------------------

type ListUserEventsAfterParams struct {
	UserID          int64       `json:"user_id"`
	AfterID         int64       `json:"after_id"`
	EventTypesEmpty interface{} `json:"event_types_empty"`
	EventTypes      []string    `json:"event_types"`
	EventLimit      int64       `json:"event_limit"`
}

func (q *Queries) ListUserEventsAfter(ctx context.Context, arg ListUserEventsAfterParams) ([]*UserEvent, error) {
	query := `SELECT id, user_id, event_type, resource_type, resource_id, generation, payload, occurred_at
		FROM user_events WHERE user_id = :user_id AND id > :after_id`
	args := []any{named("user_id", arg.UserID), named("after_id", arg.AfterID)}
	if len(arg.EventTypes) > 0 {
		holders := make([]string, 0, len(arg.EventTypes))
		for i, eventType := range arg.EventTypes {
			name := fmt.Sprintf("et%d", i)
			holders = append(holders, ":"+name)
			args = append(args, sql.Named(name, eventType))
		}
		query += " AND event_type IN (" + strings.Join(holders, ", ") + ")"
	}
	query += " ORDER BY id LIMIT :event_limit"
	args = append(args, named("event_limit", arg.EventLimit))
	rows, err := q.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []*UserEvent{}
	for rows.Next() {
		var i UserEvent
		var payload []byte
		if err := rows.Scan(&i.ID, &i.UserID, &i.EventType, &i.ResourceType, &i.ResourceID, &i.Generation, &payload, &i.OccurredAt); err != nil {
			return nil, err
		}
		i.Payload = json.RawMessage(payload)
		items = append(items, &i)
	}
	return items, rows.Err()
}

// ListRecentStorageActivityPayload is the SQLite-safe form of
// ListRecentStorageActivity. modernc's SQLite driver returns a JSON text
// column as a Go string; database/sql cannot scan that directly into
// json.RawMessage (which is why the generated method fails on any real event).
// Scanning through []byte first keeps the JSON payload intact and works on
// every driver. The dashboard calls this method instead of the generated one.
func (q *Queries) ListRecentStorageActivityPayload(ctx context.Context, arg ListRecentStorageActivityParams) ([]*ListRecentStorageActivityRow, error) {
	const query = `SELECT id, event_type, resource_type, resource_id, payload, occurred_at
		FROM user_events
		WHERE user_id = ?1
		  AND event_type IN (
		    'file.created', 'file.trashed', 'file.restored', 'file.purged',
		    'upload.completed', 'upload.aborted', 'upload.expired',
		    'share.created', 'share.deleted',
		    'channel.created', 'channel.updated', 'channel.deleted'
		  )
		ORDER BY id DESC
		LIMIT ?2`
	rows, err := q.db.QueryContext(ctx, query, arg.UserID, arg.ActivityLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []*ListRecentStorageActivityRow{}
	for rows.Next() {
		var item ListRecentStorageActivityRow
		var payload []byte
		if err := rows.Scan(
			&item.ID,
			&item.EventType,
			&item.ResourceType,
			&item.ResourceID,
			&payload,
			&item.OccurredAt,
		); err != nil {
			return nil, err
		}
		item.Payload = json.RawMessage(payload)
		items = append(items, &item)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

type ListReferencedMessageIDsParams struct {
	TargetChannelID int64   `json:"target_channel_id"`
	MessageIds      []int64 `json:"message_ids"`
}

func (q *Queries) ListReferencedMessageIDs(ctx context.Context, arg ListReferencedMessageIDsParams) ([]int64, error) {
	holders := make([]string, 0, len(arg.MessageIds))
	args := []any{named("channel", arg.TargetChannelID)}
	for i, id := range arg.MessageIds {
		name := fmt.Sprintf("mid%d", i)
		holders = append(holders, ":"+name)
		args = append(args, sql.Named(name, id))
	}
	inList := "NULL"
	if len(holders) > 0 {
		inList = strings.Join(holders, ", ")
	}
	query := fmt.Sprintf(`SELECT message_id FROM (
		SELECT fp.message_id FROM file_parts fp WHERE fp.channel_id = :channel AND fp.message_id IN (%s)
		UNION
		SELECT up.message_id FROM upload_parts up WHERE up.channel_id = :channel AND up.message_id IN (%s)
	) AS referenced_messages`, inList, inList)
	rows, err := q.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		items = append(items, id)
	}
	return items, rows.Err()
}

type DeleteFileCatalogRowsByIDsParams struct {
	FileIds []pgtype.UUID `json:"file_ids"`
	UserID  int64         `json:"user_id"`
}

func (q *Queries) DeleteFileCatalogRowsByIDs(ctx context.Context, arg DeleteFileCatalogRowsByIDsParams) (int64, error) {
	in, idArgs := uuidNames("id", arg.FileIds)
	query := `DELETE FROM files WHERE user_id = :user_id AND status = 'deletion_pending' AND id IN (` + in + `)`
	args := append([]any{named("user_id", arg.UserID)}, idArgs...)
	result, err := q.db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

type LoadFileSubtreesParams struct {
	RootIds []pgtype.UUID `json:"root_ids"`
	UserID  int64         `json:"user_id"`
}

type LoadFileSubtreesRow struct {
	ID                   pgtype.UUID        `json:"id"`
	UserID               int64              `json:"user_id"`
	ParentID             pgtype.UUID        `json:"parent_id"`
	Name                 string             `json:"name"`
	Kind                 string             `json:"kind"`
	MimeType             pgtype.Text        `json:"mime_type"`
	Size                 pgtype.Int8        `json:"size"`
	HashAlgorithm        pgtype.Text        `json:"hash_algorithm"`
	HashValue            pgtype.Text        `json:"hash_value"`
	Encryption           bool               `json:"encryption"`
	EncryptionKeyVersion pgtype.Int4        `json:"encryption_key_version"`
	Status               string             `json:"status"`
	ModTime              pgtype.Timestamptz `json:"mod_time"`
	Generation           int64              `json:"generation"`
	CreatedAt            pgtype.Timestamptz `json:"created_at"`
	UpdatedAt            pgtype.Timestamptz `json:"updated_at"`
	DeletedAt            pgtype.Timestamptz `json:"deleted_at"`
	Depth                int64              `json:"depth"`
}

func (q *Queries) LoadFileSubtrees(ctx context.Context, arg LoadFileSubtreesParams) ([]*LoadFileSubtreesRow, error) {
	in, idArgs := uuidNames("rid", arg.RootIds)
	query := `WITH RECURSIVE tree AS (
		SELECT f.*, 0 AS depth FROM files f WHERE f.user_id = :user_id AND f.id IN (` + in + `)
		UNION ALL
		SELECT child.*, tree.depth + 1 FROM files child JOIN tree ON child.parent_id = tree.id WHERE child.user_id = :user_id
	)
	SELECT id, user_id, parent_id, name, kind, mime_type, size, hash_algorithm, hash_value, encryption,
	       encryption_key_version, status, mod_time, generation, created_at, updated_at, deleted_at, depth
	FROM tree ORDER BY depth, id`
	args := append([]any{named("user_id", arg.UserID)}, idArgs...)
	rows, err := q.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []*LoadFileSubtreesRow{}
	for rows.Next() {
		var i LoadFileSubtreesRow
		if err := rows.Scan(&i.ID, &i.UserID, &i.ParentID, &i.Name, &i.Kind, &i.MimeType, &i.Size,
			&i.HashAlgorithm, &i.HashValue, &i.Encryption, &i.EncryptionKeyVersion, &i.Status,
			&i.ModTime, &i.Generation, &i.CreatedAt, &i.UpdatedAt, &i.DeletedAt, &i.Depth); err != nil {
			return nil, err
		}
		items = append(items, &i)
	}
	return items, rows.Err()
}
