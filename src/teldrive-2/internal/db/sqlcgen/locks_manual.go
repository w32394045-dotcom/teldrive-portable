// Handwritten companion replacing the PostgreSQL advisory-lock queries.
//
// SQLite has a single writer per database, so transaction-scoped locks are
// unnecessary: every write transaction is already serialised by the writer
// pool. Session-scoped locks (used to serialise long multi-transaction flows
// such as resource allocation and flow verification) are implemented as
// in-process semaphores keyed by the same numeric lock id.

package sqlcgen

import (
	"context"
	"sync"
)

type advisoryEntry struct {
	token chan struct{}
}

var advisoryLockTable = struct {
	mu      sync.Mutex
	entries map[int64]*advisoryEntry
}{entries: map[int64]*advisoryEntry{}}

func advisoryEntryFor(lockID int64) *advisoryEntry {
	advisoryLockTable.mu.Lock()
	defer advisoryLockTable.mu.Unlock()
	entry := advisoryLockTable.entries[lockID]
	if entry == nil {
		entry = &advisoryEntry{token: make(chan struct{}, 1)}
		entry.token <- struct{}{}
		advisoryLockTable.entries[lockID] = entry
	}
	return entry
}

// AcquireAdvisoryLock blocks until the in-process lock is free or ctx ends.
func (q *Queries) AcquireAdvisoryLock(ctx context.Context, lockID int64) error {
	entry := advisoryEntryFor(lockID)
	select {
	case <-entry.token:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// ReleaseAdvisoryLock releases a lock previously acquired by this process.
func (q *Queries) ReleaseAdvisoryLock(ctx context.Context, lockID int64) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	entry := advisoryEntryFor(lockID)
	select {
	case entry.token <- struct{}{}:
		return true, nil
	default:
		return false, nil
	}
}

// TryAdvisoryLock acquires the lock without blocking.
func (q *Queries) TryAdvisoryLock(ctx context.Context, lockID int64) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	entry := advisoryEntryFor(lockID)
	select {
	case <-entry.token:
		return true, nil
	default:
		return false, nil
	}
}

type TryAdvisoryLocksRow struct {
	LockID int64 `json:"lock_id"`
	Locked bool  `json:"locked"`
}

// TryAdvisoryLocks attempts each lock in order and reports which were taken.
func (q *Queries) TryAdvisoryLocks(ctx context.Context, lockIDs []int64) ([]*TryAdvisoryLocksRow, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	items := make([]*TryAdvisoryLocksRow, 0, len(lockIDs))
	for _, lockID := range lockIDs {
		entry := advisoryEntryFor(lockID)
		locked := false
		select {
		case <-entry.token:
			locked = true
		default:
		}
		items = append(items, &TryAdvisoryLocksRow{LockID: lockID, Locked: locked})
	}
	return items, nil
}

// AcquireAdvisoryTransactionLock is a no-op: the single writer connection
// already serialises transactions.
func (q *Queries) AcquireAdvisoryTransactionLock(ctx context.Context, lockID int64) error {
	return ctx.Err()
}

// AcquireUserBootstrapLock is a no-op for the same reason.
func (q *Queries) AcquireUserBootstrapLock(ctx context.Context) error {
	return ctx.Err()
}

// ReleaseAdvisoryLocks drops the given locks; used by callers that previously
// called pg_advisory_unlock_all on a dedicated connection.
func (q *Queries) ReleaseAdvisoryLocks(ctx context.Context, lockIDs []int64) {
	for _, lockID := range lockIDs {
		_, _ = q.ReleaseAdvisoryLock(ctx, lockID)
	}
}
