package jobs

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

var ErrInvalidJobState = errors.New("invalid job state")

type CreateInput struct {
	Kind        string
	Args        map[string]json.RawMessage
	Queue       string
	Priority    int
	MaxAttempts int
	Tags        []string
}

type Queue struct {
	Name      string
	Paused    bool
	Available int64
	Running   int64
	Retryable int64
	Scheduled int64
}

type PeriodicSchedule struct {
	CronExpression string
	CronTimezone   string
}

type PeriodicJob struct {
	ID          string
	Kind        string
	Args        map[string]json.RawMessage
	Queue       string
	Priority    int
	MaxAttempts int
	Tags        []string
	Schedule    PeriodicSchedule
	NextRunAt   time.Time
	Paused      bool
	PausedAt    *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type PeriodicJobInput struct {
	ID          string
	Kind        string
	Args        map[string]json.RawMessage
	Queue       string
	Priority    int
	MaxAttempts int
	Tags        []string
	Schedule    PeriodicSchedule
	Paused      bool
}

type PeriodicTemplate struct {
	ID                    string
	Label                 string
	Description           string
	Kind                  string
	DefaultArgs           map[string]json.RawMessage
	DefaultQueue          string
	DefaultPriority       int
	DefaultMaxAttempts    int
	DefaultTags           []string
	DefaultCronExpression string
	DefaultCronTimezone   string
}

func (r *Runtime) ListQueues(ctx context.Context) ([]Queue, error) {
	if r == nil || r.pool == nil {
		return nil, ErrRuntimeNotConfigured
	}
	rows, err := r.pool.QueryContext(ctx, `SELECT name, paused_at FROM job_queues`)
	if err != nil {
		return nil, fmt.Errorf("list queues: %w", err)
	}
	defer rows.Close()
	byName := map[string]*Queue{}
	for rows.Next() {
		var name string
		var pausedAt pgtype.Timestamptz
		if err := rows.Scan(&name, &pausedAt); err != nil {
			return nil, err
		}
		byName[name] = &Queue{Name: name, Paused: pausedAt.Valid}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Queues that have jobs but no pause row yet.
	jobRows, err := r.pool.QueryContext(ctx, `SELECT DISTINCT queue FROM jobs UNION SELECT DISTINCT queue FROM periodic_jobs`)
	if err != nil {
		return nil, fmt.Errorf("list job queues: %w", err)
	}
	for jobRows.Next() {
		var name string
		if err := jobRows.Scan(&name); err != nil {
			jobRows.Close()
			return nil, err
		}
		if byName[name] == nil {
			byName[name] = &Queue{Name: name}
		}
	}
	jobRows.Close()
	countRows, err := r.pool.QueryContext(ctx, `SELECT queue, state, count(*) FROM jobs GROUP BY queue, state`)
	if err != nil {
		return nil, fmt.Errorf("count queue jobs: %w", err)
	}
	defer countRows.Close()
	for countRows.Next() {
		var queue, state string
		var count int64
		if err := countRows.Scan(&queue, &state, &count); err != nil {
			return nil, err
		}
		q := byName[queue]
		if q == nil {
			continue
		}
		switch state {
		case "available":
			q.Available = count
		case "running":
			q.Running = count
		case "retryable":
			q.Retryable = count
		case "scheduled":
			q.Scheduled = count
		}
	}
	if err := countRows.Err(); err != nil {
		return nil, err
	}
	result := make([]Queue, 0, len(byName))
	for _, q := range byName {
		result = append(result, *q)
	}
	sortQueues(result)
	return result, nil
}

func sortQueues(items []Queue) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j].Name < items[j-1].Name; j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
}

func (r *Runtime) ListQueuesForUser(ctx context.Context, userID int64) ([]Queue, error) {
	if r == nil || r.pool == nil || userID <= 0 {
		return nil, ErrRuntimeNotConfigured
	}
	rows, err := r.pool.QueryContext(ctx, `SELECT queue, state, count(*) FROM jobs
		WHERE CAST(json_extract(args, '$.user_id') AS INTEGER) = ? GROUP BY queue, state`, userID)
	if err != nil {
		return nil, fmt.Errorf("list user queues: %w", err)
	}
	defer rows.Close()
	byName := map[string]*Queue{}
	for rows.Next() {
		var queue, state string
		var count int64
		if err := rows.Scan(&queue, &state, &count); err != nil {
			return nil, fmt.Errorf("scan user queue: %w", err)
		}
		q := byName[queue]
		if q == nil {
			q = &Queue{Name: queue}
			byName[queue] = q
		}
		switch state {
		case "available":
			q.Available = count
		case "running":
			q.Running = count
		case "retryable":
			q.Retryable = count
		case "scheduled":
			q.Scheduled = count
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate user queues: %w", err)
	}
	result := make([]Queue, 0, len(byName))
	for _, q := range byName {
		result = append(result, *q)
	}
	sortQueues(result)
	if global, err := r.ListQueues(ctx); err == nil {
		paused := make(map[string]bool, len(global))
		for _, queue := range global {
			paused[queue.Name] = queue.Paused
		}
		for index := range result {
			result[index].Paused = paused[result[index].Name]
		}
	}
	return result, nil
}

func (r *Runtime) PauseQueue(ctx context.Context, name string) error {
	if r == nil || r.pool == nil {
		return ErrRuntimeNotConfigured
	}
	_, err := r.pool.Exec(ctx, `INSERT INTO job_queues (name, paused_at) VALUES (?, td_now())
		ON CONFLICT(name) DO UPDATE SET paused_at = COALESCE(paused_at, td_now())`, name)
	return err
}

func (r *Runtime) ResumeQueue(ctx context.Context, name string) error {
	if r == nil || r.pool == nil {
		return ErrRuntimeNotConfigured
	}
	_, err := r.pool.Exec(ctx, `UPDATE job_queues SET paused_at = NULL WHERE name = ?`, name)
	if err == nil {
		r.poke()
	}
	return err
}

func (r *Runtime) Purge(ctx context.Context, state string) (int64, error) {
	if r == nil || r.pool == nil {
		return 0, ErrRuntimeNotConfigured
	}
	n, err := r.purgeRecords(ctx, state, 0)
	if err != nil {
		return 0, fmt.Errorf("purge %s jobs: %w", state, err)
	}
	return n, nil
}

func (r *Runtime) PurgeForUser(ctx context.Context, userID int64, state string) (int64, error) {
	if r == nil || r.pool == nil || userID <= 0 {
		return 0, ErrRuntimeNotConfigured
	}
	n, err := r.purgeRecords(ctx, state, userID)
	if err != nil {
		return 0, fmt.Errorf("purge %s jobs for user: %w", state, err)
	}
	return n, nil
}

type periodicRecord struct {
	ID          string
	Kind        string
	Args        string
	Queue       string
	Priority    int64
	MaxAttempts int64
	Tags        string
	Cron        string
	Timezone    string
	NextRunAt   pgtype.Timestamptz
	PausedAt    pgtype.Timestamptz
	CreatedAt   pgtype.Timestamptz
	UpdatedAt   pgtype.Timestamptz
}

func (r *Runtime) listPeriodicRecords(ctx context.Context) ([]periodicRecord, error) {
	rows, err := r.pool.QueryContext(ctx, `SELECT id, kind, args, queue, priority, max_attempts, tags, cron_expression, cron_timezone, next_run_at, paused_at, created_at, updated_at FROM periodic_jobs ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list periodic jobs: %w", err)
	}
	defer rows.Close()
	items := []periodicRecord{}
	for rows.Next() {
		var rec periodicRecord
		if err := rows.Scan(&rec.ID, &rec.Kind, &rec.Args, &rec.Queue, &rec.Priority, &rec.MaxAttempts, &rec.Tags, &rec.Cron, &rec.Timezone, &rec.NextRunAt, &rec.PausedAt, &rec.CreatedAt, &rec.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, rec)
	}
	return items, rows.Err()
}

func (r *Runtime) getPeriodicRecord(ctx context.Context, id string) (periodicRecord, error) {
	rows, err := r.pool.QueryContext(ctx, `SELECT id, kind, args, queue, priority, max_attempts, tags, cron_expression, cron_timezone, next_run_at, paused_at, created_at, updated_at FROM periodic_jobs WHERE id = ?`, id)
	if err != nil {
		return periodicRecord{}, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return periodicRecord{}, err
		}
		return periodicRecord{}, ErrJobNotFound
	}
	var rec periodicRecord
	if err := rows.Scan(&rec.ID, &rec.Kind, &rec.Args, &rec.Queue, &rec.Priority, &rec.MaxAttempts, &rec.Tags, &rec.Cron, &rec.Timezone, &rec.NextRunAt, &rec.PausedAt, &rec.CreatedAt, &rec.UpdatedAt); err != nil {
		return periodicRecord{}, err
	}
	return rec, nil
}

func periodicJobFromRecord(rec periodicRecord) PeriodicJob {
	args := map[string]json.RawMessage{}
	_ = json.Unmarshal([]byte(rec.Args), &args)
	tags := []string{}
	_ = json.Unmarshal([]byte(rec.Tags), &tags)
	job := PeriodicJob{
		ID: rec.ID, Kind: rec.Kind, Args: args, Queue: rec.Queue, Priority: int(rec.Priority),
		MaxAttempts: int(rec.MaxAttempts), Tags: tags,
		Schedule:  PeriodicSchedule{CronExpression: rec.Cron, CronTimezone: rec.Timezone},
		NextRunAt: timeValue(rec.NextRunAt),
		Paused:    rec.PausedAt.Valid,
		CreatedAt: timeValue(rec.CreatedAt),
		UpdatedAt: timeValue(rec.UpdatedAt),
	}
	if rec.PausedAt.Valid {
		t := rec.PausedAt.Time.UTC()
		job.PausedAt = &t
	}
	return job
}

func (r *Runtime) ListPeriodicJobs(ctx context.Context) ([]PeriodicJob, error) {
	if r == nil || r.pool == nil {
		return nil, ErrRuntimeNotConfigured
	}
	records, err := r.listPeriodicRecords(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]PeriodicJob, 0, len(records))
	for _, rec := range records {
		result = append(result, periodicJobFromRecord(rec))
	}
	return result, nil
}

func (r *Runtime) ResetPeriodicJobs(ctx context.Context) ([]PeriodicJob, error) {
	if r == nil || r.pool == nil {
		return nil, ErrRuntimeNotConfigured
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, err := r.pool.Exec(ctx, `DELETE FROM periodic_jobs`); err != nil {
		return nil, fmt.Errorf("clear periodic jobs: %w", err)
	}
	templates := r.PeriodicJobCatalog()
	result := make([]PeriodicJob, 0, len(templates))
	for _, template := range templates {
		job, err := r.CreatePeriodicJob(ctx, PeriodicJobInput{
			ID:          template.ID,
			Kind:        template.Kind,
			Args:        template.DefaultArgs,
			Queue:       template.DefaultQueue,
			Priority:    template.DefaultPriority,
			MaxAttempts: template.DefaultMaxAttempts,
			Tags:        append([]string(nil), template.DefaultTags...),
			Schedule: PeriodicSchedule{
				CronExpression: template.DefaultCronExpression,
				CronTimezone:   template.DefaultCronTimezone,
			},
		})
		if err != nil {
			return nil, fmt.Errorf("restore default periodic job %q: %w", template.ID, err)
		}
		result = append(result, job)
	}
	return result, nil
}

func (r *Runtime) PeriodicJobCatalog() []PeriodicTemplate {
	templates := []PeriodicTemplate{
		{
			ID: uploadCleanupPeriodicID, Label: "Upload cleanup", Description: "Remove abandoned upload sessions and temporary parts.",
			Kind: UploadCleanupSweepKind, DefaultArgs: rawArgs(UploadCleanupSweepArgs{}),
			DefaultQueue: CleanupQueue, DefaultPriority: 2, DefaultMaxAttempts: 3,
			DefaultCronExpression: uploadCleanupDefaultCron, DefaultCronTimezone: maintenanceTimezone,
		},
		{
			ID: eventCleanupPeriodicID, Label: "User event cleanup", Description: "Delete replayable user events older than the configured retention period.",
			Kind: EventCleanupKind, DefaultArgs: rawArgs(EventCleanupArgs{Retention: eventCleanupDefaultRetention}),
			DefaultQueue: CleanupQueue, DefaultPriority: 2, DefaultMaxAttempts: 3,
			DefaultCronExpression: eventCleanupDefaultCron, DefaultCronTimezone: maintenanceTimezone,
		},
	}
	if r.purgeEnabled {
		templates = append(templates,
			PeriodicTemplate{
				ID: trashCleanupPeriodicID, Label: "Trash cleanup", Description: "Permanently remove trashed files after their retention period.",
				Kind: TrashCleanupSweepKind, DefaultArgs: rawArgs(TrashCleanupSweepArgs{Retention: "720h"}),
				DefaultQueue: CleanupQueue, DefaultPriority: 1, DefaultMaxAttempts: 3,
				DefaultCronExpression: trashCleanupDefaultCron, DefaultCronTimezone: maintenanceTimezone,
			},
			PeriodicTemplate{
				ID: purgePeriodicID, Label: "Pending deletion cleanup", Description: "Finish permanent deletion for files already marked deletion-pending.",
				Kind: PurgeSweepKind, DefaultArgs: rawArgs(PurgeSweepArgs{}),
				DefaultQueue: PurgeQueue, DefaultPriority: 1, DefaultMaxAttempts: 3,
				DefaultCronExpression: pendingDeletionCleanupDefaultCron, DefaultCronTimezone: maintenanceTimezone,
			},
		)
	}
	if r.orphanCleanupEnabled {
		templates = append(templates, PeriodicTemplate{
			ID: orphanCleanupPeriodicID, Label: "Orphaned Telegram-part cleanup",
			Description: "Delete old Telegram documents that are not referenced by file or upload parts.",
			Kind:        OrphanCleanupKind, DefaultArgs: rawArgs(OrphanCleanupArgs{}),
			DefaultQueue: CleanupQueue, DefaultPriority: 3, DefaultMaxAttempts: 3,
			DefaultCronExpression: orphanCleanupDefaultCron, DefaultCronTimezone: maintenanceTimezone,
		})
	}
	return templates
}

func (r *Runtime) CreatePeriodicJob(ctx context.Context, input PeriodicJobInput) (PeriodicJob, error) {
	if r == nil || r.pool == nil {
		return PeriodicJob{}, ErrRuntimeNotConfigured
	}
	if strings.TrimSpace(input.Kind) == "" {
		return PeriodicJob{}, errors.New("periodic job kind is required")
	}
	if strings.TrimSpace(input.ID) == "" {
		input.ID = uuid.NewString()
	}
	encoded, err := json.Marshal(input.Args)
	if err != nil {
		return PeriodicJob{}, fmt.Errorf("encode periodic job args: %w", err)
	}
	if input.Args == nil {
		encoded = []byte("{}")
	}
	tags, _ := json.Marshal(input.Tags)
	if tags == nil {
		tags = []byte("[]")
	}
	timezone := defaultTimezone(input.Schedule.CronTimezone)
	next, err := nextRunTime(input.Schedule.CronExpression, timezone, time.Now().UTC())
	if err != nil {
		return PeriodicJob{}, fmt.Errorf("invalid schedule: %w", err)
	}
	var pausedAt any
	if input.Paused {
		pausedAt = time.Now().UTC()
	}
	_, err = r.pool.Exec(ctx, `INSERT INTO periodic_jobs (id, kind, args, queue, priority, max_attempts, tags, cron_expression, cron_timezone, next_run_at, paused_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		input.ID, input.Kind, string(encoded), defaultQueue(input.Queue), defaultPriority(input.Priority),
		defaultMaxAttempts(input.MaxAttempts), string(tags), input.Schedule.CronExpression, timezone, next, pausedAt)
	if err != nil {
		return PeriodicJob{}, fmt.Errorf("create periodic job %q: %w", input.ID, err)
	}
	rec, err := r.getPeriodicRecord(ctx, input.ID)
	if err != nil {
		return PeriodicJob{}, err
	}
	r.poke()
	return periodicJobFromRecord(rec), nil
}

func (r *Runtime) UpdatePeriodicJob(ctx context.Context, id string, input PeriodicJobInput) (PeriodicJob, error) {
	if r == nil || r.pool == nil {
		return PeriodicJob{}, ErrRuntimeNotConfigured
	}
	current, err := r.getPeriodicRecord(ctx, id)
	if err != nil {
		return PeriodicJob{}, err
	}
	if strings.TrimSpace(input.Kind) == "" {
		return PeriodicJob{}, errors.New("periodic job kind is required")
	}
	encoded, err := json.Marshal(input.Args)
	if err != nil {
		return PeriodicJob{}, fmt.Errorf("encode periodic job args: %w", err)
	}
	if input.Args == nil {
		encoded = []byte("{}")
	}
	tags, _ := json.Marshal(input.Tags)
	if tags == nil {
		tags = []byte("[]")
	}
	timezone := defaultTimezone(input.Schedule.CronTimezone)
	next, err := nextRunTime(input.Schedule.CronExpression, timezone, time.Now().UTC())
	if err != nil {
		return PeriodicJob{}, fmt.Errorf("invalid schedule: %w", err)
	}
	var pausedAt any
	if input.Paused {
		if current.PausedAt.Valid {
			pausedAt = current.PausedAt.Time
		} else {
			pausedAt = time.Now().UTC()
		}
	}
	if _, err := r.pool.Exec(ctx, `UPDATE periodic_jobs SET kind = ?, args = ?, queue = ?, priority = ?, max_attempts = ?, tags = ?,
		cron_expression = ?, cron_timezone = ?, next_run_at = ?, paused_at = ?, updated_at = td_now() WHERE id = ?`,
		input.Kind, string(encoded), defaultQueue(input.Queue), defaultPriority(input.Priority), defaultMaxAttempts(input.MaxAttempts),
		string(tags), input.Schedule.CronExpression, timezone, next, pausedAt, id); err != nil {
		return PeriodicJob{}, fmt.Errorf("update periodic job %q: %w", id, err)
	}
	rec, err := r.getPeriodicRecord(ctx, id)
	if err != nil {
		return PeriodicJob{}, err
	}
	return periodicJobFromRecord(rec), nil
}

func (r *Runtime) DeletePeriodicJob(ctx context.Context, id string) error {
	if r == nil || r.pool == nil {
		return ErrRuntimeNotConfigured
	}
	result, err := r.pool.Exec(ctx, `DELETE FROM periodic_jobs WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return ErrJobNotFound
	}
	return nil
}

func (r *Runtime) PausePeriodicJob(ctx context.Context, id string) (PeriodicJob, error) {
	if r == nil || r.pool == nil {
		return PeriodicJob{}, ErrRuntimeNotConfigured
	}
	result, err := r.pool.Exec(ctx, `UPDATE periodic_jobs SET paused_at = COALESCE(paused_at, td_now()), updated_at = td_now() WHERE id = ?`, id)
	if err != nil {
		return PeriodicJob{}, err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return PeriodicJob{}, ErrJobNotFound
	}
	rec, err := r.getPeriodicRecord(ctx, id)
	if err != nil {
		return PeriodicJob{}, err
	}
	return periodicJobFromRecord(rec), nil
}

func (r *Runtime) ResumePeriodicJob(ctx context.Context, id string) (PeriodicJob, error) {
	if r == nil || r.pool == nil {
		return PeriodicJob{}, ErrRuntimeNotConfigured
	}
	current, err := r.getPeriodicRecord(ctx, id)
	if err != nil {
		return PeriodicJob{}, err
	}
	next, nextErr := nextRunTime(current.Cron, current.Timezone, time.Now().UTC())
	if nextErr != nil {
		return PeriodicJob{}, fmt.Errorf("invalid schedule: %w", nextErr)
	}
	if _, err := r.pool.Exec(ctx, `UPDATE periodic_jobs SET paused_at = NULL, next_run_at = ?, updated_at = td_now() WHERE id = ?`, next, id); err != nil {
		return PeriodicJob{}, err
	}
	rec, err := r.getPeriodicRecord(ctx, id)
	if err != nil {
		return PeriodicJob{}, err
	}
	return periodicJobFromRecord(rec), nil
}

func rawArgs(value any) map[string]json.RawMessage {
	encoded, _ := json.Marshal(value)
	result := map[string]json.RawMessage{}
	_ = json.Unmarshal(encoded, &result)
	return result
}

func defaultQueue(value string) string {
	if strings.TrimSpace(value) == "" {
		return "default"
	}
	return value
}

func defaultPriority(value int) int {
	if value <= 0 {
		return 1
	}
	return value
}

func defaultMaxAttempts(value int) int {
	if value <= 0 {
		return 25
	}
	return value
}

func defaultTimezone(value string) string {
	if strings.TrimSpace(value) == "" {
		return "UTC"
	}
	return value
}

func (r *Runtime) Create(ctx context.Context, input CreateInput) (Job, error) {
	if r == nil || r.pool == nil {
		return Job{}, ErrRuntimeNotConfigured
	}
	kind := strings.TrimSpace(input.Kind)
	if kind != UploadCleanupSweepKind && kind != EventCleanupKind && kind != TrashCleanupSweepKind && kind != PurgeSweepKind && kind != OrphanCleanupKind {
		return Job{}, fmt.Errorf("unsupported job kind %q", kind)
	}
	if input.Args == nil {
		input.Args = map[string]json.RawMessage{}
	}
	encoded, err := json.Marshal(input.Args)
	if err != nil {
		return Job{}, fmt.Errorf("encode job args: %w", err)
	}
	rec, err := r.insertRawJob(ctx, kind, encoded, InsertOpts{Queue: input.Queue, Priority: input.Priority, MaxAttempts: input.MaxAttempts, Tags: input.Tags})
	if err != nil {
		return Job{}, fmt.Errorf("create job: %w", err)
	}
	return jobFromRecord(rec), nil
}

// insertRawJob inserts pre-encoded args (used by the generic Create API).
func (r *Runtime) insertRawJob(ctx context.Context, kind string, encoded []byte, opts InsertOpts) (jobRecord, error) {
	tags, _ := json.Marshal(opts.Tags)
	if tags == nil {
		tags = []byte("[]")
	}
	row := r.pool.Writer().QueryRowContext(ctx, `INSERT INTO jobs (kind, queue, state, args, priority, max_attempts, tags)
		VALUES (?, ?, 'available', ?, ?, ?, ?) RETURNING id`, kind, defaultQueue(opts.Queue), string(encoded), defaultPriority(opts.Priority), defaultMaxAttempts(opts.MaxAttempts), string(tags))
	var id int64
	if err := row.Scan(&id); err != nil {
		return jobRecord{}, fmt.Errorf("insert job: %w", err)
	}
	r.poke()
	return r.getRecord(ctx, id)
}

var _ = sql.ErrNoRows
