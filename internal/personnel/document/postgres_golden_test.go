package document

import (
	"context"
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/aiusage"
)

// A16 moves identity documents into the Document Vault (ADR 0010). These
// tests pin, through the real repository, what the move must keep: the day
// each personnel file is shredded, and every event's payload. A16-3 and
// A16-5 run them unchanged.

// TestPostgresRetentionDueDays: for each case, the first day the shredding
// (the vault's since A16-5, shredDue) shreds the file, and that it does not
// the day before; "" when it never does. The organisation's days are Vilnius's, as in production.
func TestPostgresRetentionDueDays(t *testing.T) {
	vilnius, err := time.LoadLocation("Europe/Vilnius")
	if err != nil {
		t.Fatal(err)
	}
	type state struct {
		endedOn   string // vault.people.employment_ended_on
		deletedAt string // employees.deleted_at, a timestamp with its zone
		hold      string // vault.people.hold_until
		employed  string // employments.ended_on, which Personnel files does not read
	}
	for _, tc := range []struct {
		name   string
		months int
		state  state
		first  string // the first day the file is shredded
	}{
		{"36 months to the day", 36, state{endedOn: "2023-11-05"}, "2026-11-05"},
		{"12 months from a leap day", 12, state{endedOn: "2024-02-29"}, "2025-02-28"},
		{"a month end the due month lacks", 42, state{endedOn: "2023-05-31"}, "2026-11-30"},
		{"one month from 31 January", 1, state{endedOn: "2026-01-31"}, "2026-02-28"},
		{"1200 months", 1200, state{endedOn: "2020-06-15"}, "2120-06-15"},
		{"deleted with no end date: the deletion's day in UTC", 36,
			state{deletedAt: "2023-11-05 01:00:00+02"}, "2026-11-04"},
		{"an end date wins over the deletion", 36,
			state{endedOn: "2026-01-01", deletedAt: "2020-01-01 12:00:00+00"}, "2029-01-01"},
		{"held through the due day", 36, state{endedOn: "2023-11-05", hold: "2026-11-05"}, "2026-11-06"},
		{"the employment's own end is not read", 36, state{employed: "2020-01-01"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			at := today
			clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return at }
			setDay := func(day string) {
				d, err := time.Parse(time.DateOnly, day)
				if err != nil {
					t.Fatal(err)
				}
				mu.Lock()
				at = d.Add(12 * time.Hour)
				mu.Unlock()
			}
			ledger := &laterLedger{}
			svc, owner, actor, app := pgSetupWith(t, WithClock(clock), WithLocation(vilnius))
			ledger.store = aiusage.NewPostgresStore(app) // as ppe_app, through the owner's function
			ctx := context.Background()
			doc, err := svc.Save(ctx, passportParams(t, jonas, uuid.Nil), actor)
			if err != nil {
				t.Fatal(err)
			}
			emp, s := doc.EmployeeID, tc.state
			for _, q := range []struct {
				set  string
				sql  string
				args []any
			}{
				{s.endedOn, `UPDATE vault.people SET employment_ended_on = $2 WHERE employee_id = $1`, []any{emp, s.endedOn}},
				{s.hold, `UPDATE vault.people SET hold_until = $2, hold_reason = 'A dispute' WHERE employee_id = $1`, []any{emp, s.hold}},
				{s.deletedAt, `UPDATE employees SET deleted_at = $2::timestamptz, deleted_by_user_id = $3 WHERE id = $1`, []any{emp, s.deletedAt, actor}},
				{s.employed, `UPDATE employments SET ended_on = $2 WHERE employee_id = $1`, []any{emp, s.employed}},
			} {
				if q.set == "" {
					continue
				}
				if _, err := owner.Exec(ctx, q.sql, q.args...); err != nil {
					t.Fatal(err)
				}
			}
			aiCall(t, owner, actor, emp)

			if tc.first == "" {
				setDay("2200-01-01")
				if res, err := shredDue(t, svc, tc.months, ledger); err != nil || res.People != 0 {
					t.Errorf("in 2200: shredded %+v, %v; want never", res, err)
				}
				return
			}
			first, _ := time.Parse(time.DateOnly, tc.first)
			setDay(first.AddDate(0, 0, -1).Format(time.DateOnly))
			if res, err := shredDue(t, svc, tc.months, ledger); err != nil || res.People != 0 {
				t.Fatalf("the day before %s: shredded %+v, %v", tc.first, res, err)
			}
			setDay(tc.first)
			if res, err := shredDue(t, svc, tc.months, ledger); err != nil || res.People != 1 {
				t.Fatalf("on %s: shredded %+v, %v; want the file", tc.first, res, err)
			}
			if n := count(t, owner, `SELECT count(*) FROM vault.people WHERE employee_id = $1`, emp); n != 0 {
				t.Error("the file's subject is still there")
			}
			if n := count(t, owner, `SELECT count(*) FROM ai_usage WHERE employee_id = $1`, emp); n != 0 {
				t.Error("the AI usage ledger still names the shredded person")
			}
			if n := count(t, owner, `SELECT count(*) FROM ai_usage`); n != 1 {
				t.Errorf("the AI usage ledger has %d calls, want the call kept", n)
			}
		})
	}
}

// laterLedger is the AI usage ledger on the app's pool, which pgSetupWith
// makes after the service's options.
type laterLedger struct{ store *aiusage.PostgresStore }

func (l *laterLedger) ClearEmployee(ctx context.Context, employeeID uuid.UUID) error {
	return l.store.ClearEmployee(ctx, employeeID)
}

// aiCall writes one AI colour-photo call about employee, by user.
func aiCall(t *testing.T, owner *pgxpool.Pool, user, employee uuid.UUID) {
	t.Helper()
	if _, err := owner.Exec(context.Background(), `INSERT INTO ai_usage (id, at, operation, provider, model, outcome,
		cost_micro_usd, prices, duration_ms, user_id, source, request_id, employee_id)
		VALUES ($1, now(), 'portrait.colorize', 'openai', 'gpt-image-1', 'ok', 1000, '{}', 10, $2, 'docs-import', 'r1', $3)`,
		uuid.New(), user, employee); err != nil {
		t.Fatal(err)
	}
}

var updatePersonnelEvents = flag.Bool("update-personnel-events", false, "rewrite testdata/personnel-events.golden")

// TestPostgresEventsKeepTheirPayloads records a person's whole file, from
// two saves to its shredding, and compares the trail (each event's name,
// entity, actor and payloads, ids named by their first appearance) with
// testdata/personnel-events.golden. Event names and payloads never change
// (ADR 0003), so the vault must record exactly these.
func TestPostgresEventsKeepTheirPayloads(t *testing.T) {
	var mu sync.Mutex
	at := today
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); at = at.Add(time.Second); return at }
	svc, owner, actor, _ := pgSetupWith(t, WithClock(clock))
	ctx := context.Background()

	first, err := svc.Save(ctx, passportParams(t, jonas, uuid.Nil), actor)
	if err != nil {
		t.Fatal(err)
	}
	emp := first.EmployeeID
	renewed := jonas
	renewed.number, renewed.expiry = "93456789", "360101"
	p := passportParams(t, renewed, emp)
	p.AddToEmployeeRecord, p.Take, p.IssuedOn = true, []Take{TakeBirthDate, TakeSex}, "2026-01-02"
	p.Copies[SidePortrait] = jpegBytes(t, 20, 25)
	second, err := svc.Save(ctx, p, actor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Show(ctx, second.ID, actor, EveryDocument); err != nil {
		t.Fatal(err)
	}
	for _, side := range []Side{SidePage, SidePortrait} {
		if _, err := svc.ShowCopy(ctx, second.ID, side, actor, EveryDocument); err != nil {
			t.Fatal(err)
		}
	}
	steps := []func() error{
		func() error { return svc.SetEmployeeRecord(ctx, second.ID, false, actor) },
		func() error { _, err := svc.SetEmploymentEnded(ctx, emp, ptr("2023-01-01"), actor); return err },
		func() error { _, err := svc.SetEmploymentEnded(ctx, emp, nil, actor); return err },
		func() error { _, err := svc.SetEmploymentEnded(ctx, emp, ptr("2023-01-02"), actor); return err },
		func() error { _, err := svc.SetHold(ctx, emp, ptr("2027-01-31"), "A dispute", actor); return err },
		func() error { _, err := svc.SetHold(ctx, emp, nil, "", actor); return err },
		func() error { return svc.Remove(ctx, first.ID, actor) },
	}
	for i, step := range steps {
		if err := step(); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}
	if res, err := shredDue(t, svc, 36, nil); err != nil || res.People != 1 {
		t.Fatalf("shred = %+v, %v", res, err)
	}

	rows, err := owner.Query(ctx, `SELECT event, entity_type, entity_id::text, coalesce(actor_user_id::text, '-'),
		coalesce(before::text, '-'), coalesce(after::text, '-')
		FROM audit_events WHERE entity_id = $1 ORDER BY occurred_at, event`, emp)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var event, entity, id, by, before, after string
		if err := rows.Scan(&event, &entity, &id, &by, &before, &after); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, "%s %s %s by %s\n  before %s\n  after  %s\n", event, entity, id, by, before, after)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	got := nameIDs(b.String(), map[string]string{emp.String(): "<employee>", actor.String(): "<actor>",
		first.ID.String(): "<first document>", second.ID.String(): "<second document>"})

	const golden = "testdata/personnel-events.golden"
	if *updatePersonnelEvents {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v (go test -run TestPostgresEventsKeepTheirPayloads -update-personnel-events writes it)", err)
	}
	if got != string(want) {
		t.Errorf("the trail changed; got:\n%s\nwant:\n%s", got, want)
	}
}

var uuidRE = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

// nameIDs replaces the known ids with their names and any other id with
// <id N>, numbered by first appearance.
func nameIDs(s string, known map[string]string) string {
	n := 0
	return uuidRE.ReplaceAllStringFunc(s, func(id string) string {
		if name, ok := known[id]; ok {
			return name
		}
		n++
		known[id] = fmt.Sprintf("<id %d>", n)
		return known[id]
	})
}
