// Package jobs runs named tasks in order, as the upkeep does, and keeps one
// runner at a time across processes with a Postgres advisory lock: the one
// implementation behind the API's hourly upkeep and the worker's.
package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Task is one named step. Its error is logged as "<Name> failed" and marks
// the run failed; the next tasks still run.
type Task struct {
	Name string
	Run  func(ctx context.Context) error
}

// ErrPartly is what a task returns when it did its work but some of it
// failed and was logged by the task itself: the run is failed, nothing more
// is logged.
var ErrPartly = errors.New("failed in part")

// Result is what one task did.
type Result struct {
	Name   string `json:"name"`
	TookMs int64  `json:"took_ms"`
	Failed bool   `json:"failed,omitempty"`
}

// Run runs tasks in order and says what each did, and whether any failed. An
// error after ctx ended is not a failure: the process is stopping.
func Run(ctx context.Context, logger *slog.Logger, tasks []Task) ([]Result, bool) {
	results := make([]Result, 0, len(tasks))
	failed := false
	for _, t := range tasks {
		start := time.Now()
		err := t.Run(ctx)
		r := Result{Name: t.Name, TookMs: time.Since(start).Milliseconds()}
		if err != nil && ctx.Err() == nil {
			r.Failed, failed = true, true
			if !errors.Is(err, ErrPartly) {
				logger.Error(t.Name+" failed", slog.Any("error", err))
			}
		}
		results = append(results, r)
	}
	return results, failed
}

// Leader runs fn only while it holds the advisory lock key: with an API and
// a worker, or an old and a new process during a deploy, one runs and the
// others skip. It reports whether fn ran. The lock is held on a connection of
// its own, outside pool, and closing that connection releases it: fn's
// queries never wait for a connection the lock holds, and no pooled
// connection ever keeps the lock.
func Leader(ctx context.Context, pool *pgxpool.Pool, key int64, fn func(ctx context.Context)) (bool, error) {
	conn, err := pgx.ConnectConfig(ctx, pool.Config().ConnConfig.Copy())
	if err != nil {
		return false, err
	}
	defer func() {
		closing, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = conn.Close(closing)
	}()
	var got bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, key).Scan(&got); err != nil || !got {
		return false, err
	}
	fn(ctx)
	return true, nil
}
