package events

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	tddb "github.com/tgdrive/teldrive/v2/internal/database"
	"github.com/tgdrive/teldrive/v2/internal/db/sqlcgen"
)

// listenerConfig keeps the knobs the PostgreSQL LISTEN/NOTIFY listener used.
// PingInterval now doubles as the poll interval ceiling; the poller runs at
// least twice a second so the web UI sees changes quickly.
type listenerConfig struct {
	ConnectTimeout time.Duration
	PingInterval   time.Duration
	ReconnectMin   time.Duration
	ReconnectMax   time.Duration
}

// Listener wakes local SSE subscribers when the durable event log advances.
//
// PostgreSQL could push notifications; SQLite cannot, and the app is the only
// process writing to the file, so polling the tiny user_event_stream_state
// table is both cheap and sufficient. Durable rows in user_events remain the
// single source of truth; notifications only carry a user id.
type Listener struct {
	queries *sqlcgen.Queries
	hub     *Hub
	logger  *slog.Logger
	config  listenerConfig

	mu      sync.Mutex
	cancel  context.CancelFunc
	done    chan struct{}
	running bool
}

func newListener(pool *tddb.Pool, hub *Hub, logger *slog.Logger, cfg listenerConfig) *Listener {
	if logger == nil {
		logger = slog.Default()
	}
	return &Listener{queries: sqlcgen.New(pool), hub: hub, logger: logger, config: cfg}
}

func (l *Listener) Start(ctx context.Context) error {
	if l == nil || l.queries == nil || l.hub == nil {
		return errors.New("event listener is not configured")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.running {
		return nil
	}
	serviceCtx, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	l.done = make(chan struct{})
	l.running = true
	go l.run(serviceCtx, l.done)
	return nil
}

func (l *Listener) Close(ctx context.Context) error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	if !l.running {
		l.mu.Unlock()
		return nil
	}
	cancel, done := l.cancel, l.done
	l.mu.Unlock()

	cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (l *Listener) pollInterval() time.Duration {
	interval := l.config.PingInterval
	if interval <= 0 || interval > 500*time.Millisecond {
		interval = 500 * time.Millisecond
	}
	if interval < 50*time.Millisecond {
		interval = 50 * time.Millisecond
	}
	return interval
}

func (l *Listener) run(ctx context.Context, done chan struct{}) {
	defer func() {
		l.mu.Lock()
		l.running = false
		l.cancel = nil
		close(done)
		l.mu.Unlock()
	}()

	seen := map[int64]int64{}
	ticker := time.NewTicker(l.pollInterval())
	defer ticker.Stop()
	failures := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		advanced, err := l.scan(ctx, seen)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			failures++
			if failures == 1 || failures%60 == 0 {
				l.logger.WarnContext(ctx, "event poll failed", "error", err, "failures", failures)
			}
			continue
		}
		failures = 0
		for _, userID := range advanced {
			l.hub.Notify(userID)
		}
	}
}

func (l *Listener) scan(ctx context.Context, seen map[int64]int64) ([]int64, error) {
	rows, err := l.queries.ListEventStreamStates(ctx)
	if err != nil {
		return nil, err
	}
	var advanced []int64
	for _, row := range rows {
		if row.LastEventID > seen[row.UserID] {
			seen[row.UserID] = row.LastEventID
			advanced = append(advanced, row.UserID)
		}
	}
	return advanced, nil
}
