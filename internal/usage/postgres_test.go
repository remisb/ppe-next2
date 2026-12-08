package usage

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/db/dbtest"
)

// Usage's sign-ins per day count a sign-in with a second factor once, when
// its code finishes it (A12-5b: the password's sign_in, mfa_pending, waits),
// and a wrong code as a failure.
func TestPostgresSignInsPerDay(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `SET LOCAL identity.allow_truncate = on; TRUNCATE identity.auth_events`); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	for _, e := range []struct{ kind, reason string }{
		{"sign_in", ""}, {"sign_in", "mfa_pending"}, {"mfa_failed", ""}, {"sign_in", "otp"},
		{"sign_in", "mfa_pending"}, {"sign_in_failed", "bad_password"},
	} {
		if _, err := pool.Exec(ctx, `INSERT INTO identity.auth_events (id, at, kind, reason) VALUES (gen_random_uuid(), $1, $2, $3)`,
			now, e.kind, e.reason); err != nil {
			t.Fatal(err)
		}
	}
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	r, err := NewPostgresStore(pool).Read(ctx, Window{Loc: time.UTC, Now: now, FirstDay: day.AddDate(0, 0, -(Days - 1)), FirstWeek: day.AddDate(0, 0, -7*12)})
	if err != nil {
		t.Fatal(err)
	}
	if got, failed := r.SignIns[Days-1], r.Failed[Days-1]; got != 2 || failed != 2 {
		t.Errorf("today: %d sign-ins, %d failed; want 2 and 2", got, failed)
	}
}
