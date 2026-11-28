package retention

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/db/dbtest"
)

// Personnel files decided their due day in SQL, as end + make_interval(months
// => n). AddMonths must give the same day for every day and period, so moving
// the rule out of SQL moves no file's shredding by a day.
func TestPostgresAddMonthsMatchesSQL(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	for _, n := range []int{1, 2, 12, 13, 36, 120} {
		rows, err := pool.Query(ctx, `SELECT d::date::text, (d::date + make_interval(months => $1))::date::text
			FROM generate_series('2026-01-01'::date, '2028-12-31'::date, '1 day') d`, n)
		if err != nil {
			t.Fatal(err)
		}
		checked := 0
		for rows.Next() {
			var day, want string
			if err := rows.Scan(&day, &want); err != nil {
				t.Fatal(err)
			}
			got, err := (Class{Months: n, Count: ExactDay}).DueDay(day)
			if err != nil || got != want {
				t.Fatalf("%s + %d months: Go %s, Postgres %s", day, n, got, want)
			}
			checked++
		}
		if rows.Err() != nil || checked != 1096 {
			t.Fatalf("%d days checked, %v", checked, rows.Err())
		}
	}
}
