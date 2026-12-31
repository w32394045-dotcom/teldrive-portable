package database_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/tgdrive/teldrive/v2/internal/db/sqlcgen"
	"github.com/tgdrive/teldrive/v2/internal/dbtypes"
)

// Exercise the SQLite dialect of the most intricate queries with real rows:
// this catches placeholder order mistakes, forced column types and recursive
// CTE problems that fakes cannot see.
func TestCoreQueriesAgainstSQLite(t *testing.T) {
	pool, _ := openTestDB(t)
	ctx := context.Background()
	q := sqlcgen.New(pool)
	now := time.Now().UTC().Truncate(time.Microsecond)

	for _, id := range []int64{10, 20} {
		if _, err := q.UpsertUser(ctx, sqlcgen.UpsertUserParams{UserID: id, DisplayName: dbtypes.Text("user"), Premium: false}); err != nil {
			t.Fatalf("UpsertUser %d: %v", id, err)
		}
	}
	// Channels and storage statistics.
	if _, err := q.UpsertDiscoveredChannel(ctx, sqlcgen.UpsertDiscoveredChannelParams{ChannelID: 500, UserID: 10, Name: "main"}); err != nil {
		t.Fatalf("UpsertDiscoveredChannel: %v", err)
	}
	if _, err := q.SelectChannel(ctx, sqlcgen.SelectChannelParams{UserID: 10, ChannelID: 500}); err != nil {
		t.Fatalf("SelectChannel: %v", err)
	}

	// Folder tree: /docs, /docs/notes.txt, /docs/sub, /docs/sub/a.pdf
	docsID, subID := uuid.New(), uuid.New()
	docs, err := q.CreateFolder(ctx, sqlcgen.CreateFolderParams{ID: dbtypes.UUID(docsID), UserID: 10, Name: "docs", ModTime: dbtypes.Time(now)})
	if err != nil {
		t.Fatalf("CreateFolder docs: %v", err)
	}
	if _, err := q.CreateFolder(ctx, sqlcgen.CreateFolderParams{ID: dbtypes.UUID(subID), UserID: 10, ParentID: dbtypes.UUID(docsID), Name: "sub", ModTime: dbtypes.Time(now)}); err != nil {
		t.Fatalf("CreateFolder sub: %v", err)
	}
	noteID, pdfID := uuid.New(), uuid.New()
	for _, f := range []struct {
		id, parent uuid.UUID
		name, mime string
		size       int64
	}{
		{noteID, docsID, "notes.txt", "text/plain", 12},
		{pdfID, subID, "a.pdf", "application/pdf", 345},
	} {
		if _, err := q.InsertCopiedFile(ctx, sqlcgen.InsertCopiedFileParams{
			ID: dbtypes.UUID(f.id), UserID: 10, ParentID: dbtypes.UUID(f.parent), Name: f.name,
			Kind: dbtypes.FileKindFile, MimeType: dbtypes.Text(f.mime), Size: dbtypes.Int8(f.size),
			Encryption: false, ModTime: dbtypes.Time(now),
		}); err != nil {
			t.Fatalf("InsertCopiedFile %s: %v", f.name, err)
		}
	}

	// ListFiles: root, then folder listing, kind filter.
	root, err := q.ListFiles(ctx, sqlcgen.ListFilesParams{UserID: 10, Status: dbtypes.FileStatusActive, PageSize: 50})
	if err != nil || len(root) != 1 || root[0].Name != "docs" {
		t.Fatalf("ListFiles root = %d err=%v", len(root), err)
	}
	children, err := q.ListFiles(ctx, sqlcgen.ListFilesParams{UserID: 10, ParentID: docs.ParentID, Status: dbtypes.FileStatusActive, PageSize: 50})
	if err != nil {
		t.Fatalf("ListFiles with null parent: %v", err)
	}
	_ = children
	docsChildren, err := q.ListFiles(ctx, sqlcgen.ListFilesParams{UserID: 10, ParentID: docs.ID, Status: dbtypes.FileStatusActive, Kind: sqlcgen.NullFileKind{FileKind: sqlcgen.FileKindFile, Valid: true}, PageSize: 50})
	if err != nil || len(docsChildren) != 1 || docsChildren[0].Name != "notes.txt" {
		t.Fatalf("ListFiles docs children = %+v err=%v", docsChildren, err)
	}

	// Advanced list with ID cursor over the whole drive and category filter.
	all, err := q.ListFilesAdvanced(ctx, sqlcgen.ListFilesAdvancedParams{UserID: 10, Scope: "drive", Status: dbtypes.FileStatusActive, SortBy: "id", SortOrder: "asc", PageSize: 100})
	if err != nil || len(all) != 4 {
		t.Fatalf("ListFilesAdvanced drive = %d err=%v", len(all), err)
	}
	images, err := q.ListFilesAdvanced(ctx, sqlcgen.ListFilesAdvancedParams{UserID: 10, Scope: "drive", Status: dbtypes.FileStatusActive, Categories: []string{"image"}, SortBy: "id", SortOrder: "asc", PageSize: 100})
	if err != nil || len(images) != 0 {
		t.Fatalf("ListFilesAdvanced images = %d err=%v", len(images), err)
	}
	texts, err := q.ListFilesAdvanced(ctx, sqlcgen.ListFilesAdvancedParams{UserID: 10, Scope: "drive", Status: dbtypes.FileStatusActive, Categories: []string{"document"}, SortBy: "name", SortOrder: "asc", PageSize: 100})
	if err != nil || len(texts) != 2 {
		t.Fatalf("ListFilesAdvanced documents = %d err=%v", len(texts), err)
	}
	byName, err := q.ListFilesAdvanced(ctx, sqlcgen.ListFilesAdvancedParams{UserID: 10, Scope: "drive", Status: dbtypes.FileStatusActive, Search: dbtypes.Text("notes"), SearchType: "text", SortBy: "name", SortOrder: "asc", PageSize: 100})
	if err != nil || len(byName) != 1 || byName[0].Name != "notes.txt" {
		t.Fatalf("ListFilesAdvanced search = %d err=%v", len(byName), err)
	}
	folderScope, err := q.ListFilesAdvanced(ctx, sqlcgen.ListFilesAdvancedParams{UserID: 10, Scope: "folder", ParentID: docs.ID, Status: dbtypes.FileStatusActive, SortBy: "name", SortOrder: "asc", PageSize: 100})
	if err != nil || len(folderScope) != 2 {
		t.Fatalf("ListFilesAdvanced folder scope = %d err=%v", len(folderScope), err)
	}

	// Parent paths for both leaves.
	paths, err := q.ListFileParentPaths(ctx, sqlcgen.ListFileParentPathsParams{UserID: 10, FileIds: []pgtype.UUID{dbtypes.UUID(pdfID), dbtypes.UUID(noteID)}})
	if err != nil || len(paths) != 2 {
		t.Fatalf("ListFileParentPaths = %d err=%v", len(paths), err)
	}
	got := map[string]string{}
	for _, row := range paths {
		id, _ := dbtypes.GoogleUUID(row.FileID)
		got[id.String()] = row.ParentPath
	}
	if got[pdfID.String()] != "/docs/sub" || got[noteID.String()] != "/docs" {
		t.Fatalf("parent paths = %v", got)
	}

	// Ancestors, subtree ids, subtree rows.
	ancestors, err := q.ListFileAncestorIDs(ctx, sqlcgen.ListFileAncestorIDsParams{FileID: dbtypes.UUID(pdfID), UserID: 10})
	if err != nil || len(ancestors) != 3 {
		t.Fatalf("ancestors = %d err=%v", len(ancestors), err)
	}
	subtreeIDs, err := q.ListFileSubtreeIDs(ctx, sqlcgen.ListFileSubtreeIDsParams{FileID: dbtypes.UUID(docsID), UserID: 10})
	if err != nil || len(subtreeIDs) != 4 {
		t.Fatalf("subtree ids = %d err=%v", len(subtreeIDs), err)
	}
	subtreeRows, err := q.LoadFileSubtree(ctx, sqlcgen.LoadFileSubtreeParams{RootID: dbtypes.UUID(docsID), UserID: 10})
	if err != nil || len(subtreeRows) != 4 || subtreeRows[0].Name != "docs" || subtreeRows[0].Kind != string(dbtypes.FileKindFolder) {
		t.Fatalf("LoadFileSubtree = %d err=%v", len(subtreeRows), err)
	}

	// Trash and restore subtree, including share revocation.
	if _, err := q.CreateFileShare(ctx, sqlcgen.CreateFileShareParams{
		ID: dbtypes.UUID(uuid.New()), FileID: dbtypes.UUID(pdfID), OwnerID: 10, TokenPrefix: "abc",
		TokenHash: []byte("hash"), Permission: dbtypes.SharePermissionRead,
	}); err != nil {
		t.Fatalf("CreateFileShare: %v", err)
	}
	trashed, err := q.TrashFileSubtrees(ctx, sqlcgen.TrashFileSubtreesParams{UserID: 10, FileIds: []pgtype.UUID{dbtypes.UUID(docsID)}})
	if err != nil || len(trashed) != 4 {
		t.Fatalf("TrashFileSubtrees = %d err=%v", len(trashed), err)
	}
	if err := q.RevokeSharesForFileSubtrees(ctx, sqlcgen.RevokeSharesForFileSubtreesParams{UserID: 10, FileIds: []pgtype.UUID{dbtypes.UUID(docsID)}}); err != nil {
		t.Fatalf("RevokeSharesForFileSubtrees: %v", err)
	}
	restored, err := q.RestoreFileSubtree(ctx, sqlcgen.RestoreFileSubtreeParams{UserID: 10, FileID: dbtypes.UUID(docsID)})
	if err != nil || len(restored) != 4 {
		t.Fatalf("RestoreFileSubtree = %d err=%v", len(restored), err)
	}

	// Access resolution: owner gets edit on every file through the manual query.
	resolved, err := q.ResolveFileAccessMany(ctx, sqlcgen.ResolveFileAccessManyParams{
		FileIds: []pgtype.UUID{dbtypes.UUID(pdfID), dbtypes.UUID(noteID)}, ActorID: 10, RequireEdit: true,
	})
	if err != nil || len(resolved) != 2 {
		t.Fatalf("ResolveFileAccessMany = %d err=%v", len(resolved), err)
	}
	for _, row := range resolved {
		if !row.Owned || row.Permission != dbtypes.SharePermissionEdit || row.OwnerID != 10 {
			t.Fatalf("unexpected resolution: %+v", row)
		}
	}
	if _, err := q.CreateFileAccessGrant(ctx, sqlcgen.CreateFileAccessGrantParams{
		ID: dbtypes.UUID(uuid.New()), FileID: dbtypes.UUID(pdfID), OwnerID: 10, GranteeID: 20,
		Permission: dbtypes.SharePermissionRead,
	}); err != nil {
		t.Fatalf("CreateFileAccessGrant: %v", err)
	}
	shared, err := q.ResolveFileAccessMany(ctx, sqlcgen.ResolveFileAccessManyParams{
		FileIds: []pgtype.UUID{dbtypes.UUID(pdfID)}, ActorID: 20, RequireEdit: false,
	})
	if err != nil || len(shared) != 1 || shared[0].Owned || shared[0].Permission != dbtypes.SharePermissionRead {
		t.Fatalf("shared resolution = %+v err=%v", shared, err)
	}

	// Statistics.
	drive, err := q.GetDriveStatistics(ctx, 10)
	if err != nil || drive.TotalFiles != 2 || drive.TotalFolders != 2 || dbtypes.Int64(drive.TotalBytes) != 357 {
		t.Fatalf("GetDriveStatistics = %+v err=%v", drive, err)
	}
	totals, err := q.GetStorageDashboardTotals(ctx, 10)
	if err != nil || dbtypes.Int64(totals.LogicalBytes) != 357 || totals.ActiveFiles != 2 {
		t.Fatalf("GetStorageDashboardTotals = %+v err=%v", totals, err)
	}
	categories, err := q.ListFileCategoryStatistics(ctx, 10)
	if err != nil || len(categories) == 0 {
		t.Fatalf("ListFileCategoryStatistics = %v err=%v", categories, err)
	}
	growth, err := q.ListStorageGrowth(ctx, 10)
	if err != nil || len(growth) != 30 {
		t.Fatalf("ListStorageGrowth rows = %d err=%v", len(growth), err)
	}
	stats, err := q.ListUploadDailyStatistics(ctx, sqlcgen.ListUploadDailyStatisticsParams{Days: 7, UserID: 10})
	if err != nil || len(stats) != 7 {
		t.Fatalf("ListUploadDailyStatistics rows = %d err=%v", len(stats), err)
	}

	// Upload sessions, parts and resumable lookup.
	uploadID := uuid.New()
	session, err := q.CreateUploadSession(ctx, sqlcgen.CreateUploadSessionParams{
		ID: dbtypes.UUID(uploadID), UserID: 10, Name: "big.bin", ExpectedSize: 100, ModTime: dbtypes.Time(now),
		Encryption: false, ConflictPolicy: dbtypes.NameConflictPolicyReplace, PartSize: 50, ExpiresAt: dbtypes.Time(now.Add(time.Hour)),
	})
	if err != nil || session.State != dbtypes.UploadStateOpen {
		t.Fatalf("CreateUploadSession: %+v err=%v", session, err)
	}
	resumable, err := q.FindResumableUploadSessions(ctx, sqlcgen.FindResumableUploadSessionsParams{
		UserID: 10, ParentID: session.ParentID, Name: "big.bin", ExpectedSize: 100, Encryption: false, ConflictPolicy: dbtypes.NameConflictPolicyReplace,
		MimeType: session.MimeType, HasModTime: true, ModTime: session.ModTime,
	})
	if err != nil || len(resumable) != 1 {
		t.Fatalf("FindResumableUploadSessions = %d err=%v", len(resumable), err)
	}
	lease := uuid.New()
	if _, err := q.ClaimUploadPart(ctx, sqlcgen.ClaimUploadPartParams{
		UploadID: dbtypes.UUID(uploadID), PartNo: 1, ChannelID: 500, PlainSize: 50,
		LeaseToken: dbtypes.UUID(lease), LeaseExpiresAt: dbtypes.Time(now.Add(time.Minute)),
	}); err != nil {
		t.Fatalf("ClaimUploadPart: %v", err)
	}
	stored, err := q.MarkUploadPartStored(ctx, sqlcgen.MarkUploadPartStoredParams{
		MessageID: dbtypes.Int8(9001), StoredSize: dbtypes.Int8(48), UploadID: dbtypes.UUID(uploadID), PartNo: 1, LeaseToken: dbtypes.UUID(lease),
	})
	if err != nil || stored.State != dbtypes.UploadPartStateStored {
		t.Fatalf("MarkUploadPartStored: %+v err=%v", stored, err)
	}
	summary, err := q.GetStoredUploadPartSummary(ctx, dbtypes.UUID(uploadID))
	if err != nil || summary.PartCount != 1 || dbtypes.Int64(summary.PlainSize) != 50 {
		t.Fatalf("GetStoredUploadPartSummary = %+v err=%v", summary, err)
	}
	listed, err := q.ListUploadPartsByUploadIDs(ctx, []pgtype.UUID{dbtypes.UUID(uploadID)})
	if err != nil || len(listed) != 1 {
		t.Fatalf("ListUploadPartsByUploadIDs = %d err=%v", len(listed), err)
	}

	// Sessions list with keyset cursor and API key lifecycle.
	sessions, err := q.ListSessions(ctx, sqlcgen.ListSessionsParams{UserID: 10, PageSize: 10})
	if err != nil || len(sessions) != 0 {
		t.Fatalf("ListSessions = %d err=%v", len(sessions), err)
	}
	keyID := uuid.New()
	if _, err := q.CreateAPIKey(ctx, sqlcgen.CreateAPIKeyParams{ID: dbtypes.UUID(keyID), UserID: 10, Name: "k", KeyPrefix: "pr", SecretHash: []byte("secret")}); err != nil {
		t.Fatalf("CreateAPIKey: %v", err)
	}
	keys, err := q.ListAPIKeys(ctx, sqlcgen.ListAPIKeysParams{UserID: 10, PageSize: 10})
	if err != nil || len(keys) != 1 {
		t.Fatalf("ListAPIKeys = %d err=%v", len(keys), err)
	}
	found, err := q.GetActiveAPIKeyByHash(ctx, []byte("secret"))
	if err != nil || found.Name != "k" {
		t.Fatalf("GetActiveAPIKeyByHash err=%v", err)
	}

	// Events emitted by triggers, with and without type filtering.
	eventsAll, err := q.ListUserEventsAfter(ctx, sqlcgen.ListUserEventsAfterParams{UserID: 10, AfterID: 0, EventTypesEmpty: int64(1), EventLimit: 100})
	if err != nil || len(eventsAll) == 0 {
		t.Fatalf("ListUserEventsAfter all = %d err=%v", len(eventsAll), err)
	}
	eventsFiltered, err := q.ListUserEventsAfter(ctx, sqlcgen.ListUserEventsAfterParams{UserID: 10, AfterID: 0, EventTypesEmpty: int64(0), EventTypes: []string{"file.trashed"}, EventLimit: 100})
	if err != nil || len(eventsFiltered) == 0 {
		t.Fatalf("ListUserEventsAfter filtered = %d err=%v", len(eventsFiltered), err)
	}
	for _, event := range eventsFiltered {
		if event.EventType != "file.trashed" {
			t.Fatalf("unexpected filtered event %q", event.EventType)
		}
	}
	state, err := q.GetUserEventCursorState(ctx, sqlcgen.GetUserEventCursorStateParams{CursorUserID: 10, AfterID: eventsAll[len(eventsAll)-1].ID})
	if err != nil || state.CursorExists != 1 || state.LastEventID == 0 {
		t.Fatalf("GetUserEventCursorState = %+v err=%v", state, err)
	}
}
