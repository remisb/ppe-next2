package jobs

import (
	"context"
	"testing"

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
