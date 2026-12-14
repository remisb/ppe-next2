package employee

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/remisb/ppe-next2/internal/db/dbtest"
)

// newTestPool connects to the package's database, dbtest.DSN (skipping when unset), empties the
// tables and inserts one user to act as the actor.
func newTestPool(t *testing.T) (*pgxpool.Pool, uuid.UUID) {
	t.Helper()
	dsn := dbtest.DSN(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `SET LOCAL ppe.allow_truncate = on; SET LOCAL identity.allow_truncate = on; TRUNCATE identity.users, identity.auth_events, users CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	actor := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, name, created_at, updated_at,
		created_by_user_id, updated_by_user_id) VALUES ($1, 'Actor', now(), now(), $1, $1)`, actor); err != nil {
		t.Fatalf("insert actor: %v", err)
	}
	return pool, actor
}

func countEvents(t *testing.T, pool *pgxpool.Pool, id uuid.UUID, event string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM audit_events WHERE entity_id = $1 AND event = $2`, id, event).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPostgresEmployeeLifecycle(t *testing.T) {
	pool, actor := newTestPool(t)
	svc := NewService(NewPostgresRepository(pool))
	ctx := context.Background()

	e, err := svc.Create(ctx, Params{FirstName: "Jonas", LastName: "Petraitis", Code: sp2("W-1"), HeightCm: ip(181)}, everything, actor)
	if err != nil {
		t.Fatal(err)
	}
	if countEvents(t, pool, e.ID, EventCreated) != 1 {
		t.Error("created event missing")
	}
	got, err := svc.Get(ctx, e.ID)
	if err != nil || got.Code == nil || *got.Code != "W-1" || *got.HeightCm != 181 || got.ClothingSize != nil {
		t.Fatalf("get = %+v, %v", got, err)
	}

	if _, err := svc.UpdateSizes(ctx, e.ID, SizesParams{HeightCm: ip(181), ClothingSize: ip(54)}, actor); err != nil {
		t.Fatal(err)
	}
	if countEvents(t, pool, e.ID, EventSizesChanged) != 1 {
		t.Error("sizes_changed event missing")
	}
	if got, err := svc.Get(ctx, e.ID); err != nil || got.ClothingSize == nil || *got.ClothingSize != 54 {
		t.Errorf("clothing size = %v, %v; want 54", got.ClothingSize, err)
	}

	res, err := svc.Search(ctx, "petr")
	if err != nil || len(res) != 1 {
		t.Errorf("search = %d, %v", len(res), err)
	}
	if res, _ := svc.Search(ctx, "%"); len(res) != 0 {
		t.Errorf("LIKE wildcard matched %d rows", len(res))
	}

	// The preferred language is stored, replaced by an update and cleared by one without it.
	if _, err := svc.Update(ctx, e.ID, Params{FirstName: "Jonas", LastName: "Petraitis", Code: sp2("W-1"), PreferredLanguage: sp2("ru")}, everything, actor); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.Get(ctx, e.ID); err != nil || got.PreferredLanguage == nil || *got.PreferredLanguage != "ru" {
		t.Errorf("preferred language = %v, %v; want ru", got.PreferredLanguage, err)
	}
	if _, err := svc.Update(ctx, e.ID, Params{FirstName: "Jonas", LastName: "Petraitis", Code: sp2("W-1")}, everything, actor); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Get(ctx, e.ID); got.PreferredLanguage != nil {
		t.Errorf("preferred language = %v after an update without it; want none", *got.PreferredLanguage)
	}
	// The database refuses a language the app does not speak, whatever the caller.
	if _, err := pool.Exec(ctx, `UPDATE employees SET preferred_language = 'de' WHERE id = $1`, e.ID); err == nil {
		t.Error("preferred_language 'de' was accepted")
	}

	if _, err := svc.Create(ctx, Params{FirstName: "X", LastName: "Y", Code: sp2("w-1")}, everything, actor); !errors.Is(err, ErrCodeTaken) {
		t.Errorf("duplicate code err = %v", err)
	}
	if err := svc.Delete(ctx, e.ID, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Get(ctx, e.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("get deleted err = %v", err)
	}
	if _, err := svc.Create(ctx, Params{FirstName: "X", LastName: "Y", Code: sp2("w-1")}, everything, actor); err != nil {
		t.Errorf("code reuse after delete: %v", err)
	}
}

// TestPostgresClothingSizeCheck proves the CHECK from migration 0012 agrees
// with size.IsClothingNumber: even EU sizes 44–66 only.
func TestPostgresClothingSizeCheck(t *testing.T) {
	pool, actor := newTestPool(t)
	svc := NewService(NewPostgresRepository(pool))
	ctx := context.Background()
	e, err := svc.Create(ctx, Params{FirstName: "A", LastName: "B"}, everything, actor)
	if err != nil {
		t.Fatal(err)
	}
	for n := 42; n <= 68; n++ {
		_, err := pool.Exec(ctx, `UPDATE employees SET clothing_size = $2 WHERE id = $1`, e.ID, n)
		if ok := n%2 == 0 && n >= 44 && n <= 66; ok != (err == nil) {
			t.Errorf("clothing_size %d: err = %v", n, err)
		}
	}
}

// TestPostgresFailedWriteRecordsNoEvent proves the event commits with the
// change: a write that fails leaves no audit row behind.
func TestPostgresFailedWriteRecordsNoEvent(t *testing.T) {
	pool, _ := newTestPool(t)
	svc := NewService(NewPostgresRepository(pool))
	ghost := uuid.New() // not a user: the actor FK fails
	id := uuid.New()
	svc.newID = func() uuid.UUID { return id }
	if _, err := svc.Create(context.Background(), Params{FirstName: "A", LastName: "B"}, everything, ghost); !errors.Is(err, ErrActorNotFound) {
		t.Fatalf("err = %v, want ErrActorNotFound", err)
	}
	if countEvents(t, pool, id, EventCreated) != 0 {
		t.Error("audit row survived a failed write")
	}
}

// TestPostgresMigris: Migris's columns (migration 0089) are read and written,
// kept by the employee's other writes and by a merge, and the CHECKs refuse
// an answer without a submission (WARE-70).
func TestPostgresMigris(t *testing.T) {
	pool, actor := newTestPool(t)
	svc := NewService(NewPostgresRepository(pool))
	ctx := context.Background()
	e, err := svc.Create(ctx, Params{FirstName: "Ravi", LastName: "Kumar"}, everything, actor)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Get(ctx, e.ID); got.Migris != nil {
		t.Fatalf("new person has Migris %+v", got.Migris)
	}
	if _, err := svc.SubmitMigris(ctx, e.ID, "2026-12-01", everything, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateMigris(ctx, e.ID, MigrisParams{Status: MigrisApproved, RespondedOn: sp2("2026-12-09"), ValidUntil: sp2("2028-12-08")}, everything, actor); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Get(ctx, e.ID); got.Migris == nil || got.Migris.ValidUntil == nil || *got.Migris.ValidUntil != "2028-12-08" {
		t.Fatalf("valid until read back = %+v", got.Migris)
	}
	if _, err := svc.UpdateMigris(ctx, e.ID, MigrisParams{Status: MigrisRejected, RespondedOn: sp2("2026-12-09"), Notes: "Missing contract"}, everything, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, e.ID, Params{FirstName: "Ravi", LastName: "Kumaras", Notes: "x"}, everything, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateSizes(ctx, e.ID, SizesParams{HeightCm: ip(180)}, actor); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(ctx, e.ID)
	want := Migris{SubmittedOn: "2026-12-01", Status: MigrisRejected, RespondedOn: sp2("2026-12-09"), Notes: "Missing contract"}
	if err != nil || got.Migris == nil || got.Migris.SubmittedOn != want.SubmittedOn || got.Migris.Status != want.Status ||
		*got.Migris.RespondedOn != *want.RespondedOn || got.Migris.Notes != want.Notes {
		t.Fatalf("read back = %+v, %v; want %+v", got.Migris, err, want)
	}
	if countEvents(t, pool, e.ID, EventMigrisSubmitted) != 1 || countEvents(t, pool, e.ID, EventMigrisUpdated) != 2 {
		t.Error("Migris events missing")
	}

	for _, sql := range []string{
		`UPDATE employees SET migris_submitted_on = NULL, migris_status = NULL WHERE id = $1`,
		`UPDATE employees SET migris_status = 'lost' WHERE id = $1`,
		`UPDATE employees SET migris_responded_on = '2026-11-01' WHERE id = $1`,
		`UPDATE employees SET migris_submitted_on = NULL, migris_status = NULL, migris_responded_on = NULL, migris_notes = '' WHERE id = $1`,
	} {
		if _, err := pool.Exec(ctx, sql, e.ID); err == nil {
			t.Errorf("%s: no error", sql)
		}
	}

	// A merge keeps the removed record's submission when the kept one has none.
	keep, err := svc.Create(ctx, Params{FirstName: "Ravi", LastName: "K"}, everything, actor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Merge(ctx, keep.ID, e.ID, Params{FirstName: "Ravi", LastName: "Kumar"}, everything, actor); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.Get(ctx, keep.ID); err != nil || got.Migris == nil || got.Migris.Status != MigrisRejected {
		t.Errorf("merged = %+v, %v", got.Migris, err)
	}
}
