package jobs

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/db/dbtest"
)

// Of two runners at once only one runs; once it is done the lock is free.
func TestPostgresLeaderRunsOne(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	const key = 0x5050_4554_4553_54 // a test's own key
	inner := false
	ran, err := Leader(ctx, pool, key, func(ctx context.Context) {
		other, err := Leader(ctx, pool, key, func(context.Context) { inner = true })
		if err != nil || other {
			t.Errorf("a second runner while the first holds the lock: ran %v, %v", other, err)
		}
	})
	if err != nil || !ran || inner {
		t.Fatalf("first runner ran %v (%v), second ran %v", ran, err, inner)
	}
	if again, err := Leader(ctx, pool, key, func(context.Context) {}); err != nil || !again {
		t.Errorf("after the first is done: ran %v, %v", again, err)
	}
}

// The lock is held outside the pool: with a pool of one connection, fn's own
// query still gets it (it would wait for ever were the lock on a pooled one).
func TestPostgresLeaderLeavesThePoolFree(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var one int
	ran, err := Leader(ctx, pool, 0x5050_4554_4553_55, func(ctx context.Context) {
		if err := pool.QueryRow(ctx, `SELECT 1`).Scan(&one); err != nil {
			t.Errorf("a query in fn: %v", err)
		}
	})
	if err != nil || !ran || one != 1 {
		t.Fatalf("ran %v, %v, got %d", ran, err, one)
	}
}
