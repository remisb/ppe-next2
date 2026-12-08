package asset

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/db/dbtest"
	"github.com/remisb/ppe-next2/internal/sealbox"
)

// newTestPool connects to the package's database, dbtest.DSN (skipping when unset), empties the
// tables, and inserts an actor and two employees. It returns a pool connected
// as the API's role ppe_app, and the owner's for setup and checks.
func newTestPool(t *testing.T) (app, owner *pgxpool.Pool, actor uuid.UUID, emps [2]EmployeeView) {
	t.Helper()
	dsn := dbtest.DSN(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	owner, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(owner.Close)
	if _, err := owner.Exec(ctx, `SET LOCAL ppe.allow_truncate = on; SET LOCAL identity.allow_truncate = on; TRUNCATE identity.users, identity.auth_events, users, asset_number_counters CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	actor = uuid.New()
	if _, err := owner.Exec(ctx, `INSERT INTO users (id, email, name, password_hash, created_at, updated_at,
		created_by_user_id, updated_by_user_id) VALUES ($1, 'actor@example.com', 'Actor', 'x', now(), now(), $1, $1)`, actor); err != nil {
		t.Fatalf("insert actor: %v", err)
	}
	for i, name := range [][2]string{{"Jonas", "Petraitis"}, {"Rūta", "Kazlauskienė"}} {
		emps[i] = EmployeeView{ID: uuid.New(), FirstName: name[0], LastName: name[1]}
		if _, err := owner.Exec(ctx, `INSERT INTO employees (id, first_name, last_name, created_at, updated_at,
			created_by_user_id, updated_by_user_id) VALUES ($1, $2, $3, now(), now(), $4, $4)`, emps[i].ID, name[0], name[1], actor); err != nil {
			t.Fatalf("insert employee: %v", err)
		}
	}
	return dbtest.AppPool(t, owner, dsn), owner, actor, emps
}

func newPostgresService(app *pgxpool.Pool) *Service {
	return NewService(NewPostgresRepository(app), WithLocation(vilnius))
}

func addSIM(t *testing.T, svc *Service, actor uuid.UUID, number, simNo string, status Status) View {
	t.Helper()
	v, err := svc.Create(context.Background(), CreateParams{Kind: KindSIM, ConnectionStatus: &status, Params: Params{
		InventoryNo: number, SimNo: &simNo, PhoneNo: sp("+370 612 40118"), Provider: sp("Telia"), Plan: sp("Biz 10 GB"),
		NonReturnValueCents: ip(2500),
	}}, actor)
	if err != nil {
		t.Fatalf("add %s: %v", number, err)
	}
	return v
}

func giveNow(svc *Service, id uuid.UUID, emp EmployeeView, actor uuid.UUID) (AssignmentView, error) {
	ctx := context.Background()
	fp := FormParams{EmployeeID: emp.ID, GivenDate: time.Now().In(vilnius).Format(time.DateOnly)}
	prev, err := svc.Preview(ctx, id, fp)
	if err != nil {
		return AssignmentView{}, err
	}
	return svc.Give(ctx, id, GiveParams{FormParams: fp, PaperFormSigned: true, FormHash: prev.DocumentHash}, actor)
}

func TestPostgresAssetLifecycle(t *testing.T) {
	app, owner, actor, emps := newTestPool(t)
	svc := newPostgresService(app)
	ctx := context.Background()

	v := addSIM(t, svc, actor, "SIM-000001", "0089370011", StatusNotActivated)
	if v.Location != LocationOffice || *v.SimNo != "0089370011" {
		t.Errorf("new SIM: %s, %q", v.Location, *v.SimNo)
	}
	if _, err := svc.ChangeStatus(ctx, v.ID, "BLOCKED", actor); err != nil {
		t.Fatal(err)
	}
	if _, err := giveNow(svc, v.ID, emps[0], actor); !errors.Is(err, ErrBlocked) {
		t.Errorf("give blocked: %v", err)
	}
	if _, err := svc.ChangeStatus(ctx, v.ID, "ACTIVE", actor); err != nil {
		t.Fatal(err)
	}
	a, err := giveNow(svc, v.ID, emps[0], actor)
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(ctx, v.ID)
	if err != nil || got.Location != LocationWithEmployee || got.Open == nil || got.Open.EmployeeName != "Jonas Petraitis" {
		t.Fatalf("after giving: %+v, %v", got.View, err)
	}
	// The form comes back from JSONB with its keys reordered and still
	// matches its hash.
	f, err := svc.Form(ctx, v.ID, a.ID)
	if err != nil || f.DocumentHash != *a.DocumentHash || !strings.HasPrefix(string(f.Form), `{"template_version":"2026-10-plain"`) {
		t.Errorf("stored form = %s %s, %v", f.Form, f.DocumentHash, err)
	}
	if _, err := svc.ChangeStatus(ctx, v.ID, "BLOCKED", actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.MarkNotReturned(ctx, v.ID, NotReturnedParams{Whereabouts: "UNKNOWN", Comment: "Left without notice"}, actor); err != nil {
		t.Fatal(err)
	}
	s, err := svc.Summary(ctx, "SIM", all)
	if err != nil || s.Total != 1 || s.InOffice != 0 || s.WithEmployees != 1 || s.NotReturned != 1 || !slices.Equal(s.Providers, []string{"Telia"}) {
		t.Errorf("summary = %+v, %v", s, err)
	}
	for _, c := range []struct {
		p    ListParams
		want int
	}{
		{ListParams{Kind: "SIM", Location: "UNKNOWN"}, 1},
		{ListParams{Kind: "SIM", Held: "true"}, 1},
		{ListParams{Kind: "SIM", Location: "WITH_EMPLOYEE"}, 0},
		{ListParams{Kind: "SIM", Location: "OFFICE"}, 0},
		{ListParams{Kind: "SIM", Status: "BLOCKED", NotReturned: "true"}, 1},
		{ListParams{Kind: "SIM", Q: "petraitis"}, 1},
		{ListParams{Kind: "SIM", Q: "612 40"}, 1},
		{ListParams{Kind: "SIM", Q: "00893 70011"}, 1},
		{ListParams{Kind: "SIM", EmployeeID: &emps[1].ID}, 0},
		{ListParams{Kind: "SIM", Provider: "telia", Sort: "holder", Dir: "desc"}, 1},
		{ListParams{Kind: "EQUIPMENT"}, 0},
	} {
		res, err := svc.List(ctx, c.p, all)
		if err != nil || res.Total != c.want || len(res.Assets) != c.want {
			t.Errorf("%+v: total %d, %d rows, %v; want %d", c.p, res.Total, len(res.Assets), err, c.want)
		}
	}
	back, err := svc.Return(ctx, v.ID, ReturnParams{}, actor)
	if err != nil || back.NotReturnedAt == nil {
		t.Fatalf("return = %+v, %v", back, err)
	}
	got, _ = svc.Get(ctx, v.ID)
	if got.Location != LocationOffice || *got.ConnectionStatus != StatusBlocked || len(got.Assignments) != 1 {
		t.Errorf("after return: %s, %s, %d assignments", got.Location, *got.ConnectionStatus, len(got.Assignments))
	}
	held, err := svc.ByEmployee(ctx, emps[0].ID, all)
	if err != nil || len(held) != 1 || held[0].Asset.InventoryNo != "SIM-000001" || held[0].Open() {
		t.Errorf("by employee = %+v, %v", held, err)
	}
	var events int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE entity_type = 'asset' AND entity_id = $1`, v.ID).Scan(&events); err != nil || events != 7 {
		t.Errorf("%d events, %v; want registered, 3 status changes, given, marked, returned", events, err)
	}
}

func TestPostgresNumbersAreNeverReused(t *testing.T) {
	app, owner, actor, _ := newTestPool(t)
	svc := newPostgresService(app)
	ctx := context.Background()
	first := addSIM(t, svc, actor, "SIM-000001", "8937 0011", StatusActive)
	var dup *DuplicateError
	_, err := svc.Create(ctx, CreateParams{Kind: KindSIM, Params: Params{InventoryNo: "SIM-000002", SimNo: sp("89370011"), Provider: sp("Bitė")}}, actor)
	if !errors.Is(err, ErrSIMNoTaken) || !errors.As(err, &dup) || dup.ExistingID() != first.ID {
		t.Errorf("same SIM number: %v", err)
	}
	_, err = svc.Create(ctx, CreateParams{Kind: KindSIM, Params: Params{InventoryNo: "sim-000001", SimNo: sp("1"), Provider: sp("Bitė")}}, actor)
	if !errors.Is(err, ErrInventoryNoTaken) || !errors.As(err, &dup) || dup.ExistingID() != first.ID {
		t.Errorf("same inventory number: %v", err)
	}
	// Correct the number: the old one stays used.
	if _, err := svc.Update(ctx, first.ID, Params{InventoryNo: "SIM-000010", SimNo: first.SimNo, PhoneNo: first.PhoneNo, Provider: first.Provider,
		Plan: first.Plan, NonReturnValueCents: first.NonReturnValueCents, ReceivedDate: first.ReceivedDate}, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, CreateParams{Kind: KindSIM, Params: Params{InventoryNo: "SIM-000001", SimNo: sp("2"), Provider: sp("Bitė")}}, actor); !errors.Is(err, ErrInventoryNoTaken) {
		t.Errorf("a corrected-away number: %v", err)
	}
	// Edit took SIM-000010, which raises the counter as Add does.
	if n, err := svc.NextNumber(ctx, "SIM"); err != nil || n != "SIM-000011" {
		t.Errorf("next = %s, %v", n, err)
	}
	if _, err := svc.Create(ctx, CreateParams{Kind: KindEquipment, Params: Params{InventoryNo: "PC-000007", Name: sp("Laptop"), Category: ptr(CategoryComputer)}}, actor); err != nil {
		t.Fatal(err)
	}
	if n, _ := svc.NextNumber(ctx, "PC"); n != "PC-000008" {
		t.Errorf("next PC = %s", n)
	}
	for _, c := range []struct {
		p    ListParams
		want int
	}{
		{ListParams{Kind: "EQUIPMENT", Category: "COMPUTER", Sort: "name"}, 1},
		{ListParams{Kind: "EQUIPMENT", Category: "FURNITURE"}, 0},
		{ListParams{Kind: "EQUIPMENT", Q: "lapt"}, 1},
	} {
		if res, err := svc.List(ctx, c.p, all); err != nil || res.Total != c.want {
			t.Errorf("%+v: %d, %v; want %d", c.p, res.Total, err, c.want)
		}
	}
	var stored int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM asset_numbers`).Scan(&stored); err != nil || stored != 3 {
		t.Errorf("%d numbers used, %v; want SIM-000001, SIM-000010 and PC-000007", stored, err)
	}
}

func TestPostgresConcurrentGiveGivesOnce(t *testing.T) {
	app, owner, actor, emps := newTestPool(t)
	svc := newPostgresService(app)
	v := addSIM(t, svc, actor, "SIM-000001", "1", StatusActive)
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = giveNow(svc, v.ID, emps[i%2], actor)
		}(i)
	}
	wg.Wait()
	given := 0
	for _, err := range errs {
		switch {
		case err == nil:
			given++
		case !errors.Is(err, ErrAlreadyGiven):
			t.Errorf("unexpected: %v", err)
		}
	}
	var rows int
	if err := owner.QueryRow(context.Background(), `SELECT count(*) FROM asset_assignments WHERE asset_id = $1`, v.ID).Scan(&rows); err != nil || given != 1 || rows != 1 {
		t.Errorf("%d gave, %d assignments, %v; want exactly one", given, rows, err)
	}
}

// A second Return or Mark as Not Returned that waited for the first one's lock
// sees it done (409), not the assignment as it was before (a trigger error, 500).
func TestPostgresConcurrentReturnAndMarkAnswerConflict(t *testing.T) {
	app, _, actor, emps := newTestPool(t)
	svc := newPostgresService(app)
	ctx := context.Background()
	for _, c := range []struct {
		name, number string
		do           func(id uuid.UUID) error
		want         error
	}{
		{"return", "SIM-000001", func(id uuid.UUID) error {
			_, err := svc.Return(ctx, id, ReturnParams{}, actor)
			return err
		}, ErrNotGiven},
		{"not returned", "SIM-000002", func(id uuid.UUID) error {
			_, err := svc.MarkNotReturned(ctx, id, NotReturnedParams{Whereabouts: string(WhereaboutsUnknown)}, actor)
			return err
		}, ErrAlreadyMarked},
	} {
		t.Run(c.name, func(t *testing.T) {
			v := addSIM(t, svc, actor, c.number, c.number[4:], StatusActive)
			if _, err := giveNow(svc, v.ID, emps[0], actor); err != nil {
				t.Fatal(err)
			}
			var wg sync.WaitGroup
			errs := make([]error, 8)
			for i := range errs {
				wg.Add(1)
				go func(i int) {
					defer wg.Done()
					errs[i] = c.do(v.ID)
				}(i)
			}
			wg.Wait()
			done := 0
			for _, err := range errs {
				switch {
				case err == nil:
					done++
				case !errors.Is(err, c.want):
					t.Errorf("unexpected: %v", err)
				}
			}
			if done != 1 {
				t.Errorf("%d succeeded, want exactly one", done)
			}
		})
	}
}

// The register sorted by phone number: spaces ignored, a card without one last
// either way, then by SIM No.
func TestPostgresSortByPhone(t *testing.T) {
	app, _, actor, _ := newTestPool(t)
	svc := newPostgresService(app)
	ctx := context.Background()
	for _, c := range []struct {
		inv, sim string
		phone    *string
	}{
		{"SIM-000001", "3", sp("+370 699 00000")},
		{"SIM-000002", "2", nil},
		{"SIM-000003", "1", sp("+370612 40118")},
		{"SIM-000004", "4", nil},
	} {
		if _, err := svc.Create(ctx, CreateParams{Kind: KindSIM, Params: Params{InventoryNo: c.inv, SimNo: sp(c.sim), PhoneNo: c.phone, Provider: sp("Telia")}}, actor); err != nil {
			t.Fatal(err)
		}
	}
	for dir, want := range map[string]string{"asc": "SIM-000003 SIM-000001 SIM-000002 SIM-000004", "desc": "SIM-000001 SIM-000003 SIM-000004 SIM-000002"} {
		res, err := svc.List(ctx, ListParams{Kind: "SIM", Sort: "phone", Dir: dir}, all)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, len(res.Assets))
		for i, v := range res.Assets {
			got[i] = v.Asset.InventoryNo
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %v; want %s", dir, got, want)
		}
	}
}

// The register by when each was added, the screens' Newest first (WARE-55):
// not the inventory order; the same time falls back to it, in the same direction.
func TestPostgresSortByAdded(t *testing.T) {
	app, _, actor, _ := newTestPool(t)
	ctx := context.Background()
	at := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		inv string
		day int
	}{{"SIM-000002", 0}, {"SIM-000003", 2}, {"SIM-000001", 1}, {"SIM-000004", 1}} {
		svc := NewService(NewPostgresRepository(app), WithLocation(vilnius), WithClock(func() time.Time { return at.AddDate(0, 0, c.day) }))
		if _, err := svc.Create(ctx, CreateParams{Kind: KindSIM, Params: Params{InventoryNo: c.inv, SimNo: sp(c.inv[4:]), Provider: sp("Telia")}}, actor); err != nil {
			t.Fatal(err)
		}
	}
	svc := newPostgresService(app)
	for dir, want := range map[string]string{"desc": "SIM-000003 SIM-000004 SIM-000001 SIM-000002", "asc": "SIM-000002 SIM-000001 SIM-000004 SIM-000003"} {
		res, err := svc.List(ctx, ListParams{Kind: "SIM", Sort: "added", Dir: dir}, all)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, len(res.Assets))
		for i, v := range res.Assets {
			got[i] = v.Asset.InventoryNo
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %v; want %s", dir, got, want)
		}
	}
}

// SIM numbers compare without spaces and in either case: an ICCID may end in
// a hex digit typed in capitals or not.
func TestPostgresSIMNumbersIgnoreCase(t *testing.T) {
	app, _, actor, _ := newTestPool(t)
	svc := newPostgresService(app)
	first := addSIM(t, svc, actor, "SIM-000001", "8937 0012 34F", StatusActive)
	_, err := svc.Create(context.Background(), CreateParams{Kind: KindSIM, Params: Params{
		InventoryNo: "SIM-000002", SimNo: sp("89370012 34f"), Provider: sp("Telia"),
	}}, actor)
	var dup *DuplicateError
	if !errors.Is(err, ErrSIMNoTaken) || !errors.As(err, &dup) || dup.ExistingID() != first.ID {
		t.Errorf("same SIM number in lower case: %v", err)
	}
}

func TestPostgresAssignmentsCannotBeRewritten(t *testing.T) {
	app, owner, actor, emps := newTestPool(t)
	svc := newPostgresService(app)
	ctx := context.Background()
	v := addSIM(t, svc, actor, "SIM-000001", "1", StatusActive)
	a, err := giveNow(svc, v.ID, emps[0], actor)
	if err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		`UPDATE asset_assignments SET given_date = given_date - 1 WHERE id = $1`,
		`UPDATE asset_assignments SET employee_id = (SELECT id FROM employees WHERE id <> employee_id LIMIT 1) WHERE id = $1`,
		`UPDATE asset_assignments SET form = '{}' WHERE id = $1`,
		`DELETE FROM asset_assignments WHERE id = $1`,
	} {
		if _, err := owner.Exec(ctx, sql, a.ID); err == nil {
			t.Errorf("%s succeeded", sql)
		}
	}
	// A second open assignment is refused by the index, whatever the code does.
	if _, err := owner.Exec(ctx, `INSERT INTO asset_assignments (id, asset_id, employee_id, given_date, given_by_user_id,
		created_at, paper_form_signed) VALUES ($1, $2, $3, current_date, $4, now(), false)`, uuid.New(), v.ID, emps[1].ID, actor); err == nil {
		t.Error("second open assignment inserted")
	}
	if _, err := svc.MarkNotReturned(ctx, v.ID, NotReturnedParams{Whereabouts: "WITH_EMPLOYEE"}, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `UPDATE asset_assignments SET whereabouts = 'UNKNOWN' WHERE id = $1`, a.ID); err == nil {
		t.Error("the Not Returned mark was changed")
	}
	if _, err := svc.Return(ctx, v.ID, ReturnParams{}, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `UPDATE asset_assignments SET returned_date = NULL, returned_at = NULL,
		returned_by_user_id = NULL, return_comment = NULL WHERE id = $1`, a.ID); err == nil {
		t.Error("a returned assignment was reopened")
	}
}

// Signed copies are the vault's (cmd/api's TestPostgresSignedForms): the
// register's Signed Copy Missing filter leaves out the assignments SignedForms
// says hold one, and keeps those on a form that do not.
func TestPostgresSignedCopyMissing(t *testing.T) {
	app, _, actor, emps := newTestPool(t)
	ctx := context.Background()
	svc := NewService(NewPostgresRepository(app), WithLocation(vilnius), WithSignedForms(&fakeForms{}))
	v := addSIM(t, svc, actor, "SIM-000001", "1", StatusActive)
	other := addSIM(t, svc, actor, "SIM-000002", "2", StatusActive)
	given, err := giveNow(svc, v.ID, emps[0], actor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := giveNow(svc, other.ID, emps[1], actor); err != nil {
		t.Fatal(err)
	}
	missing := func() []string {
		res, err := svc.List(ctx, ListParams{Kind: "SIM", SignedCopy: "missing"}, all)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, a := range res.Assets {
			out = append(out, a.InventoryNo)
		}
		return out
	}
	if got := missing(); len(got) != 2 {
		t.Errorf("missing before = %v, want both", got)
	}
	if _, err := svc.UploadSignedCopy(ctx, v.ID, given.ID, Upload{FileName: "scan.pdf", Data: []byte("%PDF-1.7 first")}, actor); err != nil {
		t.Fatal(err)
	}
	if got := missing(); len(got) != 1 || got[0] != "SIM-000002" {
		t.Errorf("missing after = %v, want SIM-000002", got)
	}
	res, err := svc.List(ctx, ListParams{Kind: "SIM", Sort: "inventory"}, all)
	if err != nil || len(res.Assets) != 2 || !res.Assets[0].Open.SignedCopyUploaded || res.Assets[1].Open.SignedCopyUploaded {
		t.Errorf("register = %+v, %v", res.Assets, err)
	}
}

func TestPostgresImportSIMs(t *testing.T) {
	app, owner, actor, emps := newTestPool(t)
	svc := newPostgresService(app)
	ctx := context.Background()
	addSIM(t, svc, actor, "SIM-000001", "0089370011", StatusActive)
	count := func() (assets, assignments, events int) {
		t.Helper()
		if err := owner.QueryRow(ctx, `SELECT (SELECT count(*) FROM assets), (SELECT count(*) FROM asset_assignments),
			(SELECT count(*) FROM audit_events WHERE entity_type = 'asset')`).Scan(&assets, &assignments, &events); err != nil {
			t.Fatal(err)
		}
		return
	}
	p := ImportParams{Comment: "Imported", SIMs: []ImportSIM{
		{Params: Params{SimNo: sp("1237002240500235267F"), PhoneNo: sp("+370 603 27629"), Provider: sp("Bitė")}, Status: StatusBlocked, HolderID: &emps[0].ID},
		{Params: Params{SimNo: sp("1237002250201583196"), Provider: sp("Bitė")}, Status: StatusActive},
	}}

	if _, err := svc.ImportSIMs(ctx, p, actor); err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if a, o, e := count(); a != 1 || o != 0 || e != 1 {
		t.Fatalf("dry run kept rows: %d assets, %d assignments, %d events", a, o, e)
	}

	p.Commit = true
	res, err := svc.ImportSIMs(ctx, p, actor)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if a, o, e := count(); a != 3 || o != 1 || e != 4 {
		t.Errorf("after the import: %d assets, %d assignments, %d events; want 3, 1, 4", a, o, e)
	}
	got, err := svc.Get(ctx, res.SIMs[0].ID)
	if err != nil || got.InventoryNo != "SIM-000002" || got.Open == nil || got.Open.EmployeeName != "Jonas Petraitis" ||
		got.Open.Form != nil || *got.ConnectionStatus != StatusBlocked {
		t.Errorf("held card: %+v, %v", got.View, err)
	}
	if next, _ := svc.NextNumber(ctx, PrefixSIM); next != "SIM-000004" {
		t.Errorf("next number = %s", next)
	}

	// The second card is already registered: the first, new, is not kept either.
	p.SIMs[0].SimNo = sp("8937 9999")
	_, err = svc.ImportSIMs(ctx, p, actor)
	var row *ImportRowError
	var dup *DuplicateError
	if !errors.As(err, &row) || row.Index != 1 || !errors.As(err, &dup) || dup.Existing != res.SIMs[1].ID {
		t.Fatalf("second import = %v, want row 1 naming the registered card", err)
	}
	if a, o, e := count(); a != 3 || o != 1 || e != 4 {
		t.Errorf("a refused import kept rows: %d assets, %d assignments, %d events", a, o, e)
	}
}

// A batch is written all or none with its sealed codes; the database holds
// only ciphertext, bound to its card; and the SIM No. index takes 8937…5 and
// 8937…5F for the same card (migration 0041).
func TestPostgresScanSIMs(t *testing.T) {
	app, owner, actor, _ := newTestPool(t)
	ctx := context.Background()
	svc := NewService(NewPostgresRepository(app), WithLocation(vilnius), WithSealer(testKeyring(t, 1, 3)))
	p := AddSIMsParams{Provider: sp("Bitė"), Cards: []ScannedSIM{{SimNo: scanA, PIN: "0306", PUK: "93691381"}, {SimNo: scanB + "F"}}}
	added, err := svc.AddSIMs(ctx, p, actor)
	if err != nil {
		t.Fatal(err)
	}
	var sealed []byte
	if err := owner.QueryRow(ctx, `SELECT sealed FROM asset_sim_codes WHERE asset_id = $1`, added[0].ID).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("0306")) || bytes.Contains(sealed, []byte("93691381")) {
		t.Errorf("the database holds the codes: %x", sealed)
	}
	if c, err := svc.ShowSIMCodes(ctx, added[0].ID, actor); err != nil || c != (SIMCodes{PIN: "0306", PUK: "93691381"}) {
		t.Errorf("Show = %+v, %v", c, err)
	}
	var shown int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE event = $1 AND entity_id = $2
		AND position('0306' in after::text) = 0`, EventSIMCodesShown, added[0].ID).Scan(&shown); err != nil || shown != 1 {
		t.Errorf("asset.sim_codes_shown recorded %d times, %v", shown, err)
	}
	if _, err := svc.ShowSIMCodes(ctx, added[1].ID, actor); !errors.Is(err, ErrNoSIMCodes) {
		t.Errorf("Show without codes = %v", err)
	}
	// Ciphertext copied to the other card does not open there.
	if _, err := owner.Exec(ctx, `INSERT INTO asset_sim_codes (asset_id, sealed, key_id, updated_at, updated_by_user_id)
		VALUES ($1, $2, 1, now(), $3)`, added[1].ID, sealed, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ShowSIMCodes(ctx, added[1].ID, actor); err == nil || errors.Is(err, ErrNoSIMCodes) {
		t.Errorf("moved codes opened: %v", err)
	}
	if err := svc.ClearSIMCodes(ctx, added[1].ID, actor); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetSIMCodes(ctx, added[1].ID, SIMCodes{PIN: "8134", PUK: "90651799"}, actor); err != nil {
		t.Fatal(err)
	}
	if c, err := svc.ShowSIMCodes(ctx, added[1].ID, actor); err != nil || c.PIN != "8134" {
		t.Errorf("after Set = %+v, %v", c, err)
	}

	// The register has scanB with its F: the same card without it is refused
	// by the database too, and the whole batch, its codes included, is not kept.
	var cards, codes int
	count := func() {
		t.Helper()
		if err := owner.QueryRow(ctx, `SELECT (SELECT count(*) FROM assets), (SELECT count(*) FROM asset_sim_codes)`).Scan(&cards, &codes); err != nil {
			t.Fatal(err)
		}
	}
	count()
	before := [2]int{cards, codes}
	repo := NewPostgresRepository(app)
	a, _ := svc.Get(ctx, added[1].ID)
	twin := a.Asset
	twin.ID, twin.InventoryNo, twin.SimNo = uuid.New(), "SIM-000777", sp(scanB)
	first := a.Asset
	first.ID, first.InventoryNo, first.SimNo = uuid.New(), "SIM-000776", sp(scanC)
	seal, _ := svc.seal(first.ID, SIMCodes{PIN: "1111", PUK: "22222222"}, actor, time.Now())
	ev := func(a Asset) audit.Event {
		e, _ := svc.event(actor, EventRegistered, a.ID, time.Now(), nil, facts(a))
		return e
	}
	err = repo.ImportSIMs(ctx, []Imported{{Asset: first, Registered: ev(first), Codes: &seal}, {Asset: twin, Registered: ev(twin)}}, true)
	var row *ImportRowError
	if !errors.As(err, &row) || row.Index != 1 || !errors.Is(err, ErrSIMNoTaken) {
		t.Errorf("the same card without its F = %v", err)
	}
	count()
	if [2]int{cards, codes} != before {
		t.Errorf("a refused batch kept %d cards and %d codes", cards-before[0], codes-before[1])
	}
	if id, err := repo.SIMOwner(ctx, scanB); err != nil || id != added[1].ID {
		t.Errorf("SIMOwner without the F = %s, %v", id, err)
	}
	owners, err := repo.SIMOwners(ctx, []string{simKey(scanA), simKey(scanB + "F"), simKey(scanC)})
	if err != nil || len(owners) != 2 || owners[simKey(scanA)] != added[0].ID || owners[simKey(scanB)] != added[1].ID {
		t.Errorf("SIMOwners = %v, %v", owners, err)
	}
}

// barrierRepo holds a batch, once it has read the SIM counter, until every
// batch has read it, so they all number their cards from the same counter.
type barrierRepo struct {
	Repository
	read  bool
	ready *sync.WaitGroup
}

func (r *barrierRepo) LastNumber(ctx context.Context, prefix string) (int64, error) {
	last, err := r.Repository.LastNumber(ctx, prefix)
	if !r.read {
		r.read = true
		r.ready.Done()
		r.ready.Wait()
	}
	return last, err
}

// iccid is a made-up SIM No. whose check digit checks: 89, then n, then the check digit.
func iccid(n int) string {
	prefix := fmt.Sprintf("8937099%011d", n)
	for d := '0'; d <= '9'; d++ {
		if luhn(prefix + string(d)) {
			return prefix + string(d)
		}
	}
	panic("no check digit")
}

// Batches added at the same moment, all numbered from the same counter: each
// one whose numbers another took is numbered again, and every card is added
// once, with numbers of its own (docs/apps/sim-scan-review.md F10).
func TestPostgresAddSIMsAtTheSameMoment(t *testing.T) {
	app, owner, actor, _ := newTestPool(t)
	ctx := context.Background()
	const batches, cards = 3, 5
	var ready, done sync.WaitGroup
	ready.Add(batches)
	errs := make([]error, batches)
	added := make([][]AddedSIM, batches)
	for b := range batches {
		done.Add(1)
		go func() {
			defer done.Done()
			svc := NewService(&barrierRepo{Repository: NewPostgresRepository(app), ready: &ready}, WithLocation(vilnius))
			p := AddSIMsParams{Provider: sp("Bitė")}
			for c := range cards {
				p.Cards = append(p.Cards, ScannedSIM{SimNo: iccid(100*b + c)})
			}
			added[b], errs[b] = svc.AddSIMs(ctx, p, actor)
		}()
	}
	done.Wait()
	numbers := map[string]bool{}
	for b := range batches {
		if errs[b] != nil {
			t.Fatalf("batch %d: %v", b, errs[b])
		}
		for _, a := range added[b] {
			numbers[a.InventoryNo] = true
		}
	}
	if len(numbers) != batches*cards {
		t.Errorf("%d numbers for %d cards: %v", len(numbers), batches*cards, numbers)
	}
	var rows, last int64
	if err := owner.QueryRow(ctx, `SELECT (SELECT count(*) FROM assets WHERE kind = 'SIM'),
		(SELECT last FROM asset_number_counters WHERE prefix = $1)`, PrefixSIM).Scan(&rows, &last); err != nil {
		t.Fatal(err)
	}
	if rows != batches*cards || last != batches*cards {
		t.Errorf("%d SIM cards, the counter at %d; want %d each", rows, last, batches*cards)
	}
}

// A key change in the database: every card's codes sealed again under the
// new key as ppe_app, nothing recorded, who set them kept, and the codes
// shown under the new key alone (docs/backups.md "Changing a sealing key").
func TestPostgresResealSIMCodes(t *testing.T) {
	app, owner, actor, _ := newTestPool(t)
	ctx := context.Background()
	before := NewService(NewPostgresRepository(app), WithLocation(vilnius), WithSealer(testKeyring(t, 1, 3)))
	// More cards than ResealSIMCodes reads at a time, added in batches of at most MaxScannedSIMs.
	var added []AddedSIM
	for n := 0; n < sealbox.RewrapPage+5; n += MaxScannedSIMs {
		p := AddSIMsParams{Provider: sp("Bitė")}
		for i := n; i < min(n+MaxScannedSIMs, sealbox.RewrapPage+5); i++ {
			p.Cards = append(p.Cards, ScannedSIM{SimNo: iccid(i), PIN: "0306", PUK: "93691381"})
		}
		batch, err := before.AddSIMs(ctx, p, actor)
		if err != nil {
			t.Fatal(err)
		}
		added = append(added, batch...)
	}
	var events int
	var setAt time.Time
	if err := owner.QueryRow(ctx, `SELECT (SELECT count(*) FROM audit_events), (SELECT updated_at FROM asset_sim_codes WHERE asset_id = $1)`,
		added[0].ID).Scan(&events, &setAt); err != nil {
		t.Fatal(err)
	}

	after := NewService(NewPostgresRepository(app), WithLocation(vilnius), WithSealer(testKeyring(t, 2, 4, 1, 3)))
	res, err := after.ResealSIMCodes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Resealed != len(added) || res.Changed != 0 || len(res.NotOpened) != 0 {
		t.Fatalf("result = %+v", res)
	}
	var under1, eventsAfter int
	var setAtAfter time.Time
	if err := owner.QueryRow(ctx, `SELECT (SELECT count(*) FROM asset_sim_codes WHERE key_id <> 2), (SELECT count(*) FROM audit_events),
		(SELECT updated_at FROM asset_sim_codes WHERE asset_id = $1)`, added[0].ID).Scan(&under1, &eventsAfter, &setAtAfter); err != nil {
		t.Fatal(err)
	}
	if under1 != 0 || eventsAfter != events || !setAtAfter.Equal(setAt) {
		t.Errorf("%d rows not under key 2, %d events recorded, set at %v (was %v)", under1, eventsAfter-events, setAtAfter, setAt)
	}
	newOnly := NewService(NewPostgresRepository(app), WithLocation(vilnius), WithSealer(testKeyring(t, 2, 4)))
	if c, err := newOnly.ShowSIMCodes(ctx, added[len(added)-1].ID, actor); err != nil || c != (SIMCodes{PIN: "0306", PUK: "93691381"}) {
		t.Errorf("Show under the new key = %+v, %v", c, err)
	}
}
