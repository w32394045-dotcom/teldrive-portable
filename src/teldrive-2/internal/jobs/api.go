package jobs

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

var ErrInvalidCursor = errors.New("invalid job cursor")

type JobError struct {
	Attempt int
	At      time.Time
	Error   string
	Trace   string
}

type Job struct {
	ID          int64
	State       string
	Attempt     int
	MaxAttempts int
	AttemptedAt *time.Time
	CreatedAt   time.Time
	FinalizedAt *time.Time
	ScheduledAt time.Time
	Priority    int
	Kind        string
	Queue       string
	Args        map[string]json.RawMessage
	Metadata    map[string]json.RawMessage
	Output      json.RawMessage
	Errors      []JobError
	AttemptedBy []string
	Tags        []string
	LastError   string
}

func (j Job) UserID() (int64, bool) {
	raw, ok := j.Args["user_id"]
	if !ok {
		return 0, false
	}
	var userID int64
	if err := json.Unmarshal(raw, &userID); err != nil || userID <= 0 {
		return 0, false
	}
	return userID, true
}

type ListInput struct {
	UserID int64
	Cursor string
	Limit  int32
	State  string
	Kind   string
	Queue  string
}

type Statistics struct {
	Available int64
	Cancelled int64
	Completed int64
	Discarded int64
	Pending   int64
	Retryable int64
	Running   int64
	Scheduled int64
}

func (r *Runtime) List(ctx context.Context, input ListInput) ([]Job, string, error) {
	if r == nil || r.pool == nil {
		return nil, "", ErrRuntimeNotConfigured
	}
	if input.Limit <= 0 || input.Limit > 200 {
		input.Limit = 100
	}
	beforeID, err := decodeCursor(input.Cursor)
	if err != nil {
		return nil, "", err
	}
	var where []string
	var args []any
	if input.UserID > 0 {
		where = append(where, `CAST(json_extract(args, '$.user_id') AS INTEGER) = ?`)
		args = append(args, input.UserID)
	}
	if beforeID > 0 {
		where = append(where, `id < ?`)
		args = append(args, beforeID)
	}
	if input.State != "" {
		where = append(where, `state = ?`)
		args = append(args, input.State)
	}
	if input.Kind != "" {
		where = append(where, `kind = ?`)
		args = append(args, input.Kind)
	}
	if input.Queue != "" {
		where = append(where, `queue = ?`)
		args = append(args, input.Queue)
	}
	records, err := r.listRecords(ctx, where, args, int(input.Limit)+1)
	if err != nil {
		return nil, "", fmt.Errorf("list jobs: %w", err)
	}
	items := make([]Job, 0, len(records))
	for _, rec := range records {
		items = append(items, jobFromRecord(rec))
	}
	var next string
	if len(items) > int(input.Limit) {
		items = items[:input.Limit]
		next = encodeCursor(items[len(items)-1].ID)
	}
	return items, next, nil
}

func (r *Runtime) Get(ctx context.Context, id int64) (Job, error) {
	if r == nil || r.pool == nil {
		return Job{}, ErrRuntimeNotConfigured
	}
	rec, err := r.getRecord(ctx, id)
	if err != nil {
		return Job{}, err
	}
	return jobFromRecord(rec), nil
}

func (r *Runtime) GetForUser(ctx context.Context, id, userID int64) (Job, error) {
	if userID <= 0 {
		return Job{}, ErrJobNotFound
	}
	item, err := r.Get(ctx, id)
	if err != nil {
		return Job{}, err
	}
	ownerID, ok := item.UserID()
	if !ok || ownerID != userID {
		return Job{}, ErrJobNotFound
	}
	return item, nil
}

func (r *Runtime) CancelForUser(ctx context.Context, id, userID int64) (Job, error) {
	if _, err := r.GetForUser(ctx, id, userID); err != nil {
		return Job{}, err
	}
	return r.Cancel(ctx, id)
}

func (r *Runtime) RetryForUser(ctx context.Context, id, userID int64) (Job, error) {
	if _, err := r.GetForUser(ctx, id, userID); err != nil {
		return Job{}, err
	}
	return r.Retry(ctx, id)
}

func (r *Runtime) DeleteForUser(ctx context.Context, id, userID int64) error {
	if _, err := r.GetForUser(ctx, id, userID); err != nil {
		return err
	}
	return r.Delete(ctx, id)
}

func (r *Runtime) StatisticsForUser(ctx context.Context, userID int64) (Statistics, error) {
	if r == nil || r.pool == nil || userID <= 0 {
		return Statistics{}, ErrRuntimeNotConfigured
	}
	rows, err := r.pool.QueryContext(ctx, `SELECT state, count(*) FROM jobs WHERE CAST(json_extract(args, '$.user_id') AS INTEGER) = ? GROUP BY state`, userID)
	if err != nil {
		return Statistics{}, fmt.Errorf("job statistics for user: %w", err)
	}
	defer rows.Close()
	var stats Statistics
	for rows.Next() {
		var state string
		var count int64
		if err := rows.Scan(&state, &count); err != nil {
			return Statistics{}, fmt.Errorf("scan job statistics for user: %w", err)
		}
		applyStat(&stats, state, count)
	}
	if err := rows.Err(); err != nil {
		return Statistics{}, fmt.Errorf("iterate job statistics for user: %w", err)
	}
	return stats, nil
}

func applyStat(stats *Statistics, state string, count int64) {
	switch state {
	case "available":
		stats.Available = count
	case "cancelled":
		stats.Cancelled = count
	case "completed":
		stats.Completed = count
	case "discarded":
		stats.Discarded = count
	case "pending":
		stats.Pending = count
	case "retryable":
		stats.Retryable = count
	case "running":
		stats.Running = count
	case "scheduled":
		stats.Scheduled = count
	}
}

func (r *Runtime) Statistics(ctx context.Context) (Statistics, error) {
	if r == nil || r.pool == nil {
		return Statistics{}, ErrRuntimeNotConfigured
	}
	rows, err := r.pool.QueryContext(ctx, `SELECT state, count(*) FROM jobs GROUP BY state`)
	if err != nil {
		return Statistics{}, fmt.Errorf("job statistics: %w", err)
	}
	defer rows.Close()
	var stats Statistics
	for rows.Next() {
		var state string
		var count int64
		if err := rows.Scan(&state, &count); err != nil {
			return Statistics{}, err
		}
		applyStat(&stats, state, count)
	}
	return stats, rows.Err()
}

func (r *Runtime) Cancel(ctx context.Context, id int64) (Job, error) {
	if r == nil || r.pool == nil {
		return Job{}, ErrRuntimeNotConfigured
	}
	rec, err := r.cancelRecord(ctx, id)
	if err != nil {
		return Job{}, err
	}
	return jobFromRecord(rec), nil
}

func (r *Runtime) Retry(ctx context.Context, id int64) (Job, error) {
	if r == nil || r.pool == nil {
		return Job{}, ErrRuntimeNotConfigured
	}
	rec, err := r.retryRecord(ctx, id)
	if err != nil {
		return Job{}, err
	}
	return jobFromRecord(rec), nil
}

func (r *Runtime) Delete(ctx context.Context, id int64) error {
	if r == nil || r.pool == nil {
		return ErrRuntimeNotConfigured
	}
	return r.deleteRecord(ctx, id)
}

func jobFromRecord(rec jobRecord) Job {
	item := Job{
		ID: rec.ID, State: rec.State, Attempt: int(rec.Attempt), MaxAttempts: int(rec.MaxAttempts),
		CreatedAt: timeValue(rec.CreatedAt), ScheduledAt: timeValue(rec.ScheduledAt),
		Priority: int(rec.Priority), Kind: rec.Kind, Queue: rec.Queue,
		Args: map[string]json.RawMessage{}, Metadata: map[string]json.RawMessage{},
		AttemptedBy: []string{}, Tags: []string{}, Output: json.RawMessage(rec.Output),
	}
	if rec.AttemptedAt.Valid {
		t := rec.AttemptedAt.Time.UTC()
		item.AttemptedAt = &t
	}
	if rec.FinalizedAt.Valid {
		t := rec.FinalizedAt.Time.UTC()
		item.FinalizedAt = &t
	}
	_ = json.Unmarshal([]byte(rec.Args), &item.Args)
	_ = json.Unmarshal([]byte(rec.Metadata), &item.Metadata)
	_ = json.Unmarshal([]byte(rec.Tags), &item.Tags)
	if strings.TrimSpace(rec.Errors) != "" {
		var entries []jobErrorEntry
		if json.Unmarshal([]byte(rec.Errors), &entries) == nil {
			for _, entry := range entries {
				item.Errors = append(item.Errors, JobError{Attempt: entry.Attempt, At: entry.At, Error: entry.Error})
			}
		}
	}
	if len(item.Errors) > 0 {
		item.LastError = item.Errors[len(item.Errors)-1].Error
	}
	if len(item.Output) == 0 {
		item.Output = nil
	}
	return item
}

func encodeCursor(id int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(id, 10)))
}

func decodeCursor(cursor string) (int64, error) {
	if strings.TrimSpace(cursor) == "" {
		return 0, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return 0, ErrInvalidCursor
	}
	id, err := strconv.ParseInt(string(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, ErrInvalidCursor
	}
	return id, nil
}

func timeValue(value pgtype.Timestamptz) time.Time {
	if value.Valid {
		return value.Time.UTC()
	}
	return time.Time{}
}
