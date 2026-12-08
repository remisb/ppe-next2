package security

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/db/dbtest"
)

// newTestPool connects to the package's database, dbtest.DSN, skipping when it is unset, and
// empties users, identity's users, sessions and log, and the audit trail.
func newTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := dbtest.DSN(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `SET LOCAL ppe.allow_truncate = on; SET LOCAL identity.allow_truncate = on; TRUNCATE identity.users, identity.auth_events, users, audit_events CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	return pool
}

// insertUser makes a user as the API does since A12-4b: PPE's row and
// identity's.
func insertUser(t *testing.T, pool *pgxpool.Pool, name string, created time.Time, lastSignIn *time.Time) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO users (id, name, created_at, updated_at, created_by_user_id, updated_by_user_id)
		VALUES ($1, $2, $3, $3, $1, $1)`, id, name, created); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO identity.users (id, email, name, password_hash, created_at, updated_at, last_sign_in_at)
		VALUES ($1, $2, $3, 'x', $4, $4, $5)`, id, strings.ToLower(name)+"@example.com", name, created, lastSignIn); err != nil {
		t.Fatal(err)
	}
	return id
}

// event is one row of identity's security log, as identity writes it.
type event struct {
	at                       time.Time
	kind                     Kind
	user                     uuid.UUID
	email                    []byte
	reason, ip, ua, req, src string
}

func insertEvent(t *testing.T, pool *pgxpool.Pool, e event) {
	t.Helper()
	var user *uuid.UUID
	if e.user != uuid.Nil {
		user = &e.user
	}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO identity.auth_events (id, at, kind, user_id, email_index, reason, ip, user_agent, request_id, source)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		e.at, string(e.kind), user, e.email, e.reason, e.ip, e.ua, e.req, e.src); err != nil {
		t.Fatal(err)
	}
}

// insertSession is a sign-in of user's in identity, used at used.
func insertSession(t *testing.T, pool *pgxpool.Pool, user uuid.UUID, used, idle, expires time.Time, ua string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO identity.sessions (id, token_hash, user_id, keep_signed_in, created_at, authenticated_at, aal,
			last_used_at, idle_expires_at, expires_at, user_agent, ip)
		VALUES (gen_random_uuid(), sha256(gen_random_uuid()::text::bytea), $1, true, $2, $2, 1, $2, $3, $4, $5, '203.0.113.1')`,
		user, used, idle, expires, ua); err != nil {
		t.Fatal(err)
	}
}

// The Security screen reads identity's log with PPE's names, newest first,
// a page at a time; the log is never changed, and the purge deletes only
// rows over 30 days old.
func TestPostgresSecurityLog(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	store := NewPostgresStore(pool)
	svc := NewService(store, Config{Key: []byte(strings.Repeat("k", 32))}, WithClock(func() time.Time { return now }))
	ona := insertUser(t, pool, "Ona", now, nil)
	hash := svc.EmailHash("ona@example.com")
	ghost := svc.EmailHash("ghost@example.com")

	insertEvent(t, pool, event{at: now, kind: KindSignInFailed, email: ghost, reason: ReasonUnknownEmail})
	insertEvent(t, pool, event{at: now.Add(time.Second), kind: KindSignInFailed, user: ona, email: hash, reason: ReasonBadPassword})
	insertEvent(t, pool, event{at: now.Add(2 * time.Second), kind: KindSignInFailed, user: ona, email: hash, reason: ReasonBadPassword})
	insertEvent(t, pool, event{at: now.Add(3 * time.Second), kind: KindSignIn, user: ona, email: hash,
		ip: "203.0.113.9", ua: "Firefox", req: "req-1", src: string(audit.SourceAdmin)})

	page, err := svc.List(ctx, Filter{PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Events) != 2 || page.Next == nil || page.Events[0].Kind != KindSignIn {
		t.Fatalf("first page = %+v", page)
	}
	e := page.Events[0]
	if *e.UserName != "Ona" || *e.UserEmail != "ona@example.com" || *e.IP != "203.0.113.9" || *e.UserAgent != "Firefox" ||
		*e.RequestID != "req-1" || *e.Source != audit.SourceAdmin || e.EmailRef == nil || len(*e.EmailRef) != 8 || e.Reason != nil {
		t.Errorf("entry = %+v", e)
	}
	c, _ := audit.ParseCursor(*page.Next)
	rest, err := svc.List(ctx, Filter{After: &c})
	if err != nil || len(rest.Events) != 2 || rest.Next != nil || rest.Events[1].UserID != nil || *rest.Events[1].Reason != ReasonUnknownEmail ||
		rest.Events[1].IP != nil || rest.Events[1].Source != nil {
		t.Errorf("second page = %+v, %v", rest, err)
	}
	if only, _ := svc.List(ctx, Filter{UserID: &ona, Kind: KindSignInFailed}); len(only.Events) != 2 {
		t.Errorf("Ona's failures = %d", len(only.Events))
	}

	// Rows are never changed, and only the purge deletes, never recent ones.
	if _, err := pool.Exec(ctx, `UPDATE identity.auth_events SET ip = ''`); err == nil {
		t.Error("UPDATE allowed")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM identity.auth_events`); err == nil {
		t.Error("DELETE allowed outside the purge")
	}
	insertEvent(t, pool, event{at: time.Now().Add(-200 * 24 * time.Hour), kind: KindSignInFailed, email: ghost, reason: ReasonUnknownEmail})
	// Sign-ins that ended or expired over 30 days ago go with it; recent ones stay.
	long := time.Now().Add(-40 * 24 * time.Hour)
	insertSession(t, pool, ona, long, long, long, "Expired long ago")
	insertSession(t, pool, ona, now, now.Add(time.Hour), now.Add(time.Hour), "Ended now")
	if _, err := pool.Exec(ctx, `UPDATE identity.sessions SET ended_at = now(), end_reason = 'signed_out' WHERE user_agent = 'Ended now'`); err != nil {
		t.Fatal(err)
	}
	n, err := store.Purge(ctx, time.Now().Add(-180*24*time.Hour))
	if err != nil || n != 1 {
		t.Errorf("purge = %d, %v; want the one old row", n, err)
	}
	var kept []string
	rows, err := pool.Query(ctx, `SELECT user_agent FROM identity.sessions WHERE user_id = $1 ORDER BY 1`, ona)
	if err != nil {
		t.Fatal(err)
	}
	if kept, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil || !slices.Equal(kept, []string{"Ended now"}) {
		t.Errorf("sign-ins kept %v, %v", kept, err)
	}
	if _, err := store.Purge(ctx, time.Now()); err == nil {
		t.Error("the purge deleted rows younger than 30 days")
	}
}

func TestPostgresSessionsAndReview(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	store := NewPostgresStore(pool)
	svc := NewService(store, Config{}, WithClock(func() time.Time { return now }))

	recent := now.Add(-time.Hour)
	ana := insertUser(t, pool, "Ana", now.Add(-200*24*time.Hour), &recent)
	bo := insertUser(t, pool, "Bo", now.Add(-200*24*time.Hour), nil)
	if _, err := pool.Exec(ctx, `
		TRUNCATE access.grants, access.role_actions, access.roles, access.versions;
		INSERT INTO access.roles (id, key, name, builtin, guarded, created_at, updated_at) VALUES
			('a0e1d000-0000-4000-8000-000000000001', 'admin', 'Administrator', true, true, now(), now());
		INSERT INTO access.roles (id, name, created_at, updated_at) VALUES
			('b0000000-0000-4000-8000-000000000001', 'Storekeeper', now(), now()),
			('b0000000-0000-4000-8000-000000000002', 'Unused', now(), now());
		INSERT INTO access.role_actions VALUES
			('a0e1d000-0000-4000-8000-000000000001', 'identity.user.write'),
			('a0e1d000-0000-4000-8000-000000000001', 'audit.event.read'),
			('b0000000-0000-4000-8000-000000000001', 'audit.event.read');
		INSERT INTO access.grants (id, principal_kind, principal_id, role_id, scope_type, scope_id, granted_at) VALUES
			(gen_random_uuid(), 'user', '`+ana.String()+`', 'a0e1d000-0000-4000-8000-000000000001', 'tenant', '00000000-0000-0000-0000-000000000001', now()),
			(gen_random_uuid(), 'user', '`+ana.String()+`', 'b0000000-0000-4000-8000-000000000001', 'tenant', '00000000-0000-0000-0000-000000000001', now());`); err != nil {
		t.Fatal(err)
	}
	insertSession(t, pool, ana, recent, now.Add(time.Hour), now.Add(2*time.Hour), "Firefox")
	insertSession(t, pool, ana, recent, recent, recent, "Expired")
	// A sign-in still waiting for a second factor is no device.
	insertSession(t, pool, ana, recent, now.Add(time.Hour), now.Add(time.Hour), "Waiting")
	if _, err := pool.Exec(ctx, `UPDATE identity.sessions SET mfa_pending = true WHERE user_agent = 'Waiting'`); err != nil {
		t.Fatal(err)
	}

	live, err := svc.Sessions(ctx)
	if err != nil || len(live) != 1 || live[0].UserName != "Ana" || live[0].UserAgent != "Firefox" || !live[0].ExpiresAt.Equal(now.Add(time.Hour)) {
		t.Fatalf("live sessions = %+v, %v", live, err)
	}

	r, err := svc.Review(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Users) != 2 || r.Users[0].ID != ana || r.Users[1].ID != bo {
		t.Fatalf("users = %+v", r.Users)
	}
	a := r.Users[0]
	if a.LiveSessions != 1 || len(a.Roles) != 2 || a.Roles[0].Name != "Administrator" ||
		strings.Join(a.Permissions, ",") != "audit.event.read,identity.user.write" || strings.Join(a.Flags, ",") != FlagAdministrator {
		t.Errorf("Ana = %+v", a)
	}
	if b := r.Users[1]; len(b.Roles) != 0 || len(b.Permissions) != 0 || strings.Join(b.Flags, ",") != "no_sign_in,dormant" {
		t.Errorf("Bo = %+v", b)
	}
	if len(r.UnusedRoles) != 1 || r.UnusedRoles[0].Name != "Unused" || r.LastReview != nil {
		t.Errorf("unused %+v, last %+v", r.UnusedRoles, r.LastReview)
	}

	r, err = svc.MarkReviewed(ctx, ana)
	if err != nil {
		t.Fatal(err)
	}
	if r.LastReview == nil || *r.LastReview.ByName != "Ana" || !r.LastReview.At.Equal(now) {
		t.Errorf("last review = %+v", r.LastReview)
	}
	var after string
	if err := pool.QueryRow(ctx, `SELECT after::text FROM audit_events WHERE event = $1`, EventAccessReviewCompleted).Scan(&after); err != nil ||
		!strings.Contains(after, `"dormant": 1`) || !strings.Contains(after, `"administrators": 1`) {
		t.Errorf("recorded %s, %v", after, err)
	}
}

func TestPostgresSummary(t *testing.T) {
	pool := newTestPool(t)
	vilnius, _ := time.LoadLocation("Europe/Vilnius")
	now := time.Date(2026, 10, 7, 10, 0, 0, 0, time.UTC) // 13:00 in Vilnius
	svc := NewService(NewPostgresStore(pool), Config{Key: []byte(strings.Repeat("k", 32))},
		WithClock(func() time.Time { return now }), WithLocation(vilnius))
	ona := insertUser(t, pool, "Ona", now.Add(-time.Hour), nil)
	ctx := context.Background()
	at := func(d time.Duration, kind Kind, reason, email string) {
		t.Helper()
		e := event{at: now.Add(d), kind: kind, reason: reason}
		if email != "" {
			e.email = svc.EmailHash(email)
		}
		insertEvent(t, pool, e)
	}
	at(-8*24*time.Hour, KindRefreshReused, "", "")
	at(-2*24*time.Hour, KindRefreshReused, "", "")
	// Midnight in Vilnius is 21:00 UTC the day before: 13h before now.
	at(-14*time.Hour, KindSignIn, "", "ona@example.com")
	at(-12*time.Hour, KindSignIn, "", "ona@example.com")
	at(-30*time.Minute, KindSignInFailed, ReasonBadPassword, "ona@example.com")
	at(-20*time.Minute, KindSignInFailed, ReasonBadPassword, "ona@example.com")
	at(-10*time.Minute, KindReauthFailed, ReasonBadPassword, "bo@example.com")
	at(-2*time.Hour, KindSignInFailed, ReasonUnknownEmail, "x@example.com")
	// A failed password change counts as a failure too (identity's, A12-4b).
	at(-5*time.Minute, KindPasswordFailed, ReasonBadPassword, "ona@example.com")
	// A sign-in with a second factor (A12-5b): the password's sign_in waits
	// (not counted), a wrong code fails, the code's sign_in counts; another
	// left waiting counts for nothing.
	at(-4*time.Minute, KindSignIn, ReasonMFAPending, "ona@example.com")
	at(-3*time.Minute, KindMFAFailed, "", "")
	at(-2*time.Minute, KindSignIn, "otp", "")
	at(-time.Minute, KindSignIn, ReasonMFAPending, "ona@example.com")
	insertSession(t, pool, ona, now, now.Add(time.Hour), now.Add(time.Hour), "A")
	insertSession(t, pool, ona, now, now.Add(time.Hour), now.Add(time.Hour), "B")
	// The sign-in left waiting for its code is no device.
	if _, err := pool.Exec(ctx, `INSERT INTO identity.sessions (id, token_hash, user_id, keep_signed_in, created_at, authenticated_at, aal,
			mfa_pending, last_used_at, idle_expires_at, expires_at, user_agent, ip)
		VALUES (gen_random_uuid(), sha256(gen_random_uuid()::text::bytea), $1, false, $2, $2, 1, true, $2, $3, $3, 'C', '203.0.113.1')`,
		ona, now, now.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Summary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := Summary{CopiedSignIns: 1, FailedLastHour: 5, MostAtOneAccount: 3, SignInsToday: 2, FailedToday: 4, SignedIn: 1, Devices: 2}
	if got != want {
		t.Errorf("summary = %+v\nwant      %+v", got, want)
	}
}
