package document

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/db/dbtest"
	"github.com/remisb/ppe-next2/internal/files"
	vaultdoc "github.com/remisb/ppe-next2/internal/vault/document"
)

// pgSetup empties the test database, adds an acting user, and returns the
// service on the real repository, connected as ppe_app (its grants), with a
// folder for the files store.
func pgSetup(t *testing.T) (*Service, *pgxpool.Pool, uuid.UUID) {
	t.Helper()
	svc, owner, actor, _ := pgSetupWith(t, WithClock(func() time.Time { return today }))
	return svc, owner, actor
}

// pgSetupWith is pgSetup with the service's options, and the app's pool too.
func pgSetupWith(t *testing.T, opts ...Option) (*Service, *pgxpool.Pool, uuid.UUID, *pgxpool.Pool) {
	t.Helper()
	dsn := dbtest.DSN(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	owner, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(owner.Close)
	if _, err := owner.Exec(ctx, `SET LOCAL ppe.allow_truncate = on; SET LOCAL identity.allow_truncate = on; TRUNCATE identity.users, identity.auth_events, users CASCADE`); err != nil {
		t.Fatal(err)
	}
	actor := uuid.New()
	if _, err := owner.Exec(ctx, `INSERT INTO users (id, name, created_at, updated_at,
		created_by_user_id, updated_by_user_id) VALUES ($1, 'Actor', now(), now(), $1, $1)`, actor); err != nil {
		t.Fatal(err)
	}
	app := dbtest.AppPool(t, owner, dsn)
	store, err := files.NewDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(NewPostgresRepository(app), testKeys(t), store, opts...)
	return svc, owner, actor, app
}

// shredDue runs the identity documents' shredding as the upkeep does: the
// vault's since A16-5 (vaultdoc.ShredPeopleDue), on svc's pool (ppe_app),
// files store, clock and time zone; forget clears AI usage (nil for none).
func shredDue(t *testing.T, svc *Service, months int, forget vaultdoc.EmployeeForgetter) (vaultdoc.ShreddedPeople, error) {
	t.Helper()
	repo := vaultdoc.NewPostgresRepository(svc.repo.(*PostgresRepository).pool)
	store, ok := svc.store.(files.Store)
	if !ok {
		t.Fatalf("the files store %T is not a files.Store", svc.store)
	}
	v := vaultdoc.NewService(repo, nil, vaultdoc.WithFiles(store), vaultdoc.WithClock(svc.now), vaultdoc.WithLocation(svc.loc),
		vaultdoc.WithPersonRetention(repo, forget))
	return v.ShredPeopleDue(context.Background(), months, quiet)
}

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPostgresSaveSupersedeAndEmployeeRecord(t *testing.T) {
	svc, owner, actor := pgSetup(t)
	ctx := context.Background()

	first, err := svc.Save(ctx, passportParams(t, jonas, uuid.Nil), actor)
	if err != nil {
		t.Fatal(err)
	}
	var first0, last0 string
	if err := owner.QueryRow(ctx, `SELECT first_name, last_name FROM employees WHERE id = $1`, first.EmployeeID).Scan(&first0, &last0); err != nil {
		t.Fatal(err)
	}
	if first0 != "Jonas" || last0 != "Pavyzdys" {
		t.Errorf("new employee = %s %s", first0, last0)
	}
	if n := count(t, owner, `SELECT count(*) FROM vault.person_keys WHERE employee_id = $1`, first.EmployeeID); n != 1 {
		t.Errorf("data keys = %d, want 1", n)
	}

	renewed := jonas
	renewed.number, renewed.expiry = "93456789", "360101"
	p := passportParams(t, renewed, first.EmployeeID)
	p.AddToEmployeeRecord = true
	p.Take = []Take{TakeBirthDate, TakeNationality}
	p.IssuedOn = "2026-01-02"
	second, err := svc.Save(ctx, p, actor)
	if err != nil {
		t.Fatal(err)
	}

	docs, err := svc.Documents(ctx, first.EmployeeID, EveryDocument)
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 2 || docs[0].ID != second.ID || docs[0].SupersededAt != nil || docs[1].SupersededAt == nil {
		t.Fatalf("documents = %+v", docs)
	}
	if d := docs[0]; d.IssuedOn == nil || *d.IssuedOn != "2026-01-02" || d.ExpiresOn != "2036-01-01" || !d.OnEmployeeRecord ||
		len(d.Copies) != 1 || d.Copies[0] != SidePage {
		t.Errorf("second document = %+v", d)
	}
	var birth, nationality *string
	if err := owner.QueryRow(ctx, `SELECT birth_date::text, nationality FROM employees WHERE id = $1`, first.EmployeeID).Scan(&birth, &nationality); err != nil {
		t.Fatal(err)
	}
	if birth == nil || *birth != "1933-09-24" || nationality == nil || *nationality != "LTU" {
		t.Errorf("employee birth date, nationality = %v, %v", birth, nationality)
	}
	if n := count(t, owner, `SELECT count(*) FROM audit_events WHERE entity_id = $1 AND event LIKE 'personnel.%'`, first.EmployeeID); n != 3 {
		t.Errorf("personnel events = %d, want recorded, superseded, recorded", n)
	}
	// PR-2: nothing read from the document in the trail, or plain in the row.
	for _, v := range []string{"91234567", "93456789", "33309240064", "1933-09-24"} {
		if n := count(t, owner, `SELECT count(*) FROM audit_events WHERE entity_id = $1
			AND (coalesce(before::text, '') LIKE '%' || $2 || '%' OR coalesce(after::text, '') LIKE '%' || $2 || '%')
			AND event LIKE 'personnel.%'`, first.EmployeeID, v); n != 0 {
			t.Errorf("%d personnel events hold %s", n, v)
		}
		if n := count(t, owner, `SELECT count(*) FROM vault.identity_details WHERE position(convert_to($1, 'UTF8') in fields_sealed) > 0`, v); n != 0 {
			t.Errorf("a sealed row holds %s in plain", v)
		}
	}
}

func TestPostgresSameDocumentAtTheSameMoment(t *testing.T) {
	svc, owner, actor := pgSetup(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = svc.Save(ctx, passportParams(t, jonas, uuid.Nil), actor)
		}()
	}
	wg.Wait()
	ok, dup := 0, 0
	for _, err := range errs {
		var d *DuplicateError
		switch {
		case err == nil:
			ok++
		case errors.As(err, &d):
			dup++
		default:
			t.Errorf("save: %v", err)
		}
	}
	if ok != 1 || dup != 1 {
		t.Fatalf("two saves of one document: %d saved, %d duplicates (%v)", ok, dup, errs)
	}
	// The loser's employee, subject and document went with its transaction.
	if n := count(t, owner, `SELECT count(*) FROM employees`); n != 1 {
		t.Errorf("employees = %d, want 1", n)
	}
	if n := count(t, owner, `SELECT count(*) FROM vault.people`); n != 1 {
		t.Errorf("subjects = %d, want 1", n)
	}
}

func TestPostgresOnePersonalCodeOnTwoEmployeesAtTheSameMoment(t *testing.T) {
	svc, _, actor := pgSetup(t)
	ctx := context.Background()
	twin := jonas
	twin.number = "97777777"
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, p := range []person{jonas, twin} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = svc.Save(ctx, passportParams(t, p, uuid.Nil), actor)
		}()
	}
	wg.Wait()
	var d *DuplicateError
	switch {
	case errs[0] == nil && errors.As(errs[1], &d), errs[1] == nil && errors.As(errs[0], &d):
		if d.What != duplicateOtherEmployee {
			t.Errorf("duplicate = %s, want other_employee", d.What)
		}
	default:
		t.Fatalf("one personal code on two new employees: %v", errs)
	}
}

func TestPostgresAppRoleMayNotChangeADataKey(t *testing.T) {
	svc, owner, actor := pgSetup(t)
	ctx := context.Background()
	doc, err := svc.Save(ctx, passportParams(t, jonas, uuid.Nil), actor)
	if err != nil {
		t.Fatal(err)
	}
	app := dbtest.AppPool(t, owner, dbtest.DSN(t))
	_, err = app.Exec(ctx, `UPDATE vault.person_keys SET key_id = 2 WHERE employee_id = $1`, doc.EmployeeID)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Errorf("ppe_app updating a data key = %v, want permission denied", err)
	}
	if _, err := app.Exec(ctx, `SELECT count(*) FROM vault.identity_details`); err != nil {
		t.Errorf("ppe_app reading documents: %v", err)
	}
}

func TestPostgresShowRemoveAndShred(t *testing.T) {
	svc, owner, actor := pgSetup(t)
	ctx := context.Background()
	doc, err := svc.Save(ctx, passportParams(t, jonas, uuid.Nil), actor)
	if err != nil {
		t.Fatal(err)
	}
	shown, err := svc.Show(ctx, doc.ID, actor, EveryDocument)
	if err != nil || shown.Fields.Number != "91234567" {
		t.Fatalf("show = %+v, %v", shown, err)
	}
	if jpg, err := svc.ShowCopy(ctx, doc.ID, SidePage, actor, EveryDocument); err != nil || len(jpg) == 0 {
		t.Fatalf("show copy = %d bytes, %v", len(jpg), err)
	}
	if n := count(t, owner, `SELECT count(*) FROM audit_events WHERE entity_id = $1 AND event = $2`, doc.EmployeeID, EventShown); n != 2 {
		t.Errorf("shown events = %d, want 2", n)
	}
	if err := svc.SetEmployeeRecord(ctx, doc.ID, true, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetEmploymentEnded(ctx, doc.EmployeeID, ptr("2023-02-01"), actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetHold(ctx, doc.EmployeeID, ptr("2027-01-31"), "A dispute", actor); err != nil {
		t.Fatal(err)
	}
	if res, err := shredDue(t, svc, 36, nil); err != nil || res.People != 0 {
		t.Errorf("held = %+v, %v", res, err)
	}

	// Ona: a second person, removed from the register (deleted) four years
	// ago without an end date: her deletion counts as the end.
	ona0, err := svc.Save(ctx, func() SaveParams {
		p := passportParams(t, ona, uuid.Nil)
		p.New = &NewEmployee{FirstName: "Ona", LastName: "Bandomoji"}
		p.Surname, p.GivenNames = "Bandomoji", "Ona"
		return p
	}(), actor)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Remove(ctx, ona0.ID, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `UPDATE employees SET deleted_at = '2022-06-01', deleted_by_user_id = $2 WHERE id = $1`, ona0.EmployeeID, actor); err != nil {
		t.Fatal(err)
	}
	res, err := shredDue(t, svc, 36, nil)
	if err != nil || res.People != 1 || res.Failed != 0 {
		t.Fatalf("due = %+v, %v", res, err)
	}
	for _, q := range []string{
		`SELECT count(*) FROM vault.people WHERE employee_id = $1`,
		`SELECT count(*) FROM vault.person_keys WHERE employee_id = $1`,
		`SELECT count(*) FROM vault.documents WHERE person_id = $1`,
	} {
		if n := count(t, owner, q, ona0.EmployeeID); n != 0 {
			t.Errorf("%s = %d after shredding", q, n)
		}
		if n := count(t, owner, q, doc.EmployeeID); n == 0 {
			t.Errorf("%s = 0 for the held file", q)
		}
	}
	if n := count(t, owner, `SELECT count(*) FROM audit_events WHERE entity_id = $1 AND event = $2 AND actor_user_id IS NULL`,
		ona0.EmployeeID, EventFileShredded); n != 1 {
		t.Errorf("shredded events = %d, want 1", n)
	}
	if res, _ := shredDue(t, svc, 36, nil); res.People != 0 {
		t.Errorf("run again = %+v", res)
	}
}

// keptScan writes a kept scan's row as the scan package would (its sealed
// values stand-ins: the document package only links and erases it).
func keptScan(t *testing.T, owner *pgxpool.Pool, by uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := owner.Exec(context.Background(), `INSERT INTO personnel.scans (id, created_by_user_id, created_at, expires_at,
		object_key, bytes, sha256, sealed_key, key_id, sealed_meta, pages, state)
		VALUES ($1, $2, $3, $4, $7, 10, $5, $6, 1, $6, 1, 'read')`,
		id, by, today, today.AddDate(0, 0, 3), make([]byte, 32), make([]byte, 40), "personnel-scans/"+id.String()); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestPostgresSaveLinksItsScanAndRemoveOrShreddingErasesIt(t *testing.T) {
	svc, owner, actor := pgSetup(t)
	ctx := context.Background()
	other := uuid.New()
	if _, err := owner.Exec(ctx, `INSERT INTO users (id, name, created_at, updated_at,
		created_by_user_id, updated_by_user_id) VALUES ($1, 'Other', now(), now(), $1, $1)`, other); err != nil {
		t.Fatal(err)
	}
	mine, theirs := keptScan(t, owner, actor), keptScan(t, owner, other)

	// Another user's scan: refused, and nothing of the Save is written.
	p := passportParams(t, jonas, uuid.Nil)
	p.ScanID = theirs
	if _, err := svc.Save(ctx, p, actor); !errors.Is(err, ErrScanNotFound) {
		t.Fatalf("Save naming another user's scan = %v", err)
	}
	if n := count(t, owner, `SELECT count(*) FROM vault.documents WHERE person_id IS NOT NULL`); n != 0 {
		t.Errorf("a refused Save left %d documents", n)
	}

	p.ScanID = mine
	doc, err := svc.Save(ctx, p, actor)
	if err != nil {
		t.Fatal(err)
	}
	var state string
	var docID, employeeID uuid.UUID
	if err := owner.QueryRow(ctx, `SELECT state, document_id, employee_id FROM personnel.scans WHERE id = $1`, mine).
		Scan(&state, &docID, &employeeID); err != nil {
		t.Fatal(err)
	}
	if state != "saved" || docID != doc.ID || employeeID != doc.EmployeeID {
		t.Errorf("the scan after Save: %s, %v, %v", state, docID, employeeID)
	}

	// A saved scan is not saved again.
	q := passportParams(t, ona, uuid.Nil)
	q.New = &NewEmployee{FirstName: "Ona", LastName: "Bandomoji"}
	q.Surname, q.GivenNames, q.ScanID = "Bandomoji", "Ona", mine
	if _, err := svc.Save(ctx, q, actor); !errors.Is(err, ErrScanNotFound) {
		t.Errorf("saving a saved scan again = %v", err)
	}

	if err := svc.Remove(ctx, doc.ID, actor); err != nil {
		t.Fatal(err)
	}
	if n := count(t, owner, `SELECT count(*) FROM personnel.scans WHERE id = $1`, mine); n != 0 {
		t.Error("Remove left the scan saved as the document")
	}

	// Ona's scan goes with her file when it is shredded.
	onas := keptScan(t, owner, actor)
	q.ScanID = onas
	ona0, err := svc.Save(ctx, q, actor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `UPDATE employees SET deleted_at = '2022-06-01', deleted_by_user_id = $2 WHERE id = $1`, ona0.EmployeeID, actor); err != nil {
		t.Fatal(err)
	}
	if res, err := shredDue(t, svc, 36, nil); err != nil || res.People != 1 {
		t.Fatalf("shred = %+v, %v", res, err)
	}
	if n := count(t, owner, `SELECT count(*) FROM personnel.scans WHERE id = $1`, onas); n != 0 {
		t.Error("the shredding left the scan saved as the person's document")
	}
	if n := count(t, owner, `SELECT count(*) FROM personnel.scans WHERE id = $1`, theirs); n != 1 {
		t.Error("another user's unsaved scan went too")
	}
}
