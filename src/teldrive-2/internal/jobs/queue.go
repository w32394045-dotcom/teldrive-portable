package jobs

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgtype"
)

// ---------------------------------------------------------------------------
// Worker-facing API (replaces github.com/riverqueue/river).
// ---------------------------------------------------------------------------

// InsertOpts describes how a job should be queued.
type InsertOpts struct {
	Queue       string
	Priority    int
	MaxAttempts int
	Tags        []string
	UniqueOpts  UniqueOpts
}

// UniqueOpts mirrors River's uniqueness options; only ByArgs is honoured.
type UniqueOpts struct {
	ByArgs bool
}

// Task is the typed view of a job handed to a worker. It intentionally looks
// like river.Job so the existing workers keep their Work/Timeout signatures.
type Task[T any] struct {
	ID     int64
	Args   T
	JobRow *JobRow
}

// JobRow is the non-nil marker workers use to decide whether they may record
// output. Every job executed by this runtime has one.
type JobRow struct {
	ID      int64
	Attempt int
}

// WorkerDefaults provides the default Timeout; workers may override it.
type WorkerDefaults[T any] struct{}

func (WorkerDefaults[T]) Timeout(*Task[T]) time.Duration { return time.Hour }

// InsertManyParams is one child job queued from inside a worker.
type InsertManyParams struct {
	Args any
}

// JobUpdateParams carries a progress update written while a job runs.
type JobUpdateParams struct {
	Output any
}

// ErrJobNotFound is returned when a job id does not exist.
var ErrJobNotFound = errors.New("job not found")

// ErrJobRunning is returned when an operation is invalid for a running job.
var ErrJobRunning = errors.New("job is running")

// ErrJobNotCancellable is returned when a job has already finished.
var ErrJobNotCancellable = errors.New("job is already finalized")

type jobExecKey struct{}

type jobExecution struct {
	rt     *Runtime
	jobID  int64
	output []byte
}

func taskContextFrom(ctx context.Context) (*jobExecution, error) {
	exec, ok := ctx.Value(jobExecKey{}).(*jobExecution)
	if !ok || exec == nil {
		return nil, errors.New("job execution context is missing")
	}
	return exec, nil
}

// recordOutput stores the final structured output shown in the task detail UI.
func recordOutput(ctx context.Context, value any) error {
	exec, ok := ctx.Value(jobExecKey{}).(*jobExecution)
	if !ok || exec == nil {
		return nil
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode job output: %w", err)
	}
	exec.output = encoded
	return nil
}

// InsertMany queues child jobs (used by the upload batch worker).
func (e *jobExecution) InsertMany(ctx context.Context, params []InsertManyParams) (int, error) {
	count := 0
	for _, param := range params {
		kinded, ok := param.Args.(interface{ Kind() string })
		if !ok {
			return count, fmt.Errorf("job args %T have no Kind", param.Args)
		}
		opts := InsertOpts{}
		if withOpts, ok := param.Args.(interface{ InsertOpts() InsertOpts }); ok {
			opts = withOpts.InsertOpts()
		}
		if _, err := e.rt.enqueue(ctx, kinded.Kind(), param.Args, opts, ""); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

// JobUpdate writes intermediate output/progress while the job is running.
func (e *jobExecution) JobUpdate(ctx context.Context, jobID int64, params *JobUpdateParams) (int64, error) {
	if params == nil || params.Output == nil {
		return jobID, nil
	}
	encoded, err := json.Marshal(params.Output)
	if err != nil {
		return jobID, fmt.Errorf("encode job progress: %w", err)
	}
	progress := float64(0)
	var probe struct {
		Progress float64 `json:"progress"`
	}
	if json.Unmarshal(encoded, &probe) == nil {
		progress = probe.Progress
	}
	if _, err := e.rt.pool.Exec(ctx, `UPDATE jobs SET output = ?, progress = ? WHERE id = ? AND state = 'running'`, encoded, progress, jobID); err != nil {
		return jobID, fmt.Errorf("update job progress: %w", err)
	}
	return jobID, nil
}

// ---------------------------------------------------------------------------
// Runtime state and handlers.
// ---------------------------------------------------------------------------

type handler struct {
	timeout func(raw json.RawMessage) time.Duration
	run     func(ctx context.Context, exec *jobExecution, raw json.RawMessage) error
}

func addHandler[T any](r *Runtime, kind string, w interface {
	Work(context.Context, *Task[T]) error
	Timeout(*Task[T]) time.Duration
}) {
	r.handlers[kind] = &handler{
		timeout: func(raw json.RawMessage) time.Duration {
			var args T
			if len(raw) > 0 {
				if err := json.Unmarshal(raw, &args); err != nil {
					return time.Hour
				}
			}
			d := w.Timeout(&Task[T]{Args: args})
			if d <= 0 {
				return time.Hour
			}
			return d
		},
		run: func(ctx context.Context, exec *jobExecution, raw json.RawMessage) error {
			var args T
			if len(raw) > 0 {
				if err := json.Unmarshal(raw, &args); err != nil {
					return fmt.Errorf("decode job arguments: %w", err)
				}
			}
			return w.Work(ctx, &Task[T]{ID: exec.jobID, Args: args, JobRow: &JobRow{ID: exec.jobID, Attempt: 1}})
		},
	}
}

func (r *Runtime) enqueue(ctx context.Context, kind string, args any, opts InsertOpts, periodicID string) (jobRecord, error) {
	encoded, err := json.Marshal(args)
	if err != nil {
		return jobRecord{}, fmt.Errorf("encode job args: %w", err)
	}
	queue := defaultQueue(opts.Queue)
	priority := defaultPriority(opts.Priority)
	maxAttempts := defaultMaxAttempts(opts.MaxAttempts)
	var tags []byte
	if len(opts.Tags) > 0 {
		tags, _ = json.Marshal(opts.Tags)
	}
	if tags == nil {
		tags = []byte("[]")
	}
	if opts.UniqueOpts.ByArgs {
		var existingID int64
		err := r.pool.QueryRow(ctx, `SELECT id FROM jobs WHERE kind = ? AND args = ? AND state IN ('available','scheduled','running','retryable') LIMIT 1`, kind, string(encoded)).Scan(&existingID)
		if err == nil {
			return r.getRecord(ctx, existingID)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return jobRecord{}, fmt.Errorf("check duplicate job: %w", err)
		}
	}
	var periodic any
	if periodicID != "" {
		periodic = periodicID
	}
	row := r.pool.Writer().QueryRowContext(ctx, `INSERT INTO jobs (kind, queue, state, args, priority, max_attempts, tags, periodic_id)
		VALUES (?, ?, 'available', ?, ?, ?, ?, ?) RETURNING id`, kind, queue, string(encoded), priority, maxAttempts, string(tags), periodic)
	var id int64
	if err := row.Scan(&id); err != nil {
		return jobRecord{}, fmt.Errorf("insert job: %w", err)
	}
	r.poke()
	return r.getRecord(ctx, id)
}

func (r *Runtime) poke() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

type jobRecord struct {
	ID              int64
	Kind            string
	Queue           string
	State           string
	Args            string
	Priority        int64
	Attempt         int64
	MaxAttempts     int64
	ScheduledAt     pgtype.Timestamptz
	AttemptedAt     pgtype.Timestamptz
	FinalizedAt     pgtype.Timestamptz
	CreatedAt       pgtype.Timestamptz
	LeaseExpiresAt  pgtype.Timestamptz
	CancelRequested bool
	Metadata        string
	Errors          string
	Tags            string
	PeriodicID      pgtype.Text
	Progress        float64
	Output          []byte
}

const jobColumns = `id, kind, queue, state, args, priority, attempt, max_attempts, scheduled_at, attempted_at, finalized_at, created_at, lease_expires_at, cancel_requested, metadata, errors, tags, periodic_id, progress, output`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanJobRecord(row rowScanner) (jobRecord, error) {
	var rec jobRecord
	err := row.Scan(&rec.ID, &rec.Kind, &rec.Queue, &rec.State, &rec.Args, &rec.Priority, &rec.Attempt, &rec.MaxAttempts,
		&rec.ScheduledAt, &rec.AttemptedAt, &rec.FinalizedAt, &rec.CreatedAt, &rec.LeaseExpiresAt, &rec.CancelRequested,
		&rec.Metadata, &rec.Errors, &rec.Tags, &rec.PeriodicID, &rec.Progress, &rec.Output)
	if err != nil {
		return jobRecord{}, err
	}
	// The driver can hand text back as string; numeric affinity columns may
	// come back as []byte already, so normalise.
	rec.Errors = string(rec.Errors)
	rec.Tags = string(rec.Tags)
	rec.Metadata = string(rec.Metadata)
	if rec.Output == nil {
		rec.Output = []byte{}
	}
	return rec, nil
}

func (r *Runtime) getRecord(ctx context.Context, id int64) (jobRecord, error) {
	rec, err := scanJobRecord(r.pool.Writer().QueryRowContext(ctx, `SELECT `+jobColumns+` FROM jobs WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return jobRecord{}, ErrJobNotFound
	}
	return rec, err
}

// claim atomically moves one due job to running and returns it. SQLite has a
// single writer, so the UPDATE ... WHERE id = (SELECT ...) is atomic.
func (r *Runtime) claim(ctx context.Context, queue string) (*jobRecord, error) {
	lease := time.Now().UTC().Add(2 * time.Minute)
	row := r.pool.Writer().QueryRowContext(ctx, `UPDATE jobs
SET state = 'running',
    attempt = attempt + 1,
    attempted_at = td_now(),
    lease_expires_at = ?,
    progress = CASE WHEN attempt = 0 THEN 0 ELSE progress END
WHERE id = (
    SELECT j.id FROM jobs j
    WHERE j.state IN ('available', 'retryable')
      AND j.queue = ?
      AND j.scheduled_at <= td_now()
      AND NOT EXISTS (SELECT 1 FROM job_queues q WHERE q.name = j.queue AND q.paused_at IS NOT NULL)
    ORDER BY j.priority ASC, j.scheduled_at ASC, j.id ASC
    LIMIT 1
)
RETURNING `+jobColumns, lease, queue)
	rec, err := scanJobRecord(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

func (r *Runtime) workerLoop(ctx context.Context, queue string) {
	defer r.wg.Done()
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		rec, err := r.claim(ctx, queue)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			r.logger.WarnContext(ctx, "job.claim_failed", "queue", queue, "error", err)
			if !sleepOrCancel(ctx, 500*time.Millisecond) {
				return
			}
			continue
		}
		if rec == nil {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(400 * time.Millisecond)
			select {
			case <-ctx.Done():
				return
			case <-r.wake:
			case <-timer.C:
			}
			continue
		}
		r.execute(ctx, rec)
		r.poke()
	}
}

func sleepOrCancel(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func (r *Runtime) execute(parent context.Context, rec *jobRecord) {
	h := r.handlers[rec.Kind]
	if h == nil {
		_ = r.finishFailed(context.Background(), rec, fmt.Errorf("no worker registered for job kind %q", rec.Kind), false)
		return
	}
	timeout := h.timeout(json.RawMessage(rec.Args))
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	r.runningMu.Lock()
	r.running[rec.ID] = cancel
	r.runningMu.Unlock()
	defer func() {
		r.runningMu.Lock()
		delete(r.running, rec.ID)
		r.runningMu.Unlock()
	}()

	exec := &jobExecution{rt: r, jobID: rec.ID}
	jobCtx := context.WithValue(ctx, jobExecKey{}, exec)
	// A panic in one worker must not kill the whole process or strand the job.
	var err error
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				err = fmt.Errorf("job panicked: %v", recovered)
			}
		}()
		err = h.run(jobCtx, exec, json.RawMessage(rec.Args))
	}()

	// Stop() cancels the parent context: leave the job recoverable on next start.
	if parent.Err() != nil {
		_, _ = r.pool.Exec(context.Background(), `UPDATE jobs SET state = 'available', lease_expires_at = NULL, attempted_at = NULL WHERE id = ? AND state = 'running'`, rec.ID)
		return
	}
	// Explicit cancel request or per-job timeout.
	cancelled := false
	if fresh, getErr := r.getRecord(context.Background(), rec.ID); getErr == nil && fresh.CancelRequested {
		cancelled = true
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) && err != nil {
		err = fmt.Errorf("job timed out after %s: %w", timeout, err)
	}
	if err != nil {
		_ = r.finishFailed(context.Background(), rec, err, cancelled)
		return
	}
	if cancelled {
		_ = r.markCancelled(context.Background(), rec.ID)
		return
	}
	_, upErr := r.pool.Exec(context.Background(), `UPDATE jobs
SET state = 'completed', finalized_at = td_now(), lease_expires_at = NULL,
    output = CASE WHEN ? IS NULL THEN output ELSE ? END,
    progress = 100
WHERE id = ? AND state = 'running'`, nullableBytes(exec.output), nullableBytes(exec.output), rec.ID)
	if upErr != nil {
		r.logger.Error("job.complete_failed", "job_id", rec.ID, "error", upErr)
	}
}

func nullableBytes(b []byte) any {
	if b == nil {
		return nil
	}
	return string(b)
}

func (r *Runtime) markCancelled(ctx context.Context, id int64) error {
	_, err := r.pool.Exec(ctx, `UPDATE jobs SET state = 'cancelled', finalized_at = td_now(), lease_expires_at = NULL WHERE id = ? AND state = 'running'`, id)
	return err
}

type jobErrorEntry struct {
	Attempt int       `json:"attempt"`
	At      time.Time `json:"at"`
	Error   string    `json:"error"`
}

func (r *Runtime) finishFailed(ctx context.Context, rec *jobRecord, runErr error, cancelled bool) error {
	now := time.Now().UTC()
	if cancelled {
		return r.markCancelled(ctx, rec.ID)
	}
	entries := []jobErrorEntry{}
	if rec.Errors != "" {
		_ = json.Unmarshal([]byte(rec.Errors), &entries)
	}
	attempt := int(rec.Attempt)
	if attempt < 1 {
		attempt = 1
	}
	entries = append(entries, jobErrorEntry{Attempt: attempt, At: now, Error: runErr.Error()})
	encoded, _ := json.Marshal(entries)
	state := "retryable"
	scheduled := now.Add(retryBackoff(attempt))
	if isNonRetryable(runErr) {
		// A corrupt or unreadable local source will not heal by itself. Retrying
		// it for twenty minutes only hides the real error and loops the queue.
		state = "discarded"
	} else if rec.MaxAttempts > 0 && rec.Attempt >= rec.MaxAttempts {
		state = "discarded"
	}
	if state == "discarded" {
		_, err := r.pool.Exec(ctx, `UPDATE jobs SET state = 'discarded', finalized_at = td_now(), lease_expires_at = NULL, errors = ? WHERE id = ?`, string(encoded), rec.ID)
		return err
	}
	_, err := r.pool.Exec(ctx, `UPDATE jobs SET state = 'retryable', lease_expires_at = NULL, scheduled_at = ?, errors = ? WHERE id = ? AND state = 'running'`, scheduled, string(encoded), rec.ID)
	return err
}

// nonRetryableError marks failures where another attempt cannot help (for
// example a damaged local source file). The worker still records the error and
// the job is finalized as discarded immediately instead of backing off.
type nonRetryableError struct{ err error }

func (e *nonRetryableError) Error() string { return e.err.Error() }
func (e *nonRetryableError) Unwrap() error { return e.err }

func isNonRetryable(err error) bool {
	var target *nonRetryableError
	return errors.As(err, &target)
}

func retryBackoff(attempt int) time.Duration {
	delay := time.Second * time.Duration(1<<min(attempt, 10))
	if delay > 10*time.Minute {
		delay = 10 * time.Minute
	}
	return delay
}

// ---------------------------------------------------------------------------
// Periodic jobs and cron.
// ---------------------------------------------------------------------------

func (r *Runtime) seedPeriodicDefaults(ctx context.Context) error {
	for _, template := range r.PeriodicJobCatalog() {
		encoded, err := json.Marshal(template.DefaultArgs)
		if err != nil {
			continue
		}
		tags, _ := json.Marshal(template.DefaultTags)
		if tags == nil {
			tags = []byte("[]")
		}
		next, err := nextRunTime(template.DefaultCronExpression, template.DefaultCronTimezone, time.Now().UTC())
		if err != nil {
			return fmt.Errorf("invalid default schedule for %s: %w", template.ID, err)
		}
		if _, err := r.pool.Exec(ctx, `INSERT OR IGNORE INTO periodic_jobs
			(id, kind, args, queue, priority, max_attempts, tags, cron_expression, cron_timezone, next_run_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			template.ID, template.Kind, string(encoded), defaultQueue(template.DefaultQueue), defaultPriority(template.DefaultPriority),
			defaultMaxAttempts(template.DefaultMaxAttempts), string(tags), template.DefaultCronExpression,
			defaultTimezone(template.DefaultCronTimezone), next); err != nil {
			return fmt.Errorf("seed periodic job %s: %w", template.ID, err)
		}
	}
	return nil
}

func (r *Runtime) schedulerLoop(ctx context.Context) {
	defer r.wg.Done()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if err := r.fireDuePeriodic(ctx); err != nil && ctx.Err() == nil {
			r.logger.WarnContext(ctx, "periodic.tick_failed", "error", err)
		}
	}
}

func (r *Runtime) fireDuePeriodic(ctx context.Context) error {
	rows, err := r.pool.QueryContext(ctx, `SELECT id, kind, args, queue, priority, max_attempts, cron_expression, cron_timezone, next_run_at
		FROM periodic_jobs WHERE paused_at IS NULL AND next_run_at <= td_now() ORDER BY next_run_at LIMIT 50`)
	if err != nil {
		return err
	}
	type due struct {
		id, kind, args, queue, cron, tz string
		priority, maxAttempts           int64
		next                            pgtype.Timestamptz
	}
	var items []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.id, &d.kind, &d.args, &d.queue, &d.priority, &d.maxAttempts, &d.cron, &d.tz, &d.next); err != nil {
			rows.Close()
			return err
		}
		items = append(items, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, d := range items {
		now := time.Now().UTC()
		var anyArgs any
		if err := json.Unmarshal([]byte(d.args), &anyArgs); err != nil {
			anyArgs = map[string]any{}
		}
		_, insErr := r.pool.ExecContext(ctx, `INSERT INTO jobs (kind, queue, state, args, priority, max_attempts, periodic_id)
			VALUES (?, ?, 'available', ?, ?, ?, ?)`, d.kind, d.queue, d.args, d.priority, d.maxAttempts, d.id)
		if insErr != nil {
			r.logger.ErrorContext(ctx, "periodic.enqueue_failed", "id", d.id, "error", insErr)
		}
		base := now
		if d.next.Valid && d.next.Time.After(now) {
			base = d.next.Time
		}
		next, nextErr := nextRunTime(d.cron, d.tz, base)
		if nextErr != nil {
			r.logger.ErrorContext(ctx, "periodic.invalid_schedule", "id", d.id, "error", nextErr)
			next = now.Add(time.Hour)
		}
		if _, err := r.pool.ExecContext(ctx, `UPDATE periodic_jobs SET next_run_at = ?, updated_at = td_now() WHERE id = ?`, next, d.id); err != nil {
			return err
		}
	}
	if len(items) > 0 {
		r.poke()
	}
	return nil
}

// nextRunTime computes the next occurrence of a schedule strictly after t.
// Supported expressions: "@every <duration>" and standard five-field cron
// (minute hour day-of-month month day-of-week) evaluated in the given zone.
func nextRunTime(expression, timezone string, t time.Time) (time.Time, error) {
	expr := strings.TrimSpace(expression)
	if expr == "" {
		return time.Time{}, errors.New("empty schedule")
	}
	if strings.HasPrefix(expr, "@every ") {
		d, err := time.ParseDuration(strings.TrimSpace(strings.TrimPrefix(expr, "@every ")))
		if err != nil || d <= 0 {
			return time.Time{}, fmt.Errorf("invalid @every duration %q", expression)
		}
		return t.UTC().Add(d).UTC(), nil
	}
	loc := time.UTC
	if timezone != "" && timezone != "UTC" {
		loaded, err := time.LoadLocation(timezone)
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid timezone %q: %w", timezone, err)
		}
		loc = loaded
	}
	sched, err := parseCron(expr)
	if err != nil {
		return time.Time{}, err
	}
	// Start at the next whole minute in the target zone.
	cursor := t.In(loc).Truncate(time.Minute).Add(time.Minute)
	limit := cursor.AddDate(4, 0, 0)
	for cursor.Before(limit) {
		if !sched.month[int(cursor.Month())] {
			// Jump to the first day of the next month.
			cursor = time.Date(cursor.Year(), cursor.Month()+1, 1, 0, 0, 0, 0, loc)
			continue
		}
		if !sched.dom[int(cursor.Day())] || !sched.dow[int(cursor.Weekday())] {
			cursor = time.Date(cursor.Year(), cursor.Month(), cursor.Day()+1, 0, 0, 0, 0, loc)
			continue
		}
		if !sched.hour[cursor.Hour()] {
			cursor = cursor.Add(time.Hour - time.Duration(cursor.Minute())*time.Minute)
			continue
		}
		if !sched.minute[cursor.Minute()] {
			cursor = cursor.Add(time.Minute)
			continue
		}
		return cursor.UTC(), nil
	}
	return time.Time{}, fmt.Errorf("schedule %q never fires", expression)
}

type cronSchedule struct {
	minute, hour, dom, month, dow map[int]bool
}

func parseCron(expr string) (*cronSchedule, error) {
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return nil, fmt.Errorf("cron expression %q must have 5 fields", expr)
	}
	parseField := func(field, name string, lo, hi int) (map[int]bool, error) {
		set := map[int]bool{}
		for _, part := range strings.Split(field, ",") {
			step := 1
			if idx := strings.Index(part, "/"); idx >= 0 {
				n, err := strconv.Atoi(part[idx+1:])
				if err != nil || n <= 0 {
					return nil, fmt.Errorf("invalid step in %s field %q", name, field)
				}
				step = n
				part = part[:idx]
			}
			start, end := lo, hi
			switch {
			case part == "*":
			case strings.Contains(part, "-"):
				bounds := strings.SplitN(part, "-", 2)
				a, err1 := strconv.Atoi(bounds[0])
				b, err2 := strconv.Atoi(bounds[1])
				if err1 != nil || err2 != nil {
					return nil, fmt.Errorf("invalid range in %s field %q", name, field)
				}
				start, end = a, b
			default:
				v, err := strconv.Atoi(part)
				if err != nil {
					return nil, fmt.Errorf("invalid value in %s field %q", name, field)
				}
				start, end = v, v
			}
			if start < lo || end > hi || start > end {
				return nil, fmt.Errorf("value out of range in %s field %q", name, field)
			}
			for v := start; v <= end; v += step {
				set[v] = true
			}
		}
		return set, nil
	}
	minute, err := parseField(fields[0], "minute", 0, 59)
	if err != nil {
		return nil, err
	}
	hour, err := parseField(fields[1], "hour", 0, 23)
	if err != nil {
		return nil, err
	}
	dom, err := parseField(fields[2], "day-of-month", 1, 31)
	if err != nil {
		return nil, err
	}
	month, err := parseField(fields[3], "month", 1, 12)
	if err != nil {
		return nil, err
	}
	dow, err := parseField(fields[4], "day-of-week", 0, 7)
	if err != nil {
		return nil, err
	}
	if dow[7] {
		dow[0] = true
		delete(dow, 7)
	}
	return &cronSchedule{minute: minute, hour: hour, dom: dom, month: month, dow: dow}, nil
}

// ---------------------------------------------------------------------------
// Direct job operations used by api.go / management.go.
// ---------------------------------------------------------------------------

func (r *Runtime) listRecords(ctx context.Context, where []string, args []any, limit int) ([]jobRecord, error) {
	query := `SELECT ` + jobColumns + ` FROM jobs`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY id DESC LIMIT ?"
	args = append(args, limit)
	rows, err := r.pool.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []jobRecord{}
	for rows.Next() {
		rec, err := scanJobRecord(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, rec)
	}
	return items, rows.Err()
}

func (r *Runtime) cancelRecord(ctx context.Context, id int64) (jobRecord, error) {
	rec, err := r.getRecord(ctx, id)
	if err != nil {
		return jobRecord{}, err
	}
	switch rec.State {
	case "completed", "cancelled", "discarded":
		return rec, ErrJobNotCancellable
	}
	if rec.State == "running" {
		if _, err := r.pool.Exec(ctx, `UPDATE jobs SET cancel_requested = 1 WHERE id = ?`, id); err != nil {
			return jobRecord{}, err
		}
		r.runningMu.Lock()
		cancel := r.running[id]
		r.runningMu.Unlock()
		if cancel != nil {
			cancel()
		}
		return r.getRecord(ctx, id)
	}
	if _, err := r.pool.Exec(ctx, `UPDATE jobs SET state = 'cancelled', cancel_requested = 1, finalized_at = td_now() WHERE id = ?`, id); err != nil {
		return jobRecord{}, err
	}
	return r.getRecord(ctx, id)
}

func (r *Runtime) retryRecord(ctx context.Context, id int64) (jobRecord, error) {
	rec, err := r.getRecord(ctx, id)
	if err != nil {
		return jobRecord{}, err
	}
	if rec.State == "running" {
		return rec, ErrJobRunning
	}
	if _, err := r.pool.Exec(ctx, `UPDATE jobs SET state = 'available', scheduled_at = td_now(), finalized_at = NULL, lease_expires_at = NULL, cancel_requested = 0, attempt = 0 WHERE id = ?`, id); err != nil {
		return jobRecord{}, err
	}
	r.poke()
	return r.getRecord(ctx, id)
}

func (r *Runtime) deleteRecord(ctx context.Context, id int64) error {
	rec, err := r.getRecord(ctx, id)
	if err != nil {
		return err
	}
	if rec.State == "running" {
		return ErrJobRunning
	}
	result, err := r.pool.Exec(ctx, `DELETE FROM jobs WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return ErrJobNotFound
	}
	return nil
}

func (r *Runtime) purgeRecords(ctx context.Context, state string, userID int64) (int64, error) {
	switch state {
	case "cancelled", "completed", "discarded":
	default:
		return 0, ErrInvalidJobState
	}
	var result sql.Result
	var err error
	if userID > 0 {
		result, err = r.pool.Exec(ctx, `DELETE FROM jobs WHERE state = ? AND CAST(json_extract(args, '$.user_id') AS INTEGER) = ?`, state, userID)
	} else {
		result, err = r.pool.Exec(ctx, `DELETE FROM jobs WHERE state = ?`, state)
	}
	if err != nil {
		return 0, err
	}
	n, _ := result.RowsAffected()
	return n, nil
}

func jsonStringOrEmpty(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	return string(b)
}
