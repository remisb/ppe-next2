package employee

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// pgCompanies answers Companies from the companies table, as cmd/api's
// adapter answers it from the company service.
type pgCompanies struct{ pool *pgxpool.Pool }

func (c pgCompanies) Company(ctx context.Context, id uuid.UUID) (CompanyRef, bool, error) {
	co := CompanyRef{ID: id}
	err := c.pool.QueryRow(ctx, `SELECT name, code FROM companies WHERE id = $1 AND deleted_at IS NULL`, id).Scan(&co.Name, &co.Code)
	if errors.Is(err, pgx.ErrNoRows) {
		return CompanyRef{}, false, nil
	}
	return co, err == nil, err
}

func insertCompany(t *testing.T, pool *pgxpool.Pool, actor uuid.UUID, name string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := pool.Exec(context.Background(), `INSERT INTO companies (id, name, created_at, updated_at, created_by_user_id, updated_by_user_id)
		VALUES ($1, $2, now(), now(), $3, $3)`, id, name, actor); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestPostgresEmployments(t *testing.T) {
	pool, actor := newTestPool(t)
	svc := NewService(NewPostgresRepository(pool), WithCompanies(pgCompanies{pool}))
	ctx := context.Background()
	a, b := insertCompany(t, pool, actor, "UAB A"), insertCompany(t, pool, actor, "UAB B")
	// A's internal code, which reads carry beside its name (WARE-87); B has none.
	if _, err := pool.Exec(ctx, `UPDATE companies SET code = 'A' WHERE id = $1`, a); err != nil {
		t.Fatal(err)
	}

	cand, err := svc.Create(ctx, Params{FirstName: "Lukas", LastName: "Kandidatas"}, everything, actor)
	if err != nil {
		t.Fatal(err)
	}
	emp, err := svc.Create(ctx, Params{FirstName: "Ona", LastName: "Darbuotoja",
		Employment: &EmployParams{CompanyID: a, StartedOn: sp2("2026-01-10")}}, everything, actor)
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(ctx, emp.ID)
	if err != nil || got.Status != StatusEmployee || got.Company == nil || got.Company.Name != "UAB A" || got.Company.Code != "A" ||
		len(got.Employments) != 1 || *got.Employments[0].StartedOn != "2026-01-10" || got.Employments[0].CompanyCode != "A" {
		t.Fatalf("employee = %+v, %v", got, err)
	}
	if list, err := svc.List(ctx); err != nil || !slices.ContainsFunc(list, func(e Employee) bool { return e.ID == emp.ID && e.Company != nil && e.Company.Code == "A" }) {
		t.Fatalf("List = %+v, %v", list, err)
	}
	if got, _ := svc.Get(ctx, cand.ID); got.Status != StatusCandidate || got.Company != nil || len(got.Employments) != 0 {
		t.Fatalf("candidate = %+v", got)
	}
	if countEvents(t, pool, emp.ID, EventEmployed) != 1 {
		t.Error("employed event missing")
	}

	// Move to Another Company: one ends, the next opens, in one transaction.
	got, err = svc.Employ(ctx, emp.ID, EmployParams{CompanyID: b, StartedOn: sp2("2026-04-01"), EndCurrent: true}, everything, actor)
	if err != nil || got.Company == nil || got.Company.ID != b || len(got.Employments) != 2 || !got.Employments[0].Open() {
		t.Fatalf("moved = %+v, %v", got, err)
	}
	if got.Employments[1].EndedOn == nil || *got.Employments[1].EndedOn != "2026-04-01" {
		t.Fatalf("the old period = %+v", got.Employments[1])
	}
	if got.Company.Code != "" || got.Employments[0].CompanyCode != "" || got.Employments[1].CompanyCode != "A" {
		t.Fatalf("codes after the move = %+v", got)
	}
	// The open-period index stands behind the service: one per company (WARE-88).
	if _, err := pool.Exec(ctx, `INSERT INTO employments (id, employee_id, company_id, created_at, updated_at, created_by_user_id, updated_by_user_id)
		VALUES ($1, $2, $3, now(), now(), $4, $4)`, uuid.New(), emp.ID, b, actor); err == nil {
		t.Fatal("a second open employment at the same company was stored")
	}
	if _, err := pool.Exec(ctx, `UPDATE employments SET ended_on = '2025-01-01' WHERE id = $1`, got.Employments[0].ID); err == nil {
		t.Fatal("an end before the start was stored")
	}

	// A deleted company is refused.
	gone := insertCompany(t, pool, actor, "Gone")
	if _, err := pool.Exec(ctx, `UPDATE companies SET deleted_at = now(), deleted_by_user_id = $2 WHERE id = $1`, gone, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Employ(ctx, cand.ID, EmployParams{CompanyID: gone}, everything, actor); !errors.Is(err, ErrCompanyNotFound) {
		t.Fatalf("deleted company: %v", err)
	}

	// End, then the list's statuses.
	got, err = svc.EndEmployment(ctx, emp.ID, got.Employments[0].ID, "2026-09-30", everything, actor)
	if err != nil || got.Status != StatusFormer || got.Company != nil {
		t.Fatalf("ended = %+v, %v", got, err)
	}
	all, err := svc.List(ctx)
	if err != nil || len(all) != 2 {
		t.Fatalf("List = %+v, %v", all, err)
	}
	for _, e := range all {
		want := map[uuid.UUID]Status{cand.ID: StatusCandidate, emp.ID: StatusFormer}[e.ID]
		if e.Status != want {
			t.Errorf("%s: status %s, want %s", e.FullName(), e.Status, want)
		}
	}

	// Removing every period makes a candidate again.
	for _, m := range got.Employments {
		if got, err = svc.RemoveEmployment(ctx, emp.ID, m.ID, everything, actor); err != nil {
			t.Fatal(err)
		}
	}
	if got.Status != StatusCandidate || len(got.Employments) != 0 {
		t.Fatalf("all removed = %+v", got)
	}
}

func TestPostgresMergeMovesEmployments(t *testing.T) {
	pool, actor := newTestPool(t)
	svc := NewService(NewPostgresRepository(pool), WithCompanies(pgCompanies{pool}))
	ctx := context.Background()
	a := insertCompany(t, pool, actor, "UAB A")
	keep, _ := svc.Create(ctx, Params{FirstName: "Ona", LastName: "K", Employment: &EmployParams{CompanyID: a, StartedOn: sp2("2026-02-01")}}, everything, actor)
	remove, _ := svc.Create(ctx, Params{FirstName: "Ona", LastName: "K.", Employment: &EmployParams{CompanyID: a, StartedOn: sp2("2025-01-01")}}, everything, actor)
	p := Params{FirstName: "Ona", LastName: "K"}
	if _, err := svc.Merge(ctx, keep.ID, remove.ID, p, everything, actor); !errors.Is(err, ErrBothEmployed) {
		t.Fatalf("both employed: %v", err)
	}
	prev, err := svc.MergePreview(ctx, keep.ID, remove.ID)
	if err != nil || !prev.Contents.BothEmployed || len(prev.Contents.Employments) != 1 {
		t.Fatalf("preview = %+v, %v", prev.Contents, err)
	}
	r, _ := svc.Get(ctx, remove.ID)
	if _, err := svc.EndEmployment(ctx, remove.ID, r.Employments[0].ID, "2026-01-31", everything, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Merge(ctx, keep.ID, remove.ID, p, everything, actor); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(ctx, keep.ID)
	if err != nil || got.Status != StatusEmployee || len(got.Employments) != 2 {
		t.Fatalf("kept = %+v, %v", got, err)
	}
}

// TestPostgresConcurrentEmployments: a person employed by two companies at
// once (WARE-88) reads as an employee of both, in the list and its filter's
// field, and Move ends only the period it names.
func TestPostgresConcurrentEmployments(t *testing.T) {
	pool, actor := newTestPool(t)
	svc := NewService(NewPostgresRepository(pool), WithCompanies(pgCompanies{pool}))
	ctx := context.Background()
	a, b, c := insertCompany(t, pool, actor, "UAB A"), insertCompany(t, pool, actor, "UAB B"), insertCompany(t, pool, actor, "UAB C")
	emp, err := svc.Create(ctx, Params{FirstName: "Ona", LastName: "Dviguba", Employment: &EmployParams{CompanyID: a, StartedOn: sp2("2026-01-10")}}, everything, actor)
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.Employ(ctx, emp.ID, EmployParams{CompanyID: b, StartedOn: sp2("2026-02-01")}, everything, actor)
	if err != nil || got.Status != StatusEmployee || len(got.Employments) != 2 || !got.Employments[0].Open() || !got.Employments[1].Open() {
		t.Fatalf("employed by two = %+v, %v", got, err)
	}
	if _, err := svc.Employ(ctx, emp.ID, EmployParams{CompanyID: a, StartedOn: sp2("2026-03-01")}, everything, actor); !errors.Is(err, ErrEmployed) {
		t.Fatalf("a second at A: %v", err)
	}
	read := func() Employee {
		t.Helper()
		list, err := svc.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(list, func(e Employee) bool { return e.ID == emp.ID })
		if i < 0 {
			t.Fatal("not listed")
		}
		return list[i]
	}
	if e := read(); e.Status != StatusEmployee || e.Company == nil || e.Company.ID != b ||
		len(e.Companies) != 2 || e.Companies[0].ID != b || e.Companies[1].ID != a || e.Companies[0].Name != "UAB B" {
		t.Fatalf("listed = %+v (company %+v)", e.Companies, e.Company)
	}
	fromA := got.Employments[1]
	if fromA.CompanyID != a {
		t.Fatalf("order = %+v", got.Employments)
	}
	if _, err := svc.Employ(ctx, emp.ID, EmployParams{CompanyID: c, StartedOn: sp2("2026-04-01"), EndCurrent: true}, everything, actor); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Move without its source: %v", err)
	}
	got, err = svc.Employ(ctx, emp.ID, EmployParams{CompanyID: c, StartedOn: sp2("2026-04-01"), EndCurrent: true, From: &fromA.ID}, everything, actor)
	if err != nil || len(got.Employments) != 3 {
		t.Fatalf("moved from A = %+v, %v", got, err)
	}
	if m, _ := find(got.Employments, fromA.ID); m.EndedOn == nil || *m.EndedOn != "2026-04-01" {
		t.Fatalf("A's period = %+v", m)
	}
	if e := read(); len(e.Companies) != 2 || e.Company.ID != c || e.Companies[1].ID != b {
		t.Fatalf("after the move = %+v", e.Companies)
	}
	if got, _ := svc.Get(ctx, emp.ID); len(got.Companies) != 2 || got.Status != StatusEmployee {
		t.Fatalf("Get = %+v", got)
	}
	if cand, err := svc.Create(ctx, Params{FirstName: "Lukas", LastName: "K"}, everything, actor); err != nil || cand.Companies == nil {
		t.Fatalf("a candidate's companies = %#v, %v", cand.Companies, err)
	} else if got, _ := svc.Get(ctx, cand.ID); got.Companies == nil || len(got.Companies) != 0 {
		t.Fatalf("a candidate read = %#v", got.Companies)
	}
}

// TestPostgresMergeEmployedByDifferentCompanies: two records employed now by
// different companies merge, both periods open on the one kept (WARE-88).
func TestPostgresMergeEmployedByDifferentCompanies(t *testing.T) {
	pool, actor := newTestPool(t)
	svc := NewService(NewPostgresRepository(pool), WithCompanies(pgCompanies{pool}))
	ctx := context.Background()
	a, b := insertCompany(t, pool, actor, "UAB A"), insertCompany(t, pool, actor, "UAB B")
	keep, _ := svc.Create(ctx, Params{FirstName: "Ona", LastName: "K", Employment: &EmployParams{CompanyID: a, StartedOn: sp2("2026-02-01")}}, everything, actor)
	remove, _ := svc.Create(ctx, Params{FirstName: "Ona", LastName: "K.", Employment: &EmployParams{CompanyID: b, StartedOn: sp2("2025-01-01")}}, everything, actor)
	prev, err := svc.MergePreview(ctx, keep.ID, remove.ID)
	if err != nil || prev.Contents.BothEmployed {
		t.Fatalf("preview = %+v, %v", prev.Contents, err)
	}
	if _, err := svc.Merge(ctx, keep.ID, remove.ID, Params{FirstName: "Ona", LastName: "K"}, everything, actor); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(ctx, keep.ID)
	if err != nil || got.Status != StatusEmployee || len(got.Companies) != 2 || len(got.Employments) != 2 {
		t.Fatalf("kept = %+v, %v", got, err)
	}
}

// TestPostgresMigrisKeptWhenEmployed: a submitted candidate who is employed
// keeps their submission, which may still be answered (WARE-72).
func TestPostgresMigrisKeptWhenEmployed(t *testing.T) {
	pool, actor := newTestPool(t)
	svc := NewService(NewPostgresRepository(pool), WithCompanies(pgCompanies{pool}))
	ctx := context.Background()
	a := insertCompany(t, pool, actor, "UAB A")
	cand, err := svc.Create(ctx, Params{FirstName: "Ravi", LastName: "Kumar"}, everything, actor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SubmitMigris(ctx, cand.ID, "2026-12-01", everything, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Employ(ctx, cand.ID, EmployParams{CompanyID: a, StartedOn: sp2("2026-12-10")}, everything, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateMigris(ctx, cand.ID, MigrisParams{Status: MigrisApproved, RespondedOn: sp2("2026-12-11")}, everything, actor); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.Get(ctx, cand.ID); err != nil || got.Status != StatusEmployee || got.Migris == nil || got.Migris.Status != MigrisApproved {
		t.Errorf("employed: %s, Migris %+v, %v", got.Status, got.Migris, err)
	}
}
