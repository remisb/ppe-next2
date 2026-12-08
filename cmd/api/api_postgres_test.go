package main

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/applauncher/launcher"
	"github.com/remisb/foundation/identity/identitypg"
	"github.com/remisb/foundation/kit"
	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/db"
	"github.com/remisb/ppe-next2/internal/db/dbtest"
	"github.com/remisb/ppe-next2/internal/domain/asset"
	"github.com/remisb/ppe-next2/internal/domain/backup"
	"github.com/remisb/ppe-next2/internal/domain/catalogue"
	"github.com/remisb/ppe-next2/internal/domain/company"
	"github.com/remisb/ppe-next2/internal/domain/dashboard"
	"github.com/remisb/ppe-next2/internal/domain/employee"
	"github.com/remisb/ppe-next2/internal/domain/employeephoto"
	"github.com/remisb/ppe-next2/internal/domain/itemset"
	"github.com/remisb/ppe-next2/internal/domain/mailtemplate"
	"github.com/remisb/ppe-next2/internal/domain/order"
	"github.com/remisb/ppe-next2/internal/domain/role"
	"github.com/remisb/ppe-next2/internal/domain/role/roletest"
	"github.com/remisb/ppe-next2/internal/domain/settings"
	"github.com/remisb/ppe-next2/internal/domain/share"
	"github.com/remisb/ppe-next2/internal/domain/supplier"
	"github.com/remisb/ppe-next2/internal/domain/user"
	"github.com/remisb/ppe-next2/internal/files"
	"github.com/remisb/ppe-next2/internal/outbox"
	"github.com/remisb/ppe-next2/internal/personnel/document"
	"github.com/remisb/ppe-next2/internal/personnel/scan"
	"github.com/remisb/ppe-next2/internal/platform/ppeidentity"
	"github.com/remisb/ppe-next2/internal/security"
	"github.com/remisb/ppe-next2/internal/system"
	"github.com/remisb/ppe-next2/internal/usage"
	vaultdoc "github.com/remisb/ppe-next2/internal/vault/document"
	vaulttemplate "github.com/remisb/ppe-next2/internal/vault/template"
)

// newPostgresAPI wires the real repositories against the package's database,
// dbtest.DSN, skipping without API_TEST_DB_DSN. Tables are emptied first. The
// services connect as the API's role ppe_app, as in production, so every flow
// here exercises its grants; the pool returned is the owner's, for setup.
// testFiles is a folder for the test's uploads.
func testFiles(t *testing.T) files.Store {
	t.Helper()
	store, err := files.NewDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func newPostgresAPI(t *testing.T) (*testAPI, *pgxpool.Pool) {
	t.Helper()
	dsn := dbtest.DSN(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	// audit_seals, audit_purges, asset_number_counters, vault.document_number_counters and the outbox reference nothing, so
	// the cascade misses them.
	if _, err := pool.Exec(ctx, `SET LOCAL ppe.allow_truncate = on; SET LOCAL identity.allow_truncate = on; TRUNCATE identity.users, identity.auth_events, users, audit_seals, audit_purges, asset_number_counters, vault.document_number_counters, outbox.jobs, outbox.workers CASCADE`); err != nil {
		t.Fatal(err)
	}
	// The truncation reaches App Launcher's tiles through their actor keys;
	// roles and grants live in access, which it does not reach.
	if err := roletest.Reset(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err := launcher.NewPostgresRepository(pool, launcherConfig, launcherAudit{}).EnsureDefaults(ctx, launcherTiles); err != nil {
		t.Fatal(err)
	}
	owner := pool
	pool = dbtest.AppPool(t, owner, dsn)
	acc, err := role.NewAccess(pool, testConfig().RecentSignIn, kit.SystemClock(), authorization())
	if err != nil {
		t.Fatal(err)
	}
	roles := role.NewService(role.NewAccessRepository(acc, time.Now))
	sec := security.NewService(security.NewPostgresStore(pool), securityConfig(testConfig()))
	grants := role.NewGrants(acc, time.Now)
	ids, err := newIdentity(identitypg.New(pool), ppeidentity.NoLinks{}, acc, grants, sec.EmailHash, testConfig(), time.UTC, kit.SystemClock())
	if err != nil {
		t.Fatal(err)
	}
	svc := newServices(
		time.UTC, time.Hour, 0,
		ids, sec, roles, acc,
		user.NewService(user.NewPostgresRepository(pool, grants, ids), user.WithRoles(roles), user.WithGuardRole(role.AdminID)),
		employee.NewPostgresRepository(pool),
		employeephoto.NewPostgresRepository(pool),
		catalogue.NewPostgresRepository(pool),
		supplier.NewPostgresRepository(pool),
		company.NewPostgresRepository(pool),
		itemset.NewPostgresRepository(pool),
		order.NewPostgresRepository(pool),
		asset.NewPostgresRepository(pool),
		testFiles(t), testCodes(t),
		dashboard.NewPostgresRepository(pool),
		settings.NewPostgresRepository(pool),
		mailtemplate.NewPostgresRepository(pool),
		launcher.NewPostgresRepository(pool, launcherConfig, launcherAudit{}),
		backup.NewPostgresRepository(pool),
		audit.NewPostgresStore(pool),
		system.NewPostgresStore(pool),
		usage.NewPostgresStore(pool),
		pool,
	)
	svc.documents = document.NewService(document.NewPostgresRepository(pool), testPersonnelKeys(t), testFiles(t), document.WithPeople(peopleOf(svc)))
	svc.scans = scan.NewService(scan.NewPostgresRepository(pool), testPersonnelKeys(t), testFiles(t))
	svc.docTemplates = vaulttemplate.NewService(vaulttemplate.NewPostgresRepository(pool), vaulttemplate.WithFiles(testFiles(t)))
	vaultFiles := testFiles(t)
	svc.vault = newVault(svc, vaultdoc.NewPostgresRepository(pool), vaultFiles, testVaultKeys(t), time.UTC)
	svc.shares = share.NewService(share.NewPostgresRepository(pool))
	svc.outbox = outbox.NewQueue(pool)
	admin, err := svc.users.Bootstrap(ctx, "admin@example.com", "Admin", "password123", []uuid.UUID{role.AdminID})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.launcher.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	tok := testTokens(time.Now())
	svc.ready = dbReadiness{pool: pool, want: db.Migrations()}
	return &testAPI{handler: routes(testConfig(), svc, tok, testLogger), svc: svc, tokens: tok, admin: admin, files: vaultFiles, pool: owner}, owner
}

func decode[T any](t *testing.T, body []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return v
}

func TestPostgresEmployeeHTTPFlow(t *testing.T) {
	api, pool := newPostgresAPI(t)
	_, staff := api.userWith(t, role.KeyEmployee)
	_, mgr := api.userWith(t, role.KeyManager)

	// Add New Employee needs first and last name only.
	rec := api.do(t, "POST", "/api/v1/employees", staff, map[string]any{"first_name": "Jonas", "last_name": "Petraitis"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	e := decode[map[string]any](t, rec.Body.Bytes())
	id := e["id"].(string)
	if e["full_name"] != "Jonas Petraitis" || e["clothing_size"] != nil || e["preferred_language"] != nil {
		t.Errorf("created = %v", e)
	}

	// A preferred language is one the app speaks, or none.
	rec = api.do(t, "PUT", "/api/v1/employees/"+id, staff, map[string]any{"first_name": "Jonas", "last_name": "Petraitis", "preferred_language": "lt"})
	if rec.Code != http.StatusOK || decode[map[string]any](t, rec.Body.Bytes())["preferred_language"] != "lt" {
		t.Errorf("set language = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "PUT", "/api/v1/employees/"+id, staff, map[string]any{"first_name": "Jonas", "last_name": "Petraitis", "preferred_language": "de"}); rec.Code != http.StatusBadRequest {
		t.Errorf("unsupported language = %d", rec.Code)
	}

	// Client-owned fields only: id and derived fields are rejected.
	if rec := api.do(t, "POST", "/api/v1/employees", staff, map[string]any{"first_name": "A", "last_name": "B", "full_name": "x"}); rec.Code != http.StatusBadRequest {
		t.Errorf("derived field accepted: %d", rec.Code)
	}

	// Save as Employee Default.
	rec = api.do(t, "PUT", "/api/v1/employees/"+id+"/sizes", staff, map[string]any{"height_cm": 180, "clothing_size": 54, "shoe_size": "43"})
	if rec.Code != http.StatusOK {
		t.Fatalf("sizes = %d %s", rec.Code, rec.Body)
	}
	if got := decode[map[string]any](t, rec.Body.Bytes()); got["clothing_size"] != 54.0 {
		t.Errorf("sizes = %v", got)
	}
	if rec := api.do(t, "PUT", "/api/v1/employees/"+id+"/sizes", staff, map[string]any{"shoe_size": "38"}); rec.Code != http.StatusBadRequest {
		t.Errorf("bad shoe size = %d", rec.Code)
	}
	// Clothing sizes are even EU numbers; a letter or a string is refused.
	for _, bad := range []any{55, 68, "L", "54"} {
		if rec := api.do(t, "PUT", "/api/v1/employees/"+id+"/sizes", staff, map[string]any{"clothing_size": bad}); rec.Code != http.StatusBadRequest {
			t.Errorf("clothing size %v = %d", bad, rec.Code)
		}
	}
	// The vocabulary: 12 clothing sizes, a height band on six of them.
	rec = api.do(t, "GET", "/api/v1/sizes", staff, nil)
	for _, want := range []string{`{"code":"44","band":"S","min_cm":null,"max_cm":null}`, `{"code":"46","band":"S","min_cm":160,"max_cm":167}`,
		`{"code":"66","band":"3XL","min_cm":194,"max_cm":200}`} {
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("sizes = %d %s, want %s", rec.Code, rec.Body, want)
		}
	}

	// Search is a filter: a miss is 200 [].
	rec = api.do(t, "GET", "/api/v1/employees/by-name/petr", staff, nil)
	if got := decode[[]map[string]any](t, rec.Body.Bytes()); rec.Code != http.StatusOK || len(got) != 1 {
		t.Errorf("search = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "GET", "/api/v1/employees/by-name/nobody", staff, nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "[]\n" {
		t.Errorf("empty search = %d %q", rec.Code, rec.Body)
	}

	var events int
	pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_events WHERE entity_id = $1`, id).Scan(&events)
	if events != 3 { // created, updated (language), sizes_changed
		t.Errorf("audit events = %d, want 3", events)
	}

	if rec := api.do(t, "DELETE", "/api/v1/employees/"+id, mgr, nil); rec.Code != http.StatusNoContent {
		t.Errorf("delete = %d", rec.Code)
	}
	if rec := api.do(t, "GET", "/api/v1/employees/"+id, staff, nil); rec.Code != http.StatusNotFound {
		t.Errorf("get deleted = %d", rec.Code)
	}
}

// TestPostgresSharesHTTP is Share Link end to end (WARE-51): the rows are the
// employees as the sharer sees them, with the chosen columns alone; the
// public read needs only the token, which is never stored; Shared Links lists
// the sharer's own; Revoke closes and erases it.
func TestPostgresSharesHTTP(t *testing.T) {
	api, pool := newPostgresAPI(t)
	_, staff := api.userWith(t, role.KeyEmployee)
	namesOnly := api.tokenWith(t, role.ItemSetsRead)
	ctx := context.Background()

	full := map[string]any{"first_name": "Ona", "last_name": "Jonaitė", "code": "E-7", "height_cm": 170, "clothing_size": 48, "shoe_size": "39", "notes": "left-handed"}
	rec := api.do(t, "POST", "/api/v1/employees", staff, full)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add = %d %s", rec.Code, rec.Body)
	}
	ona := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)
	rec = api.do(t, "POST", "/api/v1/employees", staff, map[string]any{"first_name": "Petras", "last_name": "Petraitis"})
	petras := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)

	body := map[string]any{"kind": "employees", "name": "For the supplier", "columns": []string{"name", "clothing", "code"}, "ids": []string{ona, petras}, "days": 7}
	rec = api.do(t, "POST", "/api/v1/shares", staff, body)
	if rec.Code != http.StatusCreated || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("share = %d %s", rec.Code, rec.Body)
	}
	made := decode[struct {
		Share map[string]any `json:"share"`
		URL   string         `json:"url"`
	}](t, rec.Body.Bytes())
	token := made.URL[strings.LastIndex(made.URL, "/shared/")+len("/shared/"):]
	if !strings.Contains(made.URL, "/shared/") || token == "" || made.Share["row_count"] != 2.0 {
		t.Fatalf("made = %+v", made)
	}
	var stored string
	pool.QueryRow(ctx, `SELECT token_hash FROM shares`).Scan(&stored)
	if stored == token || strings.Contains(stored, token) {
		t.Error("the token itself is stored")
	}

	// The public read: the chosen columns' fields alone, in the order chosen.
	rec = api.do(t, "POST", "/api/v1/shares/view", "", map[string]any{"token": token})
	if rec.Code != http.StatusOK {
		t.Fatalf("view = %d %s", rec.Code, rec.Body)
	}
	view := rec.Body.String()
	for _, want := range []string{`"full_name":"Ona Jonaitė"`, `"clothing_size":48`, `"code":"E-7"`, `"full_name":"Petras Petraitis"`, `"shared_by":"U"`} {
		if !strings.Contains(view, want) {
			t.Errorf("view lacks %s: %s", want, view)
		}
	}
	for _, hidden := range []string{"left-handed", "height_cm", "shoe_size", ona, "subject_ids"} {
		if strings.Contains(view, hidden) {
			t.Errorf("view holds %s: %s", hidden, view)
		}
	}

	// A sharer who may not see sizes or profiles shares the names alone.
	rec = api.do(t, "POST", "/api/v1/shares", namesOnly, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("names-only share = %d %s", rec.Code, rec.Body)
	}
	var rows string
	pool.QueryRow(ctx, `SELECT rows::text FROM shares WHERE id = $1`, decode[struct {
		Share map[string]any `json:"share"`
	}](t, rec.Body.Bytes()).Share["id"]).Scan(&rows)
	if !strings.Contains(rows, "Ona Jonaitė") || strings.Contains(rows, "48") || strings.Contains(rows, "E-7") {
		t.Errorf("names-only rows = %s", rows)
	}

	// Refused: more than ten, an unknown column, a repeated employee, other days, an unknown employee.
	eleven := make([]string, 11)
	for i := range eleven {
		eleven[i] = uuid.NewString()
	}
	for name, edit := range map[string]func(map[string]any){
		"eleven":         func(b map[string]any) { b["ids"] = eleven },
		"unknown column": func(b map[string]any) { b["columns"] = []string{"name", "salary"} },
		"twice":          func(b map[string]any) { b["ids"] = []string{ona, ona} },
		"three days":     func(b map[string]any) { b["days"] = 3 },
		"orders":         func(b map[string]any) { b["kind"] = "orders" },
	} {
		b := map[string]any{"kind": "employees", "name": "x", "columns": []string{"name"}, "ids": []string{ona}, "days": 1}
		edit(b)
		if rec := api.do(t, "POST", "/api/v1/shares", staff, b); rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d %s", name, rec.Code, rec.Body)
		}
	}
	if rec := api.do(t, "POST", "/api/v1/shares", staff, map[string]any{"kind": "employees", "name": "x", "columns": []string{"name"}, "ids": []string{uuid.NewString()}, "days": 1}); rec.Code != http.StatusNotFound {
		t.Errorf("unknown employee = %d", rec.Code)
	}

	// Shared Links: the sharer's own.
	list := decode[[]map[string]any](t, api.do(t, "GET", "/api/v1/shares", staff, nil).Body.Bytes())
	if len(list) != 1 || list[0]["name"] != "For the supplier" {
		t.Fatalf("list = %v", list)
	}
	id := list[0]["id"].(string)
	if rec := api.do(t, "DELETE", "/api/v1/shares/"+id, namesOnly, nil); rec.Code != http.StatusNotFound {
		t.Errorf("revoke another's = %d", rec.Code)
	}
	if rec := api.do(t, "DELETE", "/api/v1/shares/"+id, staff, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("revoke = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", "/api/v1/shares/view", "", map[string]any{"token": token}); rec.Code != http.StatusGone {
		t.Errorf("view revoked = %d", rec.Code)
	}
	if rec := api.do(t, "POST", "/api/v1/shares/view", "", map[string]any{"token": "nope"}); rec.Code != http.StatusNotFound {
		t.Errorf("view unknown = %d", rec.Code)
	}
	pool.QueryRow(ctx, `SELECT rows::text FROM shares WHERE id = $1`, id).Scan(&rows)
	if rows != "[]" {
		t.Errorf("revoked rows = %s", rows)
	}
	var events []string
	r, _ := pool.Query(ctx, `SELECT event FROM audit_events WHERE entity_type = 'share' AND entity_id = $1 ORDER BY occurred_at`, id)
	for r.Next() {
		var e string
		_ = r.Scan(&e)
		events = append(events, e)
	}
	r.Close()
	if strings.Join(events, ",") != "share.created,share.revoked" {
		t.Errorf("events = %v", events)
	}
}

// TestPostgresSeedDemo runs make seed-demo's data through the services on an
// empty database, so a demo value a rule refuses (a shoe size outside the
// vocabulary) fails here instead of on a developer's machine; a second run
// refuses the non-empty database.
func TestPostgresSeedDemo(t *testing.T) {
	api, owner := newPostgresAPI(t)
	cfg := testConfig()
	cfg.SeedUserEmail = api.admin.Email
	cfg.FilesTarget = "file://" + t.TempDir()
	// loadConfig's defaults testConfig leaves out: the demo seals its cards' PIN and PUK, and confirms an order by link.
	cfg.SIMCodesKeyID, cfg.ConfirmTTL = 1, 7*24*time.Hour
	ctx := context.Background()
	if err := seedDemo(ctx, owner, api.svc.users, cfg, time.UTC, testLogger); err != nil {
		t.Fatalf("seed-demo: %v", err)
	}
	var employees, former int
	owner.QueryRow(ctx, `SELECT count(*) FROM employees WHERE deleted_at IS NULL`).Scan(&employees)
	owner.QueryRow(ctx, `SELECT count(*) FROM employees WHERE last_name = 'Buvusi' AND shoe_size = '39'`).Scan(&former)
	if employees < 8 || former != 1 {
		t.Errorf("seeded %d employees, Inga Buvusi %d", employees, former)
	}
	// The Document Vault's: 4 forms and 3 records archived, 1 signed copy, 6 uploads; a published template.
	var documents, archived, templates int
	owner.QueryRow(ctx, `SELECT count(*) FROM vault.documents WHERE deleted_at IS NULL`).Scan(&documents)
	owner.QueryRow(ctx, `SELECT count(*) FROM vault.documents WHERE origin = 'archived'`).Scan(&archived)
	owner.QueryRow(ctx, `SELECT count(*) FROM vault.template_versions WHERE state = 'published'`).Scan(&templates)
	if documents != 14 || archived != 7 || templates != 1 {
		t.Errorf("vault: %d documents, %d archived, %d published templates", documents, archived, templates)
	}
	if err := seedDemo(ctx, owner, api.svc.users, cfg, time.UTC, testLogger); err == nil || !strings.Contains(err.Error(), "refusing to seed") {
		t.Errorf("second run = %v, want a refusal", err)
	}
}

// TestPostgresAssetsHTTPFlow runs a SIM card through Company Assets: added,
// activated, given against its printed form, held while its employee may not
// be deleted, and returned (docs/specs/asset-service.md).
func TestPostgresAssetsHTTPFlow(t *testing.T) {
	api, pool := newPostgresAPI(t)
	_, mgr := api.userWith(t, role.KeyManager)
	_, admin := api.userWith(t, role.KeyAdmin)

	rec := api.do(t, "POST", "/api/v1/employees", mgr, map[string]any{"first_name": "Jonas", "last_name": "Petraitis"})
	empID := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)

	rec = api.do(t, "GET", "/api/v1/assets/next-number/SIM", mgr, nil)
	if rec.Code != http.StatusOK || decode[map[string]string](t, rec.Body.Bytes())["inventory_no"] != "SIM-000001" {
		t.Fatalf("next number = %d %s", rec.Code, rec.Body)
	}
	sim := map[string]any{"kind": "SIM", "inventory_no": "SIM-000001", "sim_no": "0089370011", "phone_no": "+370 612 40118",
		"provider": "Telia", "plan": "Biz 10 GB", "non_return_value_cents": 2500}
	rec = api.do(t, "POST", "/api/v1/assets", mgr, sim)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add SIM = %d %s", rec.Code, rec.Body)
	}
	created := decode[map[string]any](t, rec.Body.Bytes())
	id := created["id"].(string)
	if created["connection_status"] != "NOT_ACTIVATED" || created["location"] != "OFFICE" || created["sim_no"] != "0089370011" {
		t.Errorf("added = %v", created)
	}
	// The same card again names the one registered (§4).
	sim["inventory_no"] = "SIM-000002"
	rec = api.do(t, "POST", "/api/v1/assets", mgr, sim)
	if body := decode[map[string]any](t, rec.Body.Bytes()); rec.Code != http.StatusConflict || body["existing_id"] != id {
		t.Errorf("duplicate = %d %s", rec.Code, rec.Body)
	}

	today := time.Now().Format(time.DateOnly) // the test API's timezone is UTC
	form := map[string]any{"employee_id": empID, "given_date": today}
	if rec := api.do(t, "POST", "/api/v1/assets/"+id+"/assignments/preview", mgr, form); rec.Code != http.StatusOK {
		t.Fatalf("preview = %d %s", rec.Code, rec.Body)
	}
	give := map[string]any{"employee_id": empID, "given_date": today, "paper_form_signed": true, "form_hash": "x"}
	// A Blocked card is refused; a Not Activated one may be given (the form's hash decides below).
	if rec := api.do(t, "PUT", "/api/v1/assets/"+id+"/status", mgr, map[string]any{"connection_status": "BLOCKED"}); rec.Code != http.StatusOK {
		t.Fatalf("block = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", "/api/v1/assets/"+id+"/assignments", mgr, give); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "blocked") {
		t.Errorf("give blocked = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "PUT", "/api/v1/assets/"+id+"/status", mgr, map[string]any{"connection_status": "ACTIVE"}); rec.Code != http.StatusOK {
		t.Fatalf("activate = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", "/api/v1/assets/"+id+"/assignments", mgr, give); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "changed after it was printed") {
		t.Errorf("give with another form's hash = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "POST", "/api/v1/assets/"+id+"/assignments/preview", mgr, form)
	give["form_hash"] = decode[map[string]any](t, rec.Body.Bytes())["document_hash"]
	rec = api.do(t, "POST", "/api/v1/assets/"+id+"/assignments", mgr, give)
	if rec.Code != http.StatusCreated {
		t.Fatalf("give = %d %s", rec.Code, rec.Body)
	}
	assignment := decode[map[string]any](t, rec.Body.Bytes())
	if assignment["employee_name"] != "Jonas Petraitis" || assignment["days_held"] != float64(0) {
		t.Errorf("assignment = %v", assignment)
	}

	// Printing and the blocking email change nothing but are recorded, as ppe_app.
	if rec := api.do(t, "POST", "/api/v1/assets/"+id+"/form-printed", mgr, form); rec.Code != http.StatusNoContent {
		t.Errorf("form printed = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", "/api/v1/assets/"+id+"/assignments/"+assignment["id"].(string)+"/form-printed", mgr, nil); rec.Code != http.StatusNoContent {
		t.Errorf("form reprinted = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", "/api/v1/assets/"+id+"/emails/blocking/copied", mgr, nil); rec.Code != http.StatusNoContent {
		t.Errorf("blocking email = %d %s", rec.Code, rec.Body)
	}
	// The blocking email from its template: Settings' provider e-mail, the
	// default company, the card's numbers and the user's name; a field without a value in brackets.
	rec = api.do(t, "GET", "/api/v1/assets/"+id+"/emails/blocking", mgr, nil)
	if m := decode[asset.Email](t, rec.Body.Bytes()); rec.Code != http.StatusOK || m.To != "[Provider E-mail]" ||
		m.Subject != "SIM blocking request - +370 612 40118" || !strings.Contains(m.Body, "SIM number: 0089370011") ||
		!slices.Equal(m.Missing, []string{"provider.email", "company.name"}) {
		t.Errorf("blocking email = %d %s", rec.Code, rec.Body)
	}
	_, templateAdmin := api.userWith(t, role.KeyAdmin)
	if rec := api.do(t, "PUT", "/api/v1/settings/sim-providers", templateAdmin, map[string]any{"providers": []map[string]any{{"name": "Telia", "email": "sim@telia.lt"}}}); rec.Code != http.StatusOK {
		t.Fatalf("providers = %d %s", rec.Code, rec.Body)
	}
	// The first company is the default, whose name {{company.name}} writes.
	if rec := api.do(t, "POST", "/api/v1/companies", templateAdmin, map[string]any{"name": "UAB Gavort"}); rec.Code != http.StatusCreated {
		t.Fatalf("company = %d %s", rec.Code, rec.Body)
	}
	edited := map[string]any{"to": "{{provider.email}}", "cc": "{{user.email}}", "subject": "Block {{sim.number}} ({{employee.name}})", "body": "{{company.name}}: block {{sim.phone_number}}."}
	if rec := api.do(t, "POST", "/api/v1/mail-templates/sim.blocking/preview", templateAdmin, edited); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"subject":"Block 8937 0011 2233 4455 667 (Jonas Jonaitis)"`) {
		t.Errorf("preview = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "PUT", "/api/v1/mail-templates/sim.blocking", templateAdmin, edited); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"is_default":false`) {
		t.Fatalf("save template = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "PUT", "/api/v1/mail-templates/sim.blocking", templateAdmin, map[string]any{"to": "x", "subject": "y", "body": "{{sim.colour}}"}); rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown field = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "GET", "/api/v1/mail-templates/sim.welcome", templateAdmin, nil); rec.Code != http.StatusNotFound {
		t.Errorf("an unknown template = %d", rec.Code)
	}
	rec = api.do(t, "GET", "/api/v1/assets/"+id+"/emails/blocking", mgr, nil)
	if m := decode[asset.Email](t, rec.Body.Bytes()); m.To != "sim@telia.lt" || !strings.HasSuffix(m.CC, "@example.com") || m.Subject != "Block 0089370011 (Jonas Petraitis)" ||
		m.Body != "UAB Gavort: block +370 612 40118." || len(m.Missing) != 0 {
		t.Errorf("edited blocking email = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "GET", "/api/v1/assets/"+id+"/emails/activation", mgr, nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "SIM activation request - 0089370011") {
		t.Errorf("activation email = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "GET", "/api/v1/assets/"+id+"/emails/welcome", mgr, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("another kind of email = %d", rec.Code)
	}
	// The form as a PDF, the one Give would store and the assignment's: each recorded as printed.
	for _, path := range []string{
		"/api/v1/assets/" + id + "/assignments/preview.pdf?employee=" + empID + "&date=" + today,
		"/api/v1/assets/" + id + "/assignments/" + assignment["id"].(string) + "/form.pdf",
	} {
		rec := api.do(t, "GET", path, mgr, nil)
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(rec.Body.String(), "%PDF-") ||
			!strings.Contains(rec.Header().Get("Content-Disposition"), "assignment-form-SIM-000001-") {
			t.Errorf("GET %s = %d %s %q", path, rec.Code, rec.Header().Get("Content-Type"), rec.Header().Get("Content-Disposition"))
		}
	}
	// The register as a PDF list: anyone signed in, the list's filters, never a
	// page, in the reader's own language (the Info title is plain text in English).
	_, reader := api.userWith(t, role.KeyEmployee)
	for path, want := range map[string]int{
		"/api/v1/assets/sim-cards.pdf?held=true&provider=Telia&sort=holder&dir=desc": http.StatusOK,
		"/api/v1/assets/sim-cards.pdf?page=2":                                        http.StatusBadRequest,
		"/api/v1/assets/sim-cards.pdf?lang=lt":                                       http.StatusBadRequest,
		"/api/v1/assets/sim-cards.pdf?status=LOST":                                   http.StatusBadRequest,
	} {
		rec := api.do(t, "GET", path, reader, nil)
		if rec.Code != want || want == http.StatusOK && (rec.Header().Get("Content-Type") != "application/pdf" ||
			!strings.HasPrefix(rec.Body.String(), "%PDF-") || !strings.Contains(rec.Header().Get("Content-Disposition"), "sim-cards-")) {
			t.Errorf("GET %s = %d %q, want %d", path, rec.Code, rec.Header().Get("Content-Disposition"), want)
		}
	}
	if rec := api.do(t, "GET", "/api/v1/assets/sim-cards.pdf", reader, nil); !strings.Contains(rec.Body.String(), "/Title (SIM Cards Printed ") {
		t.Errorf("an English reader's PDF is not in English: %d", rec.Code)
	}
	if rec := api.do(t, "PUT", "/api/v1/users/me/language", reader, map[string]any{"language": "lt"}); rec.Code != http.StatusOK {
		t.Fatalf("set language = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "GET", "/api/v1/assets/sim-cards.pdf", reader, nil); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "/Title (SIM Cards Printed ") {
		t.Errorf("a Lithuanian reader's PDF = %d, still in English", rec.Code)
	}
	if rec := api.do(t, "GET", "/api/v1/assets/"+id+"/assignments/preview.pdf?employee=nobody&date="+today, mgr, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("PDF without an employee = %d", rec.Code)
	}
	var printed, prepared int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FILTER (WHERE event = 'asset.form_printed'),
		count(*) FILTER (WHERE event = 'asset.blocking_email_prepared') FROM audit_events WHERE entity_id = $1`, id).Scan(&printed, &prepared); err != nil ||
		printed != 4 || prepared != 1 {
		t.Errorf("recorded %d prints, %d blocking emails, %v", printed, prepared, err)
	}

	// Leaving never returns an asset, so its holder is not deleted (§2).
	if rec := api.do(t, "DELETE", "/api/v1/employees/"+empID, mgr, nil); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "SIM-000001") {
		t.Errorf("delete holder = %d %s", rec.Code, rec.Body)
	}

	rec = api.do(t, "GET", "/api/v1/assets/"+id, mgr, nil)
	detail := decode[map[string]any](t, rec.Body.Bytes())
	if detail["location"] != "WITH_EMPLOYEE" || detail["open_assignment"] == nil || len(detail["assignments"].([]any)) != 1 {
		t.Errorf("asset = %v", detail)
	}
	for path, want := range map[string]string{
		"/api/v1/assets?kind=SIM&location=WITH_EMPLOYEE&q=petr":                        `"total":1`,
		"/api/v1/assets?kind=SIM&location=OFFICE":                                      `"total":0`,
		"/api/v1/assets/summary/SIM":                                                   `{"total":1,"in_office":0,"with_employees":1,"not_returned":0,"providers":["Telia"]}`,
		"/api/v1/assets?kind=SIM&held=true":                                            `"total":1`,
		"/api/v1/assets/by-number/612%2040":                                            `"inventory_no":"SIM-000001"`,
		"/api/v1/assets/by-employee/" + empID:                                          `"inventory_no":"SIM-000001"`,
		"/api/v1/assets/" + id + "/assignments/" + assignment["id"].(string) + "/form": `"document_hash":"` + give["form_hash"].(string),
	} {
		if rec := api.do(t, "GET", path, mgr, nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s = %d %s; want %s", path, rec.Code, rec.Body, want)
		}
	}
	for _, q := range []string{"", "?kind=SIM&colour=red", "?kind=SIM&kind=SIM", "?kind=SIM&location=HOME"} {
		if rec := api.do(t, "GET", "/api/v1/assets"+q, mgr, nil); rec.Code != http.StatusBadRequest {
			t.Errorf("list %q = %d, want 400", q, rec.Code)
		}
	}

	if rec := api.do(t, "POST", "/api/v1/assets/"+id+"/return", mgr, map[string]any{}); rec.Code != http.StatusOK {
		t.Fatalf("return = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", "/api/v1/assets/"+id+"/return", mgr, map[string]any{}); rec.Code != http.StatusConflict {
		t.Errorf("second return = %d", rec.Code)
	}
	if rec := api.do(t, "DELETE", "/api/v1/employees/"+empID, mgr, nil); rec.Code != http.StatusNoContent {
		t.Errorf("delete after the return = %d %s", rec.Code, rec.Body)
	}

	rec = api.do(t, "GET", "/api/v1/audit-events/assets/"+id, mgr, nil)
	for _, ev := range []string{"asset.registered", "asset.status_changed", "asset.given", "asset.returned"} {
		if !strings.Contains(rec.Body.String(), ev) {
			t.Errorf("changes lack %s: %s", ev, rec.Body)
		}
	}
	if rec := api.do(t, "GET", "/api/v1/audit-events?area=assets", admin, nil); !strings.Contains(rec.Body.String(), `"entity_label":"SIM-000001"`) {
		t.Errorf("Audit log = %d %s", rec.Code, rec.Body)
	}
}

// Edit, Mark as Not Returned and a return after it, and furniture given
// without a form: the routes and status answers the main flow does not reach.
func TestPostgresAssetsEditNotReturnedAndFurniture(t *testing.T) {
	api, _ := newPostgresAPI(t)
	_, mgr := api.userWith(t, role.KeyManager, role.KeyEquipment)
	rec := api.do(t, "POST", "/api/v1/employees", mgr, map[string]any{"first_name": "Rūta", "last_name": "Kazlauskienė"})
	empID := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)
	today := time.Now().Format(time.DateOnly)

	sim := map[string]any{"kind": "SIM", "inventory_no": "SIM-000001", "sim_no": "0089370011", "phone_no": "+370 612 40118",
		"provider": "Telia", "plan": "Biz 10 GB", "non_return_value_cents": 2500, "connection_status": "ACTIVE"}
	rec = api.do(t, "POST", "/api/v1/assets", mgr, sim)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add SIM = %d %s", rec.Code, rec.Body)
	}
	id := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)
	sim["inventory_no"], sim["sim_no"] = "SIM-000002", "0089370012"
	rec = api.do(t, "POST", "/api/v1/assets", mgr, sim)
	otherID := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)

	// Edit: a number another card has names it; an own-prefix number raises the counter.
	edit := map[string]any{"inventory_no": "SIM-000002", "sim_no": "0089370011", "phone_no": "+370 612 40118",
		"provider": "Telia", "plan": "Biz 20 GB", "non_return_value_cents": 2500, "received_date": today}
	rec = api.do(t, "PUT", "/api/v1/assets/"+id, mgr, edit)
	if body := decode[map[string]any](t, rec.Body.Bytes()); rec.Code != http.StatusConflict || body["existing_id"] != otherID {
		t.Errorf("edit to a taken number = %d %s", rec.Code, rec.Body)
	}
	edit["inventory_no"] = "SIM-000005"
	if rec := api.do(t, "PUT", "/api/v1/assets/"+id, mgr, edit); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"plan":"Biz 20 GB"`) {
		t.Fatalf("edit = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "GET", "/api/v1/assets/next-number/SIM", mgr, nil); !strings.Contains(rec.Body.String(), "SIM-000006") {
		t.Errorf("next after editing to 5 = %s", rec.Body)
	}

	// Not Returned before giving is refused; once given it is set once, and a
	// later return keeps it.
	notReturned := map[string]any{"whereabouts": "UNKNOWN", "comment": "left without notice"}
	if rec := api.do(t, "POST", "/api/v1/assets/"+id+"/not-returned", mgr, notReturned); rec.Code != http.StatusConflict {
		t.Errorf("mark in the office = %d %s", rec.Code, rec.Body)
	}
	form := map[string]any{"employee_id": empID, "given_date": today}
	rec = api.do(t, "POST", "/api/v1/assets/"+id+"/assignments/preview", mgr, form)
	give := map[string]any{"employee_id": empID, "given_date": today, "paper_form_signed": true,
		"form_hash": decode[map[string]any](t, rec.Body.Bytes())["document_hash"]}
	if rec := api.do(t, "POST", "/api/v1/assets/"+id+"/assignments", mgr, give); rec.Code != http.StatusCreated {
		t.Fatalf("give = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", "/api/v1/assets/"+id+"/not-returned", mgr, notReturned); rec.Code != http.StatusOK {
		t.Fatalf("mark = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", "/api/v1/assets/"+id+"/not-returned", mgr, notReturned); rec.Code != http.StatusConflict {
		t.Errorf("second mark = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "GET", "/api/v1/assets/summary/SIM", mgr, nil); !strings.Contains(rec.Body.String(), `"not_returned":1`) {
		t.Errorf("summary = %s", rec.Body)
	}
	if rec := api.do(t, "POST", "/api/v1/assets/"+id+"/return", mgr, map[string]any{"comment": "found"}); rec.Code != http.StatusOK {
		t.Fatalf("return after the mark = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "GET", "/api/v1/assets/"+id, mgr, nil)
	detail := decode[map[string]any](t, rec.Body.Bytes())
	last := detail["assignments"].([]any)[0].(map[string]any)
	if detail["location"] != "OFFICE" || last["not_returned_at"] == nil || last["whereabouts"] != "UNKNOWN" || last["returned_date"] != today {
		t.Errorf("after the return = %v", detail)
	}
	rec = api.do(t, "GET", "/api/v1/audit-events/assets/"+id, mgr, nil)
	for _, ev := range []string{"asset.updated", "asset.marked_not_returned", "asset.returned"} {
		if !strings.Contains(rec.Body.String(), ev) {
			t.Errorf("changes lack %s: %s", ev, rec.Body)
		}
	}

	// Furniture has no form: no preview, and it is given unsigned without a hash.
	rec = api.do(t, "POST", "/api/v1/assets", mgr, map[string]any{"kind": "EQUIPMENT", "category": "FURNITURE",
		"inventory_no": "FUR-000001", "name": "Desk"})
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"needs_form":false`) {
		t.Fatalf("add desk = %d %s", rec.Code, rec.Body)
	}
	desk := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)
	if rec := api.do(t, "POST", "/api/v1/assets/"+desk+"/assignments/preview", mgr, form); rec.Code != http.StatusNotFound {
		t.Errorf("preview a desk = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", "/api/v1/assets/"+desk+"/assignments", mgr,
		map[string]any{"employee_id": empID, "given_date": today, "plan": "Biz", "paper_form_signed": false, "form_hash": ""}); rec.Code != http.StatusBadRequest {
		t.Errorf("a plan for a desk = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "POST", "/api/v1/assets/"+desk+"/assignments", mgr,
		map[string]any{"employee_id": empID, "given_date": today, "paper_form_signed": false, "form_hash": ""})
	if body := decode[map[string]any](t, rec.Body.Bytes()); rec.Code != http.StatusCreated || body["form"] != nil || body["document_hash"] != nil {
		t.Errorf("give a desk = %d %s", rec.Code, rec.Body)
	}

	if rec := api.do(t, "GET", "/api/v1/assets?kind=SIM&page=200000000000000000", mgr, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("a huge page = %d %s", rec.Code, rec.Body)
	}
}

// Equipment & Furniture, and who holds each item, need the Equipment
// Assignments role (equipment.read): without it a manager may not list, count,
// add or find them, and an item is not found, on every route on it; SIMs stay
// everyone's. The role alone sees them but changes nothing.
func TestPostgresEquipmentNeedsTheRole(t *testing.T) {
	api, _ := newPostgresAPI(t)
	_, both := api.userWith(t, role.KeyManager, role.KeyEquipment)
	_, mgr := api.userWith(t, role.KeyManager)
	_, staff := api.userWith(t, role.KeyEmployee)
	_, viewer := api.userWith(t, role.KeyEmployee, role.KeyEquipment)
	rec := api.do(t, "POST", "/api/v1/employees", both, map[string]any{"first_name": "Rūta", "last_name": "Kazlauskienė"})
	empID := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)
	today := time.Now().Format(time.DateOnly)

	laptop := map[string]any{"kind": "EQUIPMENT", "category": "COMPUTER", "inventory_no": "PC-000001", "name": "Laptop", "non_return_value_cents": 90000}
	if rec := api.do(t, "POST", "/api/v1/assets", mgr, laptop); rec.Code != http.StatusForbidden {
		t.Errorf("add equipment without the role = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "POST", "/api/v1/assets", both, laptop)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add laptop = %d %s", rec.Code, rec.Body)
	}
	pc := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)
	form := map[string]any{"employee_id": empID, "given_date": today}
	rec = api.do(t, "POST", "/api/v1/assets/"+pc+"/assignments/preview", both, form)
	if rec.Code != http.StatusOK {
		t.Fatalf("preview = %d %s", rec.Code, rec.Body)
	}
	hash := decode[map[string]any](t, rec.Body.Bytes())["document_hash"]
	rec = api.do(t, "POST", "/api/v1/assets/"+pc+"/assignments", both, map[string]any{"employee_id": empID, "given_date": today, "paper_form_signed": true, "form_hash": hash})
	if rec.Code != http.StatusCreated {
		t.Fatalf("give laptop = %d %s", rec.Code, rec.Body)
	}
	assignment := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)
	sim := map[string]any{"kind": "SIM", "inventory_no": "SIM-000001", "sim_no": "0089370011", "phone_no": "+370 612 40118",
		"provider": "Telia", "non_return_value_cents": 2500, "connection_status": "ACTIVE"}
	if rec := api.do(t, "POST", "/api/v1/assets", mgr, sim); rec.Code != http.StatusCreated {
		t.Fatalf("add SIM without the role = %d %s", rec.Code, rec.Body)
	}

	for _, tok := range []string{mgr, staff} {
		for _, path := range []string{"/api/v1/assets?kind=EQUIPMENT", "/api/v1/assets/summary/EQUIPMENT"} {
			if rec := api.do(t, "GET", path, tok, nil); rec.Code != http.StatusForbidden {
				t.Errorf("GET %s without the role = %d %s", path, rec.Code, rec.Body)
			}
		}
		for _, path := range []string{"/api/v1/assets/" + pc, "/api/v1/audit-events/assets/" + pc,
			"/api/v1/assets/" + pc + "/assignments/" + assignment + "/form", "/api/v1/assets/" + pc + "/assignments/" + assignment + "/form.pdf"} {
			if rec := api.do(t, "GET", path, tok, nil); rec.Code != http.StatusNotFound {
				t.Errorf("GET %s without the role = %d %s", path, rec.Code, rec.Body)
			}
		}
		if rec := api.do(t, "GET", "/api/v1/assets/by-number/000001", tok, nil); strings.Contains(rec.Body.String(), "PC-000001") || !strings.Contains(rec.Body.String(), "SIM-000001") {
			t.Errorf("search without the role = %s", rec.Body)
		}
		if rec := api.do(t, "GET", "/api/v1/assets/by-employee/"+empID, tok, nil); rec.Code != http.StatusOK || rec.Body.String() != "[]\n" {
			t.Errorf("held without the role = %d %s", rec.Code, rec.Body)
		}
		if rec := api.do(t, "GET", "/api/v1/assets?kind=SIM", tok, nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "SIM-000001") {
			t.Errorf("SIMs without the role = %d %s", rec.Code, rec.Body)
		}
	}
	for _, path := range []string{"/return", "/not-returned", "/emails/blocking/copied"} {
		if rec := api.do(t, "POST", "/api/v1/assets/"+pc+path, mgr, map[string]any{}); rec.Code != http.StatusNotFound {
			t.Errorf("POST %s without the role = %d %s", path, rec.Code, rec.Body)
		}
	}

	for _, tok := range []string{both, viewer} {
		if rec := api.do(t, "GET", "/api/v1/assets/"+pc, tok, nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Kazlauskienė") {
			t.Errorf("laptop with the role = %d %s", rec.Code, rec.Body)
		}
		if rec := api.do(t, "GET", "/api/v1/assets/by-employee/"+empID, tok, nil); !strings.Contains(rec.Body.String(), "PC-000001") {
			t.Errorf("held with the role = %s", rec.Body)
		}
		if rec := api.do(t, "GET", "/api/v1/assets/summary/EQUIPMENT", tok, nil); !strings.Contains(rec.Body.String(), `"with_employees":1`) {
			t.Errorf("summary with the role = %s", rec.Body)
		}
	}
	if rec := api.do(t, "POST", "/api/v1/assets/"+pc+"/return", viewer, map[string]any{}); rec.Code != http.StatusForbidden {
		t.Errorf("return by the role alone = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", "/api/v1/assets/"+pc+"/return", both, map[string]any{}); rec.Code != http.StatusOK {
		t.Errorf("return with the role = %d %s", rec.Code, rec.Body)
	}
}

// SIM cards have their own pair (migration 0049): sim_cards.read to see
// them, sim_cards.manage to change them; assets.manage changes Equipment &
// Furniture only. A reader without sim_cards.read finds no SIM anywhere, as
// one without equipment.read finds no item.
func TestPostgresSIMCardsNeedTheirPermissions(t *testing.T) {
	api, _ := newPostgresAPI(t)
	_, mgr := api.userWith(t, role.KeyManager, role.KeyEquipment)
	_, equipmentOnly := api.userWith(t, role.KeyEquipment)
	simManager := api.tokenWith(t, role.SIMCardsRead, role.SIMCardsManage, role.EquipmentRead)
	itemManager := api.tokenWith(t, role.AssetsManage, role.SIMCardsRead, role.EquipmentRead)
	simReader := api.tokenWith(t, role.SIMCardsRead)
	rec := api.do(t, "POST", "/api/v1/employees", mgr, map[string]any{"first_name": "Rūta", "last_name": "Kazlauskienė"})
	empID := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)

	sim := map[string]any{"kind": "SIM", "inventory_no": "SIM-000001", "sim_no": "0089370011", "phone_no": "+370 612 40118",
		"provider": "Telia", "non_return_value_cents": 2500, "connection_status": "ACTIVE"}
	laptop := map[string]any{"kind": "EQUIPMENT", "category": "COMPUTER", "inventory_no": "PC-000001", "name": "Laptop", "non_return_value_cents": 90000}
	if rec := api.do(t, "POST", "/api/v1/assets", itemManager, sim); rec.Code != http.StatusForbidden {
		t.Errorf("add SIM with assets.manage = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", "/api/v1/assets", simManager, laptop); rec.Code != http.StatusForbidden {
		t.Errorf("add laptop with sim_cards.manage = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "GET", "/api/v1/assets/next-number/SIM", itemManager, nil); rec.Code != http.StatusForbidden {
		t.Errorf("next SIM number with assets.manage = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "GET", "/api/v1/assets/next-number/PC", simManager, nil); rec.Code != http.StatusForbidden {
		t.Errorf("next PC number with sim_cards.manage = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "GET", "/api/v1/assets/next-number/SIM", simManager, nil); rec.Code != http.StatusOK {
		t.Errorf("next SIM number with sim_cards.manage = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "POST", "/api/v1/assets", simManager, sim)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add SIM with sim_cards.manage = %d %s", rec.Code, rec.Body)
	}
	simID := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)
	rec = api.do(t, "POST", "/api/v1/assets", itemManager, laptop)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add laptop with assets.manage = %d %s", rec.Code, rec.Body)
	}
	pcID := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)

	status := map[string]any{"connection_status": "BLOCKED"}
	if rec := api.do(t, "PUT", "/api/v1/assets/"+simID+"/status", itemManager, status); rec.Code != http.StatusForbidden {
		t.Errorf("change SIM status with assets.manage = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", "/api/v1/assets/"+pcID+"/assignments/preview", simManager, map[string]any{"employee_id": empID, "given_date": time.Now().Format(time.DateOnly)}); rec.Code != http.StatusForbidden {
		t.Errorf("preview laptop form with sim_cards.manage = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "PUT", "/api/v1/assets/"+simID+"/status", simManager, status); rec.Code != http.StatusOK {
		t.Errorf("change SIM status with sim_cards.manage = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "PUT", "/api/v1/assets/"+simID+"/status", simReader, status); rec.Code != http.StatusForbidden {
		t.Errorf("change SIM status with sim_cards.read = %d %s", rec.Code, rec.Body)
	}

	// Without sim_cards.read: no register, no tiles, no PDF, no card, no search hit.
	for _, path := range []string{"/api/v1/assets?kind=SIM", "/api/v1/assets/summary/SIM", "/api/v1/assets/sim-cards.pdf"} {
		if rec := api.do(t, "GET", path, equipmentOnly, nil); rec.Code != http.StatusForbidden {
			t.Errorf("GET %s without sim_cards.read = %d %s", path, rec.Code, rec.Body)
		}
	}
	for _, path := range []string{"/api/v1/assets/" + simID, "/api/v1/audit-events/assets/" + simID} {
		if rec := api.do(t, "GET", path, equipmentOnly, nil); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s without sim_cards.read = %d %s", path, rec.Code, rec.Body)
		}
	}
	if rec := api.do(t, "GET", "/api/v1/assets/by-number/000001", equipmentOnly, nil); strings.Contains(rec.Body.String(), "SIM-000001") || !strings.Contains(rec.Body.String(), "PC-000001") {
		t.Errorf("search without sim_cards.read = %s", rec.Body)
	}
	for _, tok := range []string{simReader, mgr} {
		if rec := api.do(t, "GET", "/api/v1/assets/"+simID, tok, nil); rec.Code != http.StatusOK {
			t.Errorf("SIM with sim_cards.read = %d %s", rec.Code, rec.Body)
		}
	}
}

// An employee's profile and sizes have their own pairs (migration 0050): the
// name is everyone's, the rest blank without the read permission, in the
// employee, the list, search and their Changes; adding and editing need
// employee_profiles.manage, the sizes employee_sizes.manage, and Edit
// without it keeps them.
func TestPostgresEmployeeDataNeedsItsPermissions(t *testing.T) {
	api, _ := newPostgresAPI(t)
	_, staff := api.userWith(t, role.KeyEmployee)
	namesOnly := api.tokenWith(t, role.ItemSetsRead)
	profileClerk := api.tokenWith(t, role.EmployeeProfilesRead, role.EmployeeProfilesManage)
	sizer := api.tokenWith(t, role.EmployeeSizesRead, role.EmployeeSizesManage)

	full := map[string]any{"first_name": "Ona", "last_name": "Jonaitė", "code": "E-7", "height_cm": 170, "clothing_size": 48, "shoe_size": "39",
		"notes": "left-handed", "preferred_language": "lt"}
	if rec := api.do(t, "POST", "/api/v1/employees", sizer, full); rec.Code != http.StatusForbidden {
		t.Errorf("add without employee_profiles.manage = %d %s", rec.Code, rec.Body)
	}
	rec := api.do(t, "POST", "/api/v1/employees", staff, full)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add = %d %s", rec.Code, rec.Body)
	}
	id := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)

	for _, path := range []string{"/api/v1/employees/" + id, "/api/v1/employees", "/api/v1/employees/by-name/Jonait"} {
		body := api.do(t, "GET", path, namesOnly, nil).Body.String()
		if !strings.Contains(body, "Jonaitė") {
			t.Errorf("GET %s: the name is everyone's: %s", path, body)
		}
		for _, hidden := range []string{"E-7", "left-handed", `"lt"`, `"height_cm":170`, `"clothing_size":48`, `"shoe_size":"39"`} {
			if strings.Contains(body, hidden) {
				t.Errorf("GET %s without the read permissions shows %s: %s", path, hidden, body)
			}
		}
	}
	// Create Order's resolution shows its employee the same way.
	resolve := func(tok string) string {
		rec := api.do(t, "POST", "/api/v1/orders/resolve", tok, map[string]any{"employee_id": id, "lines": []any{}})
		if rec.Code != http.StatusOK {
			t.Fatalf("resolve = %d %s", rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	if body := resolve(namesOnly); !strings.Contains(body, "Jonaitė") || strings.Contains(body, "E-7") || strings.Contains(body, `"height_cm":170`) || strings.Contains(body, `"shoe_size":"39"`) {
		t.Errorf("resolve without the read permissions = %s", body)
	}
	if body := resolve(sizer); !strings.Contains(body, `"height_cm":170`) || strings.Contains(body, "E-7") {
		t.Errorf("resolve, sizes only = %s", body)
	}
	if body := resolve(profileClerk); strings.Contains(body, `"height_cm":170`) || !strings.Contains(body, "E-7") {
		t.Errorf("resolve, profile only = %s", body)
	}
	if body := api.do(t, "GET", "/api/v1/employees/"+id, sizer, nil).Body.String(); !strings.Contains(body, `"height_cm":170`) || strings.Contains(body, "E-7") {
		t.Errorf("sizes only = %s", body)
	}
	if body := api.do(t, "GET", "/api/v1/employees/"+id, profileClerk, nil).Body.String(); strings.Contains(body, `"height_cm":170`) || !strings.Contains(body, "E-7") {
		t.Errorf("profile only = %s", body)
	}

	// Edit without employee_sizes.manage keeps the sizes, whatever it sends.
	edit := map[string]any{"first_name": "Ona", "last_name": "Petraitė", "code": "E-8", "notes": "", "height_cm": nil, "clothing_size": nil, "shoe_size": nil}
	if rec := api.do(t, "PUT", "/api/v1/employees/"+id, sizer, edit); rec.Code != http.StatusForbidden {
		t.Errorf("edit without employee_profiles.manage = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "PUT", "/api/v1/employees/"+id, profileClerk, edit); rec.Code != http.StatusOK {
		t.Fatalf("edit = %d %s", rec.Code, rec.Body)
	}
	if body := api.do(t, "GET", "/api/v1/employees/"+id, staff, nil).Body.String(); !strings.Contains(body, "Petraitė") || !strings.Contains(body, `"height_cm":170`) {
		t.Errorf("after an edit without sizes = %s", body)
	}
	sizes := map[string]any{"height_cm": 176, "clothing_size": 50, "shoe_size": "40"}
	if rec := api.do(t, "PUT", "/api/v1/employees/"+id+"/sizes", profileClerk, sizes); rec.Code != http.StatusForbidden {
		t.Errorf("sizes without employee_sizes.manage = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "PUT", "/api/v1/employees/"+id+"/sizes", sizer, sizes); rec.Code != http.StatusOK {
		t.Errorf("sizes = %d %s", rec.Code, rec.Body)
	}

	// Changes: the name's change for everyone; sizes and the code only for their readers.
	body := api.do(t, "GET", "/api/v1/audit-events/employees/"+id, namesOnly, nil).Body.String()
	if !strings.Contains(body, "Petraitė") || strings.Contains(body, "employee.sizes_changed") || strings.Contains(body, "E-8") || strings.Contains(body, `"height_cm"`) {
		t.Errorf("Changes without the read permissions = %s", body)
	}
	if body := api.do(t, "GET", "/api/v1/audit-events/employees/"+id, staff, nil).Body.String(); !strings.Contains(body, "employee.sizes_changed") || !strings.Contains(body, "E-8") {
		t.Errorf("Changes with them = %s", body)
	}
	if rec := api.do(t, "GET", "/api/v1/employee-photos/"+id, namesOnly, nil); rec.Code != http.StatusForbidden {
		t.Errorf("photos without employee_profiles.read = %d", rec.Code)
	}
}

// upload sends one file as multipart/form-data, as the app's Upload Signed Form does.
func (a *testAPI) upload(t *testing.T, path, token, name string, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	fw.Write(data)
	mw.Close()
	req := httptest.NewRequest("POST", path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return rec
}

// Upload Signed Form (§9): what is accepted, how a copy downloads, and its event.
func TestPostgresAssetsSignedCopyHTTP(t *testing.T) {
	api, pool := newPostgresAPI(t)
	_, mgr := api.userWith(t, role.KeyManager)
	_, staff := api.userWith(t, role.KeyEmployee)
	rec := api.do(t, "POST", "/api/v1/employees", mgr, map[string]any{"first_name": "Jonas", "last_name": "Petraitis"})
	empID := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)
	today := time.Now().Format(time.DateOnly)
	rec = api.do(t, "POST", "/api/v1/assets", mgr, map[string]any{"kind": "SIM", "inventory_no": "SIM-000001", "sim_no": "0089370011",
		"phone_no": "+370 612 40118", "provider": "Telia", "plan": "Biz 10 GB", "non_return_value_cents": 2500, "connection_status": "ACTIVE"})
	id := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)
	form := map[string]any{"employee_id": empID, "given_date": today}
	rec = api.do(t, "POST", "/api/v1/assets/"+id+"/assignments/preview", mgr, form)
	rec = api.do(t, "POST", "/api/v1/assets/"+id+"/assignments", mgr, map[string]any{"employee_id": empID, "given_date": today,
		"paper_form_signed": true, "form_hash": decode[map[string]any](t, rec.Body.Bytes())["document_hash"]})
	assignment := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)
	path := "/api/v1/assets/" + id + "/assignments/" + assignment + "/signed-copies"
	if rec := api.do(t, "GET", "/api/v1/assets?kind=SIM&signed_copy=missing", mgr, nil); !strings.Contains(rec.Body.String(), `"total":1`) {
		t.Errorf("missing before = %s", rec.Body)
	}

	pdf := []byte("%PDF-1.7\n1 0 obj\n%%EOF\n")
	for name, c := range map[string]struct {
		token, file string
		data        []byte
		want        int
	}{
		"the employee role": {staff, "scan.pdf", pdf, http.StatusForbidden},
		"a web page":        {mgr, "scan.pdf", []byte("<html><script>alert(1)</script></html>"), http.StatusUnsupportedMediaType},
		"over 10 MB":        {mgr, "scan.pdf", append([]byte("%PDF-"), make([]byte, 10<<20)...), http.StatusRequestEntityTooLarge},
		"empty":             {mgr, "scan.pdf", nil, http.StatusBadRequest},
	} {
		if rec := api.upload(t, path, c.token, c.file, c.data); rec.Code != c.want {
			t.Errorf("%s = %d %s, want %d", name, rec.Code, rec.Body, c.want)
		}
	}
	if rec := api.do(t, "POST", path, mgr, map[string]any{"file": "x"}); rec.Code != http.StatusBadRequest {
		t.Errorf("JSON instead of a file = %d", rec.Code)
	}
	rec = api.upload(t, path, mgr, "Jonas form.pdf", pdf)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload = %d %s", rec.Code, rec.Body)
	}
	c := decode[map[string]any](t, rec.Body.Bytes())
	if c["file_name"] != "Jonas form.pdf" || c["content_type"] != "application/pdf" || c["size_bytes"] != float64(len(pdf)) || c["object_key"] != nil {
		t.Errorf("copy = %v", c)
	}
	// Anyone signed in reads it, as they read the form; as an attachment, never shown in the page.
	rec = api.do(t, "GET", path+"/"+c["id"].(string), staff, nil)
	if rec.Code != http.StatusOK || rec.Body.String() != string(pdf) || rec.Header().Get("Content-Type") != "application/pdf" ||
		rec.Header().Get("Content-Disposition") != `attachment; filename="Jonas form.pdf"` || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("download = %d %v %q", rec.Code, rec.Header(), rec.Body)
	}
	if rec := api.do(t, "GET", path+"/"+uuid.NewString(), mgr, nil); rec.Code != http.StatusNotFound {
		t.Errorf("an unknown copy = %d", rec.Code)
	}
	rec = api.do(t, "GET", "/api/v1/assets/"+id, mgr, nil)
	detail := decode[map[string]any](t, rec.Body.Bytes())
	open := detail["open_assignment"].(map[string]any)
	copies := detail["assignments"].([]any)[0].(map[string]any)["signed_copies"].([]any)
	if open["signed_copy_uploaded"] != true || len(copies) != 1 || copies[0].(map[string]any)["uploaded_by_name"] == "" {
		t.Errorf("asset = %v", detail)
	}
	if rec := api.do(t, "GET", "/api/v1/assets?kind=SIM&signed_copy=missing", mgr, nil); !strings.Contains(rec.Body.String(), `"total":0`) {
		t.Errorf("missing after = %s", rec.Body)
	}
	if rec := api.do(t, "GET", "/api/v1/assets?kind=SIM&signed_copy=yes", mgr, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("signed_copy=yes = %d", rec.Code)
	}
	if rec := api.do(t, "GET", "/api/v1/audit-events/assets/"+id, mgr, nil); !strings.Contains(rec.Body.String(), "asset.signed_copy_uploaded") {
		t.Errorf("changes = %s", rec.Body)
	}

	// Kept in the Document Vault (phase 5): one document for the assignment,
	// each copy a version with its id, linked to the asset and the employee,
	// its reading queued, and no event but the asset's.
	again := api.upload(t, path, mgr, "photo.pdf", []byte("%PDF-1.7 again\n%%EOF\n"))
	if again.Code != http.StatusCreated {
		t.Fatalf("second upload = %d %s", again.Code, again.Body)
	}
	second := decode[map[string]any](t, again.Body.Bytes())["id"].(string)
	ctx := context.Background()
	var docs, links, locked, jobs, vaultEvents int
	var title, origins string
	if err := pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM vault.documents WHERE type = 'asset.signed_form' AND source_kind = 'asset_signed_form' AND source_id = $1),
		(SELECT count(*) FROM vault.links l JOIN vault.documents d ON d.id = l.document_id WHERE d.source_id = $1),
		(SELECT count(*) FROM vault.links l JOIN vault.documents d ON d.id = l.document_id WHERE d.source_id = $1 AND l.locked),
		(SELECT count(*) FROM outbox.jobs WHERE kind = 'vault.extract_text' AND key IN ($2, $3) AND state = 'pending'),
		(SELECT count(*) FROM audit_events WHERE entity_type = 'vault_document'),
		(SELECT title FROM vault.documents WHERE source_id = $1),
		(SELECT string_agg(v.origin || ':' || v.id, ',' ORDER BY v.number) FROM vault.versions v
		 JOIN vault.documents d ON d.id = v.document_id WHERE d.source_id = $1)`,
		assignment, c["id"], second).Scan(&docs, &links, &locked, &jobs, &vaultEvents, &title, &origins); err != nil {
		t.Fatal(err)
	}
	if docs != 1 || links != 2 || locked != 2 || jobs != 2 || vaultEvents != 0 || title != "SIM-000001 · "+today ||
		origins != "original:"+c["id"].(string)+",added:"+second {
		t.Errorf("vault: %d documents, %d links (%d locked), %d jobs, %d vault events, title %q, versions %s",
			docs, links, locked, jobs, vaultEvents, title, origins)
	}
	rec = api.do(t, "GET", "/api/v1/vault/by-subject/asset/"+id, mgr, nil)
	hits := decode[[]map[string]any](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || len(hits) != 1 || hits[0]["type"] != "asset.signed_form" || hits[0]["versions"] != float64(2) {
		t.Fatalf("the asset's documents = %d %s", rec.Code, rec.Body)
	}
	// No one changes it in the vault: its source keeps it.
	if rec := api.do(t, "DELETE", "/api/v1/vault/documents/"+hits[0]["id"].(string), api.tokenWith(t, role.VaultRead, role.VaultManage, role.SIMCardsRead), nil); rec.Code != http.StatusForbidden {
		t.Errorf("removed in the vault = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "GET", "/api/v1/assets/"+id, mgr, nil)
	copies = decode[map[string]any](t, rec.Body.Bytes())["assignments"].([]any)[0].(map[string]any)["signed_copies"].([]any)
	if len(copies) != 2 || copies[0].(map[string]any)["id"] != second {
		t.Errorf("copies newest first = %v", copies)
	}
}

func TestPostgresCatalogueHTTPFlow(t *testing.T) {
	api, pool := newPostgresAPI(t)
	_, staff := api.userWith(t, role.KeyEmployee)
	_, mgr := api.userWith(t, role.KeyManager)

	item := map[string]any{"name": "Safety shoes", "icon": "shoes", "accounting_price_cents": 4999, "service_period_months": 12, "active": true, "display_rank": 1}
	if rec := api.do(t, "POST", "/api/v1/catalogue", staff, item); rec.Code != http.StatusForbidden {
		t.Errorf("employee create = %d, want 403", rec.Code)
	}
	rec := api.do(t, "POST", "/api/v1/catalogue", mgr, item)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	id := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)

	if rec := api.do(t, "POST", "/api/v1/catalogue", mgr, item); rec.Code != http.StatusConflict {
		t.Errorf("duplicate = %d, want 409", rec.Code)
	}
	withCurrency := map[string]any{"name": "X", "icon": "other", "active": true, "currency": "USD"}
	if rec := api.do(t, "POST", "/api/v1/catalogue", mgr, withCurrency); rec.Code != http.StatusBadRequest {
		t.Errorf("currency accepted: %d", rec.Code)
	}
	noActive := map[string]any{"name": "Y", "icon": "other"}
	if rec := api.do(t, "POST", "/api/v1/catalogue", mgr, noActive); rec.Code != http.StatusBadRequest {
		t.Errorf("missing active = %d, want 400", rec.Code)
	}
	// The size group is the picture's: an item may not send its own.
	withGroup := map[string]any{"name": "Z", "size_group": "NONE", "active": true}
	if rec := api.do(t, "POST", "/api/v1/catalogue", mgr, withGroup); rec.Code != http.StatusBadRequest {
		t.Errorf("size_group accepted: %d", rec.Code)
	}
	if got := decode[map[string]any](t, api.do(t, "GET", "/api/v1/catalogue/"+id, staff, nil).Body.Bytes()); got["size_group"] != "SHOES" {
		t.Errorf("shoes' size group = %v", got["size_group"])
	}

	// Pictures: everyone reads them; changing one takes catalogue.manage and
	// changes its items' size group.
	rec = api.do(t, "GET", "/api/v1/catalogue/pictures", staff, nil)
	pics := decode[[]map[string]any](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || len(pics) != len(catalogue.Icons) || pics[0]["icon"] != "shoes" || pics[0]["item_count"] != float64(1) {
		t.Fatalf("pictures = %d %s", rec.Code, rec.Body)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), `UPDATE catalogue_pictures SET size_group = 'SHOES' WHERE icon = 'shoes'`)
	})
	toNone := map[string]any{"size_group": "NONE"}
	if rec := api.do(t, "PUT", "/api/v1/catalogue/pictures/shoes", staff, toNone); rec.Code != http.StatusForbidden {
		t.Errorf("employee picture change = %d, want 403", rec.Code)
	}
	if rec := api.do(t, "PUT", "/api/v1/catalogue/pictures/boot", mgr, toNone); rec.Code != http.StatusNotFound {
		t.Errorf("unknown picture = %d, want 404", rec.Code)
	}
	if rec := api.do(t, "PUT", "/api/v1/catalogue/pictures/shoes", mgr, map[string]any{"size_group": "GLOVES"}); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown size group = %d, want 400", rec.Code)
	}
	if rec := api.do(t, "PUT", "/api/v1/catalogue/pictures/shoes", mgr, toNone); rec.Code != http.StatusOK {
		t.Fatalf("picture change = %d %s", rec.Code, rec.Body)
	}
	if got := decode[map[string]any](t, api.do(t, "GET", "/api/v1/catalogue/"+id, staff, nil).Body.Bytes()); got["size_group"] != "NONE" {
		t.Errorf("shoes' size group after the picture changed = %v", got["size_group"])
	}
	if rec := api.do(t, "PUT", "/api/v1/catalogue/pictures/shoes", mgr, map[string]any{"size_group": "SHOES"}); rec.Code != http.StatusOK {
		t.Fatalf("picture change back = %d %s", rec.Code, rec.Body)
	}

	// A price not yet set is allowed in the catalogue.
	rec = api.do(t, "POST", "/api/v1/catalogue", mgr, map[string]any{"name": "Safety helmet", "icon": "other", "active": true, "display_rank": 5})
	if rec.Code != http.StatusCreated {
		t.Fatalf("draft item = %d %s", rec.Code, rec.Body)
	}
	helmet := decode[map[string]any](t, rec.Body.Bytes())
	if helmet["accounting_price_cents"] != nil || helmet["currency"] != "EUR" {
		t.Errorf("draft = %v", helmet)
	}

	if rec := api.do(t, "POST", "/api/v1/catalogue/"+helmet["id"].(string)+"/deactivate", mgr, nil); rec.Code != http.StatusOK {
		t.Errorf("deactivate = %d", rec.Code)
	}
	rec = api.do(t, "GET", "/api/v1/catalogue/active", staff, nil)
	active := decode[[]map[string]any](t, rec.Body.Bytes())
	if len(active) != 1 || active[0]["id"] != id {
		t.Errorf("active = %s", rec.Body)
	}
	rec = api.do(t, "GET", "/api/v1/catalogue", staff, nil)
	if all := decode[[]map[string]any](t, rec.Body.Bytes()); len(all) != 2 {
		t.Errorf("all = %s", rec.Body)
	}

	item["accounting_price_cents"] = 5499
	if rec := api.do(t, "PUT", "/api/v1/catalogue/"+id, mgr, item); rec.Code != http.StatusOK {
		t.Errorf("update = %d %s", rec.Code, rec.Body)
	}

	// Prices take item_prices.manage on top of catalogue.manage: without it an
	// item is edited with its prices as they are, and added without any.
	editor := api.tokenWith(t, role.CatalogueManage)
	item["details"] = "S3"
	if rec := api.do(t, "PUT", "/api/v1/catalogue/"+id, editor, item); rec.Code != http.StatusOK {
		t.Errorf("edit keeping the price = %d %s", rec.Code, rec.Body)
	}
	item["accounting_price_cents"] = 5999
	if rec := api.do(t, "PUT", "/api/v1/catalogue/"+id, editor, item); rec.Code != http.StatusForbidden {
		t.Errorf("price change without item_prices.manage = %d, want 403", rec.Code)
	}
	item["accounting_price_cents"] = 5499
	if rec := api.do(t, "POST", "/api/v1/catalogue", editor, map[string]any{"name": "Visor", "icon": "other", "active": true, "purchase_price_cents": 100}); rec.Code != http.StatusForbidden {
		t.Errorf("new item with a price without item_prices.manage = %d, want 403", rec.Code)
	}

	// Move: the helmet in front of the shoes; managers only; answers the new order.
	helmetID := helmet["id"].(string)
	before := map[string]any{"before_id": id}
	if rec := api.do(t, "POST", "/api/v1/catalogue/"+helmetID+"/move", staff, before); rec.Code != http.StatusForbidden {
		t.Errorf("employee move = %d, want 403", rec.Code)
	}
	rec = api.do(t, "POST", "/api/v1/catalogue/"+helmetID+"/move", mgr, before)
	if order := decode[[]map[string]any](t, rec.Body.Bytes()); rec.Code != http.StatusOK || len(order) != 2 || order[0]["id"] != helmetID {
		t.Fatalf("move = %d %s", rec.Code, rec.Body)
	}
	if all := decode[[]map[string]any](t, api.do(t, "GET", "/api/v1/catalogue", staff, nil).Body.Bytes()); all[0]["id"] != helmetID {
		t.Errorf("the moved item is not first when read again: %v", all)
	}
	if rec := api.do(t, "POST", "/api/v1/catalogue/"+helmetID+"/move", mgr, map[string]any{"before_id": uuid.NewString()}); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown before_id = %d, want 400", rec.Code)
	}
	if rec := api.do(t, "POST", "/api/v1/catalogue/"+uuid.NewString()+"/move", mgr, map[string]any{}); rec.Code != http.StatusNotFound {
		t.Errorf("unknown item = %d, want 404", rec.Code)
	}
}

// TestPostgresCreateOrderResolution covers the Create Order read path end to
// end: item set CRUD, Apply Item Set, and resolving after a size is saved.
func TestPostgresCreateOrderResolution(t *testing.T) {
	api, _ := newPostgresAPI(t)
	_, staff := api.userWith(t, role.KeyEmployee)
	_, mgr := api.userWith(t, role.KeyManager)

	mkItem := func(body map[string]any) string {
		t.Helper()
		body["active"] = true
		rec := api.do(t, "POST", "/api/v1/catalogue", mgr, body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("item = %d %s", rec.Code, rec.Body)
		}
		return decode[map[string]any](t, rec.Body.Bytes())["id"].(string)
	}
	shoes := mkItem(map[string]any{"name": "Safety shoes", "icon": "shoes", "accounting_price_cents": 4999, "service_period_months": 12})
	jacket := mkItem(map[string]any{"name": "Work jacket", "icon": "jacket", "accounting_price_cents": 3999, "service_period_months": 24})
	gloves := mkItem(map[string]any{"name": "Protective gloves", "icon": "other", "accounting_price_cents": 250, "service_period_months": 1})

	rec := api.do(t, "POST", "/api/v1/employees", staff, map[string]any{"first_name": "Ona", "last_name": "K", "height_cm": 170})
	emp := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)

	set := map[string]any{"name": "Starter", "active": true, "lines": []map[string]any{
		{"catalogue_item_id": jacket, "default_quantity": 1},
		{"catalogue_item_id": shoes, "default_quantity": 1},
		{"catalogue_item_id": gloves, "default_quantity": 10},
	}}
	if rec := api.do(t, "POST", "/api/v1/item-sets", staff, set); rec.Code != http.StatusForbidden {
		t.Errorf("employee creates set = %d, want 403", rec.Code)
	}
	rec = api.do(t, "POST", "/api/v1/item-sets", mgr, set)
	if rec.Code != http.StatusCreated {
		t.Fatalf("set = %d %s", rec.Code, rec.Body)
	}
	setID := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)

	type line struct {
		CatalogueItemID      string  `json:"catalogue_item_id"`
		Size                 *string `json:"size"`
		SizeSuggested        bool    `json:"size_suggested"`
		SizeMissing          bool    `json:"size_missing"`
		Quantity             int     `json:"quantity"`
		AccountingPriceCents *int64  `json:"accounting_price_cents"`
	}
	type resolution struct {
		Employee  map[string]any `json:"employee"`
		Lines     []line         `json:"lines"`
		Orderable bool           `json:"orderable"`
	}

	rec = api.do(t, "GET", "/api/v1/item-sets/"+setID+"/apply/"+emp, staff, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("apply = %d %s", rec.Code, rec.Body)
	}
	res := decode[resolution](t, rec.Body.Bytes())
	if len(res.Lines) != 3 || res.Lines[0].CatalogueItemID != jacket || res.Lines[2].Quantity != 10 {
		t.Fatalf("apply lines = %+v", res.Lines)
	}
	if res.Lines[0].Size == nil || *res.Lines[0].Size != "50" || !res.Lines[0].SizeSuggested { // 170 cm → 50
		t.Errorf("jacket = %+v", res.Lines[0])
	}
	if !res.Lines[1].SizeMissing || res.Orderable { // no shoe size saved; never inferred
		t.Errorf("shoes = %+v orderable=%v", res.Lines[1], res.Orderable)
	}
	if res.Employee["full_name"] != "Ona K" {
		t.Errorf("employee = %v", res.Employee)
	}

	// Save as Employee Default, then re-resolve: fresh data, now orderable.
	api.do(t, "PUT", "/api/v1/employees/"+emp+"/sizes", staff, map[string]any{"height_cm": 170, "shoe_size": "40"})
	rec = api.do(t, "POST", "/api/v1/orders/resolve", staff, map[string]any{"employee_id": emp, "lines": []map[string]any{
		{"catalogue_item_id": shoes, "quantity": 1}, {"catalogue_item_id": gloves, "quantity": 2}, {"catalogue_item_id": gloves, "quantity": 3},
	}})
	res = decode[resolution](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || len(res.Lines) != 2 || *res.Lines[0].Size != "40" || res.Lines[1].Quantity != 5 || !res.Orderable {
		t.Errorf("resolve = %d %s", rec.Code, rec.Body)
	}

	// Quantity below 1 is rejected; a non-integer fails JSON decoding.
	bad := map[string]any{"employee_id": emp, "lines": []map[string]any{{"catalogue_item_id": shoes, "quantity": 0}}}
	if rec := api.do(t, "POST", "/api/v1/orders/resolve", staff, bad); rec.Code != http.StatusBadRequest {
		t.Errorf("quantity 0 = %d", rec.Code)
	}
	bad["lines"] = []map[string]any{{"catalogue_item_id": shoes, "quantity": 1.5}}
	if rec := api.do(t, "POST", "/api/v1/orders/resolve", staff, bad); rec.Code != http.StatusBadRequest {
		t.Errorf("quantity 1.5 = %d", rec.Code)
	}

	// A deactivated set cannot be applied.
	set["active"] = false
	api.do(t, "PUT", "/api/v1/item-sets/"+setID, mgr, set)
	if rec := api.do(t, "GET", "/api/v1/item-sets/"+setID+"/apply/"+emp, staff, nil); rec.Code != http.StatusNotFound {
		t.Errorf("apply inactive = %d, want 404", rec.Code)
	}
}

// TestPostgresMarkAsOrderedHTTP covers algorithm B over HTTP: the response is
// the stored snapshot, client-supplied prices are rejected, and a missing
// catalogue price blocks the order with 409.
func TestPostgresMarkAsOrderedHTTP(t *testing.T) {
	api, _ := newPostgresAPI(t)
	_, staff := api.userWith(t, role.KeyEmployee)
	_, mgr := api.userWith(t, role.KeyManager)

	mk := func(body map[string]any) string {
		t.Helper()
		body["active"] = true
		rec := api.do(t, "POST", "/api/v1/catalogue", mgr, body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("item = %d %s", rec.Code, rec.Body)
		}
		return decode[map[string]any](t, rec.Body.Bytes())["id"].(string)
	}
	shoes := mk(map[string]any{"name": "Safety shoes", "details": "S3", "icon": "shoes", "purchase_price_cents": 3800, "accounting_price_cents": 4999, "service_period_months": 12})
	helmet := mk(map[string]any{"name": "Safety helmet", "icon": "other"})
	rec := api.do(t, "POST", "/api/v1/employees", staff, map[string]any{"first_name": "Jonas", "last_name": "P", "code": "W-17"})
	emp := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)

	body := map[string]any{"employee_id": emp, "lines": []map[string]any{{"catalogue_item_id": shoes, "quantity": 2, "size": "43"}}}
	rec = api.do(t, "POST", "/api/v1/orders", staff, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("mark = %d %s", rec.Code, rec.Body)
	}
	o := decode[map[string]any](t, rec.Body.Bytes())
	if o["status"] != "ORDERED" || o["total_cents"] != float64(9998) || o["employee_code"] != "W-17" || o["given_at"] != nil {
		t.Errorf("order = %v", o)
	}
	if rn, _ := o["record_number"].(string); len(rn) != 9 || rn[:3] != "WE-" {
		t.Errorf("record number = %v", o["record_number"])
	}
	lines := o["lines"].([]any)
	if l := lines[0].(map[string]any); l["item_details"] != "S3" || l["size"] != "43" || l["accounting_price_cents"] != float64(4999) ||
		l["purchase_price_cents"] != float64(3800) {
		t.Errorf("line = %v", l)
	}

	rec = api.do(t, "GET", "/api/v1/orders/"+o["id"].(string), staff, nil)
	if rec.Code != http.StatusOK || decode[map[string]any](t, rec.Body.Bytes())["record_number"] != o["record_number"] {
		t.Errorf("get = %d %s", rec.Code, rec.Body)
	}

	withPrice := map[string]any{"employee_id": emp, "lines": []map[string]any{{"catalogue_item_id": shoes, "quantity": 1, "size": "43", "accounting_price_cents": 1}}}
	if rec := api.do(t, "POST", "/api/v1/orders", staff, withPrice); rec.Code != http.StatusBadRequest {
		t.Errorf("client price accepted: %d", rec.Code)
	}
	noPrice := map[string]any{"employee_id": emp, "lines": []map[string]any{{"catalogue_item_id": helmet, "quantity": 1}}}
	if rec := api.do(t, "POST", "/api/v1/orders", staff, noPrice); rec.Code != http.StatusConflict {
		t.Errorf("missing price = %d, want 409 (%s)", rec.Code, rec.Body)
	}
	for _, q := range []any{0, -1, 1.5, "2"} {
		bad := map[string]any{"employee_id": emp, "lines": []map[string]any{{"catalogue_item_id": shoes, "quantity": q, "size": "43"}}}
		if rec := api.do(t, "POST", "/api/v1/orders", staff, bad); rec.Code != http.StatusBadRequest {
			t.Errorf("quantity %v = %d, want 400", q, rec.Code)
		}
	}
	noSize := map[string]any{"employee_id": emp, "lines": []map[string]any{{"catalogue_item_id": shoes, "quantity": 1}}}
	if rec := api.do(t, "POST", "/api/v1/orders", staff, noSize); rec.Code != http.StatusBadRequest {
		t.Errorf("missing size = %d, want 400", rec.Code)
	}

	// Only the manager role deletes an order (demo and test orders); it then leaves History.
	id := o["id"].(string)
	_, adminTok := api.userWith(t, role.KeyAdmin)
	for _, tok := range []string{staff, adminTok} {
		if rec := api.do(t, "DELETE", "/api/v1/orders/"+id, tok, nil); rec.Code != http.StatusForbidden {
			t.Errorf("delete by a non-manager = %d, want 403", rec.Code)
		}
	}
	if rec := api.do(t, "DELETE", "/api/v1/orders/"+id, mgr, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "GET", "/api/v1/orders/"+id, staff, nil); rec.Code != http.StatusNotFound {
		t.Errorf("get deleted = %d, want 404", rec.Code)
	}
	if rec := api.do(t, "GET", "/api/v1/orders", staff, nil); decode[map[string]any](t, rec.Body.Bytes())["total"] != float64(0) {
		t.Errorf("history after delete = %s", rec.Body)
	}
	if rec := api.do(t, "DELETE", "/api/v1/orders/"+id, mgr, nil); rec.Code != http.StatusNotFound {
		t.Errorf("second delete = %d, want 404", rec.Code)
	}
}

func TestPostgresHistoryHTTP(t *testing.T) {
	api, _ := newPostgresAPI(t)
	_, staff := api.userWith(t, role.KeyEmployee)
	_, mgr := api.userWith(t, role.KeyManager)

	rec := api.do(t, "POST", "/api/v1/catalogue", mgr, map[string]any{"name": "Gloves", "icon": "other", "accounting_price_cents": 250, "service_period_months": 1, "active": true})
	gloves := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)
	var emps []string
	for _, n := range []string{"Jonas", "Ona"} {
		rec := api.do(t, "POST", "/api/v1/employees", staff, map[string]any{"first_name": n, "last_name": "X"})
		emps = append(emps, decode[map[string]any](t, rec.Body.Bytes())["id"].(string))
	}
	for _, e := range []string{emps[0], emps[1], emps[0]} {
		body := map[string]any{"employee_id": e, "lines": []map[string]any{{"catalogue_item_id": gloves, "quantity": 1}}}
		if rec := api.do(t, "POST", "/api/v1/orders", staff, body); rec.Code != http.StatusCreated {
			t.Fatalf("order = %d %s", rec.Code, rec.Body)
		}
	}

	type page struct {
		Orders []struct {
			RecordNumber      string           `json:"record_number"`
			EmployeeID        string           `json:"employee_id"`
			EmployeeFirstName string           `json:"employee_first_name"`
			Status            string           `json:"status"`
			UsageMonths       *float64         `json:"usage_months"`
			Lines             []map[string]any `json:"lines"`
		} `json:"orders"`
		Page, PageSize, Total int
	}
	rec = api.do(t, "GET", "/api/v1/orders", staff, nil)
	all := decode[page](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || all.Total != 3 || len(all.Orders) != 3 || all.Orders[0].RecordNumber <= all.Orders[2].RecordNumber {
		t.Fatalf("history = %d %s", rec.Code, rec.Body)
	}
	if all.Orders[0].Status != "ORDERED" || all.Orders[0].UsageMonths != nil || len(all.Orders[0].Lines) != 1 {
		t.Errorf("first = %+v", all.Orders[0])
	}
	rec = api.do(t, "GET", "/api/v1/orders?employee_id="+emps[0]+"&status=ORDERED&page_size=1&page=2", staff, nil)
	p := decode[page](t, rec.Body.Bytes())
	if p.Total != 2 || len(p.Orders) != 1 || p.Orders[0].EmployeeID != emps[0] {
		t.Errorf("filtered = %s", rec.Body)
	}
	// ?record= finds one order by its number, as typed.
	last := all.Orders[2].RecordNumber
	rec = api.do(t, "GET", "/api/v1/orders?record="+strings.ToLower(last), staff, nil)
	if p := decode[page](t, rec.Body.Bytes()); rec.Code != http.StatusOK || p.Total != 1 || p.Orders[0].RecordNumber != last {
		t.Errorf("by record = %d %s", rec.Code, rec.Body)
	}
	for _, bad := range []string{"?status=DRAFT", "?from=yesterday", "?page=x", "?employee_id=nope", "?sort=asc", "?sort=total&dir=up", "?order=total", "?record=WE-x"} {
		if rec := api.do(t, "GET", "/api/v1/orders"+bad, staff, nil); rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", bad, rec.Code)
		}
	}
	// Ona sorts after Jonas, so she comes first when descending.
	if rec := api.do(t, "GET", "/api/v1/orders?sort=employee&dir=desc", staff, nil); rec.Code != http.StatusOK {
		t.Errorf("sorted = %d %s", rec.Code, rec.Body)
	} else if p := decode[page](t, rec.Body.Bytes()); len(p.Orders) == 0 || p.Orders[0].EmployeeFirstName != "Ona" || p.Orders[len(p.Orders)-1].EmployeeFirstName != "Jonas" {
		t.Errorf("employee desc = %s", rec.Body)
	}
	rec = api.do(t, "GET", "/api/v1/orders?status=GIVEN", staff, nil)
	if rec.Code != http.StatusOK || decode[page](t, rec.Body.Bytes()).Total != 0 {
		t.Errorf("no GIVEN yet = %s", rec.Body)
	}

	// The item page lists the orders holding an item, and its price history.
	rec = api.do(t, "POST", "/api/v1/catalogue", mgr, map[string]any{"name": "Vest", "icon": "other", "accounting_price_cents": 900, "service_period_months": 12, "active": true})
	vest := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)
	body := map[string]any{"employee_id": emps[1], "lines": []map[string]any{{"catalogue_item_id": vest, "quantity": 2}}}
	if rec := api.do(t, "POST", "/api/v1/orders", staff, body); rec.Code != http.StatusCreated {
		t.Fatalf("vest order = %d %s", rec.Code, rec.Body)
	}
	for item, want := range map[string]int{gloves: 3, vest: 1} {
		rec = api.do(t, "GET", "/api/v1/orders?catalogue_item_id="+item, staff, nil)
		if p := decode[page](t, rec.Body.Bytes()); rec.Code != http.StatusOK || p.Total != want {
			t.Errorf("orders with %s = %s, want %d", item, rec.Body, want)
		}
	}
	if rec := api.do(t, "GET", "/api/v1/orders?catalogue_item_id=nope", staff, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("bad item id = %d, want 400", rec.Code)
	}
	rec = api.do(t, "GET", "/api/v1/catalogue/"+vest+"/price-history", staff, nil)
	if h := decode[[]map[string]any](t, rec.Body.Bytes()); rec.Code != http.StatusOK || len(h) != 1 || h[0]["event"] != "catalogue.created" ||
		h[0]["accounting_price_cents"] != float64(900) || h[0]["before_accounting_cents"] != nil {
		t.Errorf("price history = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "GET", "/api/v1/catalogue/"+uuid.NewString()+"/price-history", staff, nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown item history = %d, want 404", rec.Code)
	}
	type settingsBody struct {
		Timezone           string                 `json:"timezone"`
		SIMProviders       []settings.SIMProvider `json:"sim_providers"`
		DefaultSIMProvider *string                `json:"default_sim_provider"`
		DefaultValueCents  *int64                 `json:"default_sim_non_return_value_cents"`
	}
	rec = api.do(t, "GET", "/api/v1/settings", staff, nil)
	if s := decode[settingsBody](t, rec.Body.Bytes()); s.Timezone != "Europe/Vilnius" || s.SIMProviders == nil || s.DefaultSIMProvider != nil || s.DefaultValueCents != nil {
		t.Errorf("settings = %s", rec.Body)
	}
	// An administrator lists the SIM providers (as ppe_app); everyone reads them for Add SIM.
	_, settingsAdmin := api.userWith(t, role.KeyAdmin)
	providers := map[string]any{"providers": []map[string]any{{"name": " Telia ", "email": "sim@telia.lt", "default_plan": "Biz 10 GB"}, {"name": "Bitė"}},
		"default": "Telia", "default_non_return_value_cents": 2500}
	if rec := api.do(t, "PUT", "/api/v1/settings/sim-providers", settingsAdmin, providers); rec.Code != http.StatusOK {
		t.Fatalf("sim providers = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "PUT", "/api/v1/settings/sim-providers", settingsAdmin, map[string]any{"providers": []map[string]any{{"name": "Telia"}}, "default": "Tele2"}); rec.Code != http.StatusBadRequest {
		t.Errorf("an unlisted default = %d, want 400", rec.Code)
	}
	if rec := api.do(t, "PUT", "/api/v1/settings/sim-providers", settingsAdmin, map[string]any{"providers": []map[string]any{{"name": "Telia"}}, "default_non_return_value_cents": -1}); rec.Code != http.StatusBadRequest {
		t.Errorf("a negative default value = %d, want 400", rec.Code)
	}
	if rec := api.do(t, "PUT", "/api/v1/settings/sim-providers", settingsAdmin, map[string]any{"providers": []map[string]any{{"name": "Telia", "email": "telia"}}}); rec.Code != http.StatusBadRequest {
		t.Errorf("a provider's e-mail that is none = %d, want 400", rec.Code)
	}
	rec = api.do(t, "GET", "/api/v1/settings", staff, nil)
	want := []settings.SIMProvider{{Name: "Telia", Email: "sim@telia.lt", DefaultPlan: "Biz 10 GB"}, {Name: "Bitė"}}
	if s := decode[settingsBody](t, rec.Body.Bytes()); !slices.Equal(s.SIMProviders, want) || s.DefaultSIMProvider == nil || *s.DefaultSIMProvider != "Telia" ||
		s.DefaultValueCents == nil || *s.DefaultValueCents != 2500 {
		t.Errorf("settings = %s", rec.Body)
	}
}

// TestPostgresConfirmationHTTP walks Open Employee Confirmation → public page
// → Confirm Receipt, and the paper path, over HTTP.
func TestPostgresConfirmationHTTP(t *testing.T) {
	api, pool := newPostgresAPI(t)
	_, staff := api.userWith(t, role.KeyEmployee)
	_, mgr := api.userWith(t, role.KeyManager)

	rec := api.do(t, "POST", "/api/v1/catalogue", mgr, map[string]any{"name": "Gloves", "icon": "other", "accounting_price_cents": 250, "service_period_months": 1, "active": true})
	gloves := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)
	rec = api.do(t, "POST", "/api/v1/employees", staff, map[string]any{"first_name": "Ona", "last_name": "K"})
	emp := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)
	place := func() string {
		t.Helper()
		rec := api.do(t, "POST", "/api/v1/orders", staff, map[string]any{"employee_id": emp, "lines": []map[string]any{{"catalogue_item_id": gloves, "quantity": 2}}})
		return decode[map[string]any](t, rec.Body.Bytes())["id"].(string)
	}

	id := place()
	rec = api.do(t, "POST", "/api/v1/orders/"+id+"/confirmation-link", staff, nil)
	if rec.Code != http.StatusCreated || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("link = %d %s", rec.Code, rec.Body)
	}
	link := decode[map[string]string](t, rec.Body.Bytes())["url"]
	const prefix = "https://work.example.com/confirm/"
	if len(link) <= len(prefix) || link[:len(prefix)] != prefix {
		t.Fatalf("url = %q", link)
	}
	token := link[len(prefix):]

	type record struct {
		OrderID      *string        `json:"order_id"`
		Receipt      map[string]any `json:"receipt"`
		DocumentHash string         `json:"document_hash"`
		Status       string         `json:"status"`
		Confirmation map[string]any `json:"confirmation"`
	}
	rec = api.do(t, "POST", "/api/v1/confirmations/view", "", map[string]any{"token": token})
	view := decode[record](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || view.Status != "ORDERED" || view.OrderID != nil || view.Receipt["confirmation_text_ru"] == "" || len(view.DocumentHash) != 64 {
		t.Fatalf("view = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", "/api/v1/confirmations/confirm", "", map[string]any{"token": token, "confirmed": false}); rec.Code != http.StatusBadRequest {
		t.Errorf("unchecked = %d", rec.Code)
	}
	rec = api.do(t, "POST", "/api/v1/confirmations/confirm", "", map[string]any{"token": token, "confirmed": true})
	given := decode[record](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || given.Status != "GIVEN" || given.Confirmation["method"] != "ELECTRONIC" || given.DocumentHash != view.DocumentHash {
		t.Fatalf("confirm = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "POST", "/api/v1/confirmations/confirm", "", map[string]any{"token": token, "confirmed": true})
	if rec.Code != http.StatusOK || decode[record](t, rec.Body.Bytes()).Status != "GIVEN" {
		t.Errorf("second confirm = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", "/api/v1/orders/"+id+"/confirmation-link", staff, nil); rec.Code != http.StatusConflict {
		t.Errorf("link for GIVEN = %d, want 409", rec.Code)
	}
	if rec := api.do(t, "POST", "/api/v1/confirmations/view", "", map[string]any{"token": "bogus"}); rec.Code != http.StatusGone {
		t.Errorf("unknown token = %d, want 410", rec.Code)
	}
	rec = api.do(t, "GET", "/api/v1/orders/"+id+"/record", staff, nil)
	if r := decode[record](t, rec.Body.Bytes()); rec.Code != http.StatusOK || r.OrderID == nil || r.DocumentHash != view.DocumentHash {
		t.Errorf("record = %d %s", rec.Code, rec.Body)
	}

	// Paper.
	id2 := place()
	rec = api.do(t, "POST", "/api/v1/orders/"+id2+"/confirm-paper", staff, nil)
	if r := decode[record](t, rec.Body.Bytes()); rec.Code != http.StatusOK || r.Status != "GIVEN" || r.Confirmation["method"] != "PAPER" {
		t.Errorf("paper = %d %s", rec.Code, rec.Body)
	}

	// In person (hand-over mode): refused without the tick, then GIVEN.
	id3 := place()
	if rec = api.do(t, "POST", "/api/v1/orders/"+id3+"/confirm-in-person", staff, map[string]any{"confirmed": false}); rec.Code != http.StatusBadRequest {
		t.Errorf("unticked in person = %d, want 400", rec.Code)
	}
	rec = api.do(t, "POST", "/api/v1/orders/"+id3+"/confirm-in-person", staff, map[string]any{"confirmed": true})
	if r := decode[record](t, rec.Body.Bytes()); rec.Code != http.StatusOK || r.Status != "GIVEN" || r.Confirmation["method"] != "IN_PERSON" {
		t.Errorf("in person = %d %s", rec.Code, rec.Body)
	}

	// The first opening of the link is on the order's Changes and in Usage's funnel;
	// the staff app's requests count the staff member as active today.
	rec = api.do(t, "GET", "/api/v1/audit-events/orders/"+id, staff, nil)
	if !strings.Contains(rec.Body.String(), `"event":"order.confirmation_link_opened"`) || strings.Count(rec.Body.String(), "order.confirmation_link_opened") != 1 {
		t.Errorf("order changes = %s", rec.Body)
	}
	_, admin := api.userWith(t, role.KeyAdmin)
	if rec := api.do(t, "GET", "/api/v1/usage", mgr, nil); rec.Code != http.StatusForbidden {
		t.Errorf("a manager reads Usage: %d", rec.Code)
	}
	rec = api.do(t, "GET", "/api/v1/usage", admin, nil)
	u := decode[usage.Report](t, rec.Body.Bytes())
	if rec.Code != 200 || u.Funnel.Created < 1 || u.Funnel.Opened != 1 || u.Funnel.Confirmed != 1 || len(u.Days) != usage.Days {
		t.Errorf("usage = %d funnel %+v", rec.Code, u.Funnel)
	}

	// The token never reaches a URL the API logs.
	var n int
	pool.QueryRow(context.Background(), `SELECT count(*) FROM order_confirmations WHERE token_hash = $1`, token).Scan(&n)
	if n != 0 {
		t.Error("plaintext token stored")
	}
}

// Before the backup agent has reported, the report is complete and says so:
// no agent, no runs (an empty list, never null), overdue.
func TestPostgresBackupsHTTP(t *testing.T) {
	api, pool := newPostgresAPI(t)
	if _, err := pool.Exec(context.Background(), `SET LOCAL ppe.allow_truncate = on; TRUNCATE dbbackup_runs, dbbackup_agents`); err != nil {
		t.Fatal(err)
	}
	_, adminTok := api.userWith(t, role.KeyAdmin)
	_, managerTok := api.userWith(t, role.KeyManager)
	if code := api.do(t, "GET", "/api/v1/backups", managerTok, nil).Code; code != http.StatusForbidden {
		t.Errorf("manager: %d, want 403", code)
	}
	rec := api.do(t, "GET", "/api/v1/backups", adminTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin: %d %s", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	for _, want := range []string{`"agent":null`, `"last_success":null`, `"runs":[]`, `"stale":true`, `"agent_offline":true`, `"kept":{"count":0,"bytes":0}`, `"timezone":"UTC"`} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %s: %s", want, body)
		}
	}
}

// An empty database gives a complete dashboard: twelve zero months and empty
// lists (never null), so the page needs no special case for a new install.
func TestPostgresDashboardHTTP(t *testing.T) {
	api, _ := newPostgresAPI(t)
	_, adminTok := api.userWith(t, role.KeyAdmin)
	_, managerTok := api.userWith(t, role.KeyManager)

	if code := api.do(t, "GET", "/api/v1/dashboard", managerTok, nil).Code; code != http.StatusForbidden {
		t.Errorf("manager: %d, want 403", code)
	}
	rec := api.do(t, "GET", "/api/v1/dashboard", adminTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin: %d %s", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	for _, want := range []string{`"longest":[]`, `"top_items":[]`, `"next":[]`, `"timezone":"UTC"`, `"oldest_days":null`, `"users":3`, `"admins":2`} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %s: %s", want, body)
		}
	}
	var out struct {
		Months []struct {
			Month string `json:"month"`
		} `json:"months"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Months) != 12 || out.Months[11].Month != time.Now().UTC().Format("2006-01") {
		t.Errorf("months = %+v (%v)", out.Months, err)
	}

	// The manager's dashboard is the manager's alone.
	if code := api.do(t, "GET", "/api/v1/dashboard/manager", adminTok, nil).Code; code != http.StatusForbidden {
		t.Errorf("admin on the manager dashboard: %d, want 403", code)
	}
	rec = api.do(t, "GET", "/api/v1/dashboard/manager", managerTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("manager: %d %s", rec.Code, rec.Body)
	}
	body = rec.Body.String()
	for _, want := range []string{`"lines":[]`, `"spend_by_item":[]`, `"price_changes":[]`, `"item_sets":[]`, `"unpriced":[]`, `"days":90`, `{"size":"44","employees":0}`, `{"size":"66","employees":0}`} {
		if !strings.Contains(body, want) {
			t.Errorf("manager body lacks %s: %s", want, body)
		}
	}

	// So is the employee role's; it covers the signed-in user.
	_, employeeTok := api.userWith(t, role.KeyEmployee)
	for _, tok := range []string{adminTok, managerTok} {
		if code := api.do(t, "GET", "/api/v1/dashboard/employee", tok, nil).Code; code != http.StatusForbidden {
			t.Errorf("other role on the employee dashboard: %d, want 403", code)
		}
	}
	rec = api.do(t, "GET", "/api/v1/dashboard/employee", employeeTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("employee: %d %s", rec.Code, rec.Body)
	}
	body = rec.Body.String()
	for _, want := range []string{`"longest":[]`, `"recently_given":[]`, `"next":[]`, `"list":[]`, `"no_link":0`, `"oldest_days":null`, `"due_soon_days":30`} {
		if !strings.Contains(body, want) {
			t.Errorf("employee body lacks %s: %s", want, body)
		}
	}
}

// Each user sets their own interface language; sign-in and /users/me return it.
func TestPostgresOwnLanguageHTTP(t *testing.T) {
	api, _ := newPostgresAPI(t)
	_, staff := api.userWith(t, role.KeyEmployee)
	rec := api.do(t, "GET", "/api/v1/users/me", staff, nil)
	if decode[map[string]any](t, rec.Body.Bytes())["language"] != "en" {
		t.Errorf("default language: %s", rec.Body)
	}
	rec = api.do(t, "PUT", "/api/v1/users/me/language", staff, map[string]any{"language": "lt"})
	if rec.Code != http.StatusOK || decode[map[string]any](t, rec.Body.Bytes())["language"] != "lt" {
		t.Fatalf("set language = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "GET", "/api/v1/users/me", staff, nil)
	if decode[map[string]any](t, rec.Body.Bytes())["language"] != "lt" {
		t.Errorf("after setting: %s", rec.Body)
	}
	for _, body := range []map[string]any{{"language": "de"}, {"language": "lt", "user_id": "x"}} {
		if rec := api.do(t, "PUT", "/api/v1/users/me/language", staff, body); rec.Code != http.StatusBadRequest {
			t.Errorf("%v = %d, want 400", body, rec.Code)
		}
	}
	rec = api.do(t, "POST", "/api/v1/auth/login", "", map[string]any{"email": "admin@example.com", "password": "password123"})
	if u := decode[map[string]any](t, rec.Body.Bytes())["user"].(map[string]any); u["language"] != "en" {
		t.Errorf("login user = %v", u)
	}
}

// TestPostgresSupplierChatHTTP: an administrator sets the supplier's WhatsApp
// group; every signed-in user reads it in the settings; a bad link is a 400.
func TestPostgresSupplierChatHTTP(t *testing.T) {
	api, pool := newPostgresAPI(t)
	_, staff := api.userWith(t, role.KeyEmployee)
	_, adminTok := api.userWith(t, role.KeyAdmin)
	type chatJSON struct {
		Timezone     string             `json:"timezone"`
		SupplierChat *map[string]string `json:"supplier_chat"`
	}

	rec := api.do(t, "GET", "/api/v1/settings", staff, nil)
	if got := decode[chatJSON](t, rec.Body.Bytes()); rec.Code != http.StatusOK || got.Timezone != "Europe/Vilnius" || got.SupplierChat != nil {
		t.Fatalf("settings before = %d %s", rec.Code, rec.Body)
	}

	body := map[string]string{"name": "Superman Rubai Group", "link": "https://chat.whatsapp.com/AbCdEfGhIjKlMnOpQrStUv?mode=ems_copy_t"}
	if rec := api.do(t, "PUT", "/api/v1/settings/supplier-chat", staff, body); rec.Code != http.StatusForbidden {
		t.Fatalf("staff PUT = %d, want 403", rec.Code)
	}
	if rec := api.do(t, "PUT", "/api/v1/settings/supplier-chat", adminTok, map[string]string{"name": "X", "link": "https://wa.me/370600"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("a person's link = %d %s, want 400", rec.Code, rec.Body)
	}
	if rec := api.do(t, "PUT", "/api/v1/settings/supplier-chat", adminTok, map[string]any{"name": "X", "link": "https://chat.whatsapp.com/AbCdEfGhIjKl", "updated_by_user_id": uuid.NewString()}); rec.Code != http.StatusBadRequest {
		t.Fatalf("an actor in the body = %d, want 400", rec.Code)
	}
	rec = api.do(t, "PUT", "/api/v1/settings/supplier-chat", adminTok, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin PUT = %d %s", rec.Code, rec.Body)
	}

	// Staff read it, the link without what WhatsApp appended when it was copied.
	rec = api.do(t, "GET", "/api/v1/settings", staff, nil)
	got := decode[chatJSON](t, rec.Body.Bytes())
	if got.SupplierChat == nil || (*got.SupplierChat)["name"] != "Superman Rubai Group" || (*got.SupplierChat)["link"] != "https://chat.whatsapp.com/AbCdEfGhIjKlMnOpQrStUv" {
		t.Fatalf("settings after = %s", rec.Body)
	}
	var events int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_events WHERE event = 'settings.supplier_chat_changed'`).Scan(&events); err != nil || events != 1 {
		t.Fatalf("audit events = %d, %v", events, err)
	}

	// Both empty clears it.
	if rec := api.do(t, "PUT", "/api/v1/settings/supplier-chat", adminTok, map[string]string{"name": "", "link": ""}); rec.Code != http.StatusOK {
		t.Fatalf("clear = %d", rec.Code)
	}
	if got := decode[chatJSON](t, api.do(t, "GET", "/api/v1/settings", staff, nil).Body.Bytes()); got.SupplierChat != nil {
		t.Fatalf("cleared settings still have %v", *got.SupplierChat)
	}
}

// TestPostgresSuppliersHTTP: an administrator manages suppliers, a manager
// names one on an item, the Audit log names it, and a deleted one leaves its
// items with none.
func TestPostgresSuppliersHTTP(t *testing.T) {
	api, pool := newPostgresAPI(t)
	_, staff := api.userWith(t, role.KeyEmployee)
	_, manager := api.userWith(t, role.KeyManager)
	_, adminTok := api.userWith(t, role.KeyAdmin)
	type supplierJSON struct {
		ID        string `json:"id"`
		Code      string `json:"code"`
		Name      string `json:"name"`
		Country   string `json:"country"`
		ItemCount int    `json:"item_count"`
	}
	type itemJSON struct {
		ID           string  `json:"id"`
		SupplierID   *string `json:"supplier_id"`
		SupplierName *string `json:"supplier_name"`
	}

	body := map[string]string{"code": "SUP-1", "name": "Darbo rūbai, UAB", "country": "lt", "email": "orders@example.lt"}
	if rec := api.do(t, "POST", "/api/v1/suppliers", manager, body); rec.Code != http.StatusForbidden {
		t.Fatalf("manager POST = %d, want 403", rec.Code)
	}
	if rec := api.do(t, "POST", "/api/v1/suppliers", adminTok, map[string]any{"code": "X", "name": "X", "item_count": 3}); rec.Code != http.StatusBadRequest {
		t.Fatalf("a read-only field in the body = %d, want 400", rec.Code)
	}
	rec := api.do(t, "POST", "/api/v1/suppliers", adminTok, body)
	sup := decode[supplierJSON](t, rec.Body.Bytes())
	if rec.Code != http.StatusCreated || sup.Country != "LT" {
		t.Fatalf("admin POST = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", "/api/v1/suppliers", adminTok, map[string]string{"code": "sup-1", "name": "Other"}); rec.Code != http.StatusConflict {
		t.Fatalf("same code = %d, want 409", rec.Code)
	}

	// A manager names it on an item; everyone reads it with the item.
	rec = api.do(t, "POST", "/api/v1/catalogue", manager, map[string]any{"name": "Boots", "active": true, "supplier_id": uuid.NewString()})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("an unknown supplier = %d %s, want 400", rec.Code, rec.Body)
	}
	rec = api.do(t, "POST", "/api/v1/catalogue", manager, map[string]any{"name": "Boots", "active": true, "supplier_id": sup.ID})
	item := decode[itemJSON](t, rec.Body.Bytes())
	if rec.Code != http.StatusCreated || item.SupplierName == nil || *item.SupplierName != "Darbo rūbai, UAB" {
		t.Fatalf("item with supplier = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "GET", "/api/v1/suppliers", staff, nil)
	if list := decode[[]supplierJSON](t, rec.Body.Bytes()); rec.Code != http.StatusOK || len(list) != 1 || list[0].ItemCount != 1 {
		t.Fatalf("staff list = %d %s", rec.Code, rec.Body)
	}

	// Renamed, the item reads the new name; then deleted, it reads none.
	if rec := api.do(t, "PUT", "/api/v1/suppliers/"+sup.ID, adminTok, map[string]string{"code": "SUP-1", "name": "Darbo rūbai"}); rec.Code != http.StatusOK {
		t.Fatalf("admin PUT = %d %s", rec.Code, rec.Body)
	}
	if got := decode[itemJSON](t, api.do(t, "GET", "/api/v1/catalogue/"+item.ID, staff, nil).Body.Bytes()); got.SupplierName == nil || *got.SupplierName != "Darbo rūbai" {
		t.Fatalf("item after rename = %+v", got)
	}
	if rec := api.do(t, "DELETE", "/api/v1/suppliers/"+sup.ID, manager, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("manager DELETE = %d, want 403", rec.Code)
	}
	if rec := api.do(t, "DELETE", "/api/v1/suppliers/"+sup.ID, adminTok, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("admin DELETE = %d %s", rec.Code, rec.Body)
	}
	if got := decode[itemJSON](t, api.do(t, "GET", "/api/v1/catalogue/"+item.ID, staff, nil).Body.Bytes()); got.SupplierID != nil || got.SupplierName != nil {
		t.Fatalf("item after delete = %+v", got)
	}
	if rec := api.do(t, "GET", "/api/v1/suppliers/"+sup.ID, staff, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("deleted supplier = %d, want 404", rec.Code)
	}

	// The Audit log names the supplier, deleted, under the catalogue.
	var events int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_events WHERE entity_type = 'supplier' AND entity_id = $1`, sup.ID).Scan(&events); err != nil || events != 3 {
		t.Fatalf("supplier events = %d, %v", events, err)
	}
	rec = api.do(t, "GET", "/api/v1/audit-events?area=catalogue&entity_type=supplier&entity_id="+sup.ID, adminTok, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"entity_label":"Darbo rūbai"`) || !strings.Contains(rec.Body.String(), `"entity_deleted":true`) {
		t.Fatalf("audit log = %d %s", rec.Code, rec.Body)
	}
}

// TestPostgresSessionsHTTP: a sign-in is identity's, in its schema, as
// ppe_app writes it (A12-4b): login, the session cookie, a password change
// keeping this sign-in, deactivation ending it and its access token. PPE's
// own tables are left alone.
func TestPostgresSessionsHTTP(t *testing.T) {
	api, pool := newPostgresAPI(t)
	ctx := context.Background()
	u, _ := api.userWith(t, role.KeyEmployee)
	claims, access, c := api.login(t, u.Email, "password123", true)
	if rec := api.do(t, "GET", "/api/v1/auth/sessions", access, nil); rec.Code != http.StatusOK {
		t.Fatalf("sessions with a fresh token = %d %s", rec.Code, rec.Body)
	}
	if api.sessionOf(t, c) != claims.sessionID() {
		t.Fatal("the cookie and the token name other sign-ins")
	}
	var ip, source string
	if err := pool.QueryRow(ctx, `SELECT ip, source FROM identity.auth_events WHERE kind = 'sign_in' AND session_id = $1`, claims.sessionID()).Scan(&ip, &source); err != nil || ip == "" || source != "api" {
		t.Errorf("the sign-in's event: ip %q, source %q, %v", ip, source, err)
	}
	_, _, other := api.login(t, u.Email, "password123", false)
	if rec := api.send(t, "PUT", "/api/v1/users/me/password", browserRequest{token: access, body: map[string]string{"current_password": "password123", "new_password": "password456"}}); rec.Code != http.StatusNoContent {
		t.Fatalf("change password = %d %s", rec.Code, rec.Body)
	}
	if !api.signedIn(t, c) || api.signedIn(t, other) {
		t.Errorf("after a password change: this device %v, the other %v", api.signedIn(t, c), api.signedIn(t, other))
	}
	if _, err := api.svc.users.Update(ctx, u.ID, user.UpdateParams{Email: u.Email, Name: u.Name, RoleIDs: u.RoleIDs, IsActive: false}, api.admin.ID); err != nil {
		t.Fatal(err)
	}
	var live, old int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM identity.sessions WHERE user_id = $1 AND ended_at IS NULL`, u.ID).Scan(&live); err != nil || live != 0 {
		t.Errorf("live sessions after deactivation = %d, %v", live, err)
	}
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM user_sessions) + (SELECT count(*) FROM auth_events)`).Scan(&old); err != nil || old != 0 {
		t.Errorf("PPE's frozen tables hold %d rows, %v", old, err)
	}
	if api.signedIn(t, c) {
		t.Error("a deactivated user's cookie still signs in")
	}
	// The access token issued before is not yet expired, but its sign-in
	// ended: once the live check's window has passed it is refused too.
	at := api.tokens.now()
	api.tokens.now = func() time.Time { return at.Add(liveCheckEvery) }
	if rec := api.do(t, "GET", "/api/v1/auth/sessions", access, nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("access token after deactivation = %d, want 401", rec.Code)
	}
}

// Roles against the real repositories: a role added, its name unique among
// live roles, given to a user whose next token grants it, refused deletion
// while held; the built-in Administrator as the database holds it.
func TestPostgresRolesHTTP(t *testing.T) {
	api, pool := newPostgresAPI(t)
	adminTok := api.signIn(t, api.admin)

	rec := api.do(t, "GET", "/api/v1/roles", adminTok, nil)
	roles := decode[[]role.Role](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || len(roles) != len(role.BuiltinKeys()) || roles[0].ID != role.AdminID || !roles[0].Locked || roles[0].UserCount != 1 {
		t.Fatalf("roles = %d %s", rec.Code, rec.Body)
	}
	// A key from before A11-1 is no permission since A11-5a.
	if rec := api.do(t, "POST", "/api/v1/roles", adminTok, map[string]any{"name": "Storekeeper", "permissions": []string{"catalogue.manage"}}); rec.Code != http.StatusBadRequest {
		t.Errorf("a role with a key from before A11-1 = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "POST", "/api/v1/roles", adminTok, map[string]any{"name": "Storekeeper", "permissions": []string{"catalogue.item.write"}})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	store := decode[role.Role](t, rec.Body.Bytes())
	if rec := api.do(t, "POST", "/api/v1/roles", adminTok, map[string]any{"name": "STOREKEEPER"}); rec.Code != http.StatusConflict {
		t.Errorf("same name = %d", rec.Code)
	}
	rec = api.do(t, "POST", "/api/v1/users", adminTok, map[string]any{"email": "k@example.com", "name": "K", "password": "password123", "role_ids": []uuid.UUID{store.ID, role.EmployeeID}})
	if rec.Code != http.StatusCreated {
		t.Fatalf("add a user = %d %s", rec.Code, rec.Body)
	}
	login := api.do(t, "POST", "/api/v1/auth/login", "", map[string]any{"email": "k@example.com", "password": "password123"})
	claims, err := api.tokens.parse(decode[tokenJSON](t, login.Body.Bytes()).AccessToken)
	want := role.Strings([]role.Permission{role.DataExport, role.EmployeeProfilesRead, role.EmployeeProfilesManage, role.EmployeeSizesRead, role.EmployeeSizesManage, role.CatalogueManage, role.ItemSetsRead, role.SIMCardsRead, role.DashboardEmployee})
	if err != nil || !slices.Equal(claims.Perms, want) {
		t.Errorf("k's token perms %v, %v", claims.Perms, err)
	}
	if rec := api.do(t, "DELETE", "/api/v1/roles/"+store.ID.String(), adminTok, nil); rec.Code != http.StatusConflict {
		t.Errorf("delete a held role = %d", rec.Code)
	}
	var events int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_events WHERE entity_type = 'access.role' AND entity_id = $1 AND event = $2`, store.ID, role.EventAccessRoleCreated).Scan(&events); err != nil || events != 1 {
		t.Errorf("role events = %d, %v", events, err)
	}
}

func TestPostgresReady(t *testing.T) {
	_, pool := newPostgresAPI(t)
	ctx := context.Background()
	if err := (dbReadiness{pool: pool, want: db.Migrations()}).Ready(ctx); err != nil {
		t.Fatalf("migrated test database: %v", err)
	}
	ahead := dbReadiness{pool: pool, want: append(db.Migrations(), "9999_not_yet.up.sql")}
	if err := ahead.Ready(ctx); !errors.Is(err, errMigrationsPending) || !strings.Contains(err.Error(), "9999_not_yet") {
		t.Fatalf("a build ahead of the database: %v, want migrations pending naming the file", err)
	}
}

// TestPostgresAuditLogHTTP: changes made through the API are on the Audit log
// with who, where and in which request and sign-in; History shows one
// record's changes to whoever may open it, and the log only to audit.read.
func TestPostgresAuditLogHTTP(t *testing.T) {
	api, pool := newPostgresAPI(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `SET LOCAL ppe.allow_truncate = on; TRUNCATE audit_events`); err != nil {
		t.Fatal(err)
	}
	staffUser, staff := api.userWith(t, role.KeyEmployee)
	_, mgr := api.userWith(t, role.KeyManager)
	_, admin := api.userWith(t, role.KeyAdmin)

	// The staff app creates an employee and renames them; the request's ID is
	// returned and recorded.
	fromApp := func(method, path, token, app string, body any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(b))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set(appHeader, app)
		rec := httptest.NewRecorder()
		api.handler.ServeHTTP(rec, req)
		return rec
	}
	rec := fromApp("POST", "/api/v1/employees", staff, "workwear", map[string]any{"first_name": "Ona", "last_name": "Jonaitė"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	id := decode[map[string]any](t, rec.Body.Bytes())["id"].(string)
	rec = fromApp("PUT", "/api/v1/employees/"+id, staff, "workwear", map[string]any{"first_name": "Ona", "last_name": "Petraitė", "notes": "left-handed"})
	renameRequest := rec.Header().Get("X-Request-ID")
	if rec.Code != http.StatusOK || renameRequest == "" {
		t.Fatalf("rename = %d, request id %q", rec.Code, renameRequest)
	}

	// Only audit.read opens the log.
	for who, tok := range map[string]string{"employee": staff, "manager": mgr} {
		if rec := api.do(t, "GET", "/api/v1/audit-events", tok, nil); rec.Code != http.StatusForbidden {
			t.Errorf("%s reads the log: %d", who, rec.Code)
		}
	}
	rec = api.do(t, "GET", "/api/v1/audit-events?area=employees", admin, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("log = %d %s", rec.Code, rec.Body)
	}
	page := decode[struct {
		Events []map[string]any `json:"events"`
		Next   *string          `json:"next"`
	}](t, rec.Body.Bytes())
	if len(page.Events) != 2 || page.Next != nil {
		t.Fatalf("employee events = %v", page.Events)
	}
	renamed := page.Events[0]
	want := map[string]any{
		"event": "employee.updated", "area": "employees", "entity_type": "employee", "entity_id": id,
		"entity_label": "Ona Petraitė", "entity_deleted": false, "actor_id": staffUser.ID.String(), "actor_name": "U",
		"source": "workwear", "request_id": renameRequest,
	}
	for k, v := range want {
		if renamed[k] != v {
			t.Errorf("%s = %v, want %v", k, renamed[k], v)
		}
	}
	if renamed["session_id"] == nil {
		t.Error("the sign-in the change was made in is not recorded")
	}
	if after := renamed["after"].(map[string]any); after["last_name"] != "Petraitė" || after["notes_changed"] != true || after["notes"] != nil {
		t.Errorf("after = %v", after)
	}

	// One event at its own address.
	rec = api.do(t, "GET", "/api/v1/audit-events/"+renamed["id"].(string), admin, nil)
	if got := decode[map[string]any](t, rec.Body.Bytes()); rec.Code != http.StatusOK || got["request_id"] != renameRequest {
		t.Errorf("one event = %d %v", rec.Code, got)
	}
	if rec := api.do(t, "GET", "/api/v1/audit-events/"+uuid.NewString(), admin, nil); rec.Code != http.StatusNotFound {
		t.Errorf("no such event = %d", rec.Code)
	}

	// Filters combine; paging continues where the last page ended.
	rec = api.do(t, "GET", "/api/v1/audit-events?event=employee.created&actor="+staffUser.ID.String(), admin, nil)
	if got := decode[struct{ Events []map[string]any }](t, rec.Body.Bytes()).Events; len(got) != 1 || got[0]["event"] != "employee.created" {
		t.Errorf("created by staff = %v", got)
	}
	rec = api.do(t, "GET", "/api/v1/audit-events?page_size=1", admin, nil)
	first := decode[struct {
		Events []map[string]any
		Next   *string
	}](t, rec.Body.Bytes())
	if len(first.Events) != 1 || first.Next == nil {
		t.Fatalf("first page = %+v", first)
	}
	rec = api.do(t, "GET", "/api/v1/audit-events?page_size=1&after="+*first.Next, admin, nil)
	second := decode[struct{ Events []map[string]any }](t, rec.Body.Bytes()).Events
	if len(second) != 1 || second[0]["id"] == first.Events[0]["id"] {
		t.Errorf("second page = %v", second)
	}

	// History: anyone who may open the employee; 404 for no such employee.
	rec = api.do(t, "GET", "/api/v1/audit-events/employees/"+id, staff, nil)
	if got := decode[[]map[string]any](t, rec.Body.Bytes()); rec.Code != http.StatusOK || len(got) != 2 {
		t.Errorf("history = %d %v", rec.Code, got)
	}
	if rec := api.do(t, "GET", "/api/v1/audit-events/employees/"+uuid.NewString(), staff, nil); rec.Code != http.StatusNotFound {
		t.Errorf("history of no one = %d", rec.Code)
	}
	if rec := api.do(t, "GET", "/api/v1/audit-events/users/"+staffUser.ID.String(), staff, nil); rec.Code != http.StatusForbidden {
		t.Errorf("an employee reads a user's history: %d", rec.Code)
	}
	rec = api.do(t, "GET", "/api/v1/audit-events/users/"+staffUser.ID.String(), mgr, nil)
	if got := decode[[]map[string]any](t, rec.Body.Bytes()); rec.Code != http.StatusOK || len(got) != 1 || got[0]["event"] != "user.created" {
		t.Errorf("user history = %d %v", rec.Code, got)
	}

	// A deleted employee keeps their changes on the log, named and marked deleted.
	if rec := api.do(t, "DELETE", "/api/v1/employees/"+id, mgr, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d", rec.Code)
	}
	rec = api.do(t, "GET", "/api/v1/audit-events?entity_type=employee&entity_id="+id, admin, nil)
	got := decode[struct{ Events []map[string]any }](t, rec.Body.Bytes()).Events
	if len(got) != 3 || got[0]["event"] != "employee.deleted" || got[0]["entity_deleted"] != true || got[0]["entity_label"] != "Ona Petraitė" {
		t.Errorf("after delete = %v", got)
	}
	// Without the app's header the change is from the API.
	if got[0]["source"] != "api" {
		t.Errorf("source = %v, want api", got[0]["source"])
	}
}

// TestPostgresSecurityHTTP: sign-ins through the API are on the Security
// screen with the address they came from; the access review shows each user's
// last sign-in, and Mark as reviewed is on the Audit log. Only security.read
// opens any of it.
func TestPostgresSecurityHTTP(t *testing.T) {
	api, _ := newPostgresAPI(t)
	emp, staff := api.userWith(t, role.KeyEmployee)
	_, admin := api.userWith(t, role.KeyAdmin)

	login := func(email, password string) int {
		b, _ := json.Marshal(map[string]string{"email": email, "password": password})
		req := httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewReader(b))
		req.Header.Set("Origin", appOrigin)
		req.Header.Set("User-Agent", "Firefox")
		req.Header.Set(appHeader, "workwear")
		rec := httptest.NewRecorder()
		api.handler.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := login(emp.Email, "wrong-password"); code != http.StatusUnauthorized {
		t.Fatalf("wrong password = %d", code)
	}
	if code := login(emp.Email, "password123"); code != http.StatusOK {
		t.Fatalf("sign-in = %d", code)
	}

	for _, path := range []string{"/api/v1/security/events", "/api/v1/security/sessions", "/api/v1/security/access-review"} {
		if rec := api.do(t, "GET", path, staff, nil); rec.Code != http.StatusForbidden {
			t.Errorf("an employee reads %s: %d", path, rec.Code)
		}
	}
	rec := api.do(t, "GET", "/api/v1/security/events?user="+emp.ID.String(), admin, nil)
	page := decode[struct {
		Events []map[string]any `json:"events"`
	}](t, rec.Body.Bytes())
	// Newest first: the sign-in and the failure (the test's own sign-in is
	// written straight into identity's sessions, without an event).
	if rec.Code != http.StatusOK || len(page.Events) != 2 {
		t.Fatalf("events = %d %s", rec.Code, rec.Body)
	}
	signIn, failed := page.Events[0], page.Events[1]
	if signIn["kind"] != "sign_in" || signIn["user_agent"] != "Firefox" || signIn["source"] != "workwear" || signIn["ip"] == nil || signIn["session_id"] == nil {
		t.Errorf("sign-in = %v", signIn)
	}
	if failed["kind"] != "sign_in_failed" || failed["reason"] != "bad_password" || failed["user_email"] != emp.Email {
		t.Errorf("failure = %v", failed)
	}

	rec = api.do(t, "GET", "/api/v1/security/sessions", admin, nil)
	if sessions := decode[[]map[string]any](t, rec.Body.Bytes()); rec.Code != http.StatusOK || len(sessions) < 3 {
		t.Errorf("sessions = %d %s", rec.Code, rec.Body)
	}

	rec = api.do(t, "POST", "/api/v1/security/access-review", admin, nil)
	review := decode[security.Review](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || review.LastReview == nil {
		t.Fatalf("mark reviewed = %d %s", rec.Code, rec.Body)
	}
	for _, u := range review.Users {
		if u.ID == emp.ID && u.LastSignInAt == nil {
			t.Error("the employee's sign-in is not on the review")
		}
		// role_permissions holds the keys before A11-1 too; the review lists
		// each permission once, by its key now.
		for _, k := range u.Permissions {
			if ps := role.Known([]string{k}); len(ps) != 1 || string(ps[0]) != k {
				t.Errorf("%s's review lists %s", u.Email, k)
			}
		}
		if u.ID == emp.ID && len(u.Permissions) == 0 {
			t.Error("the employee's review lists no permissions")
		}
	}
	rec = api.do(t, "GET", "/api/v1/audit-events?area=security", admin, nil)
	if !strings.Contains(rec.Body.String(), `"event":"access_review.completed"`) {
		t.Errorf("audit log = %s", rec.Body)
	}
}

// TestPostgresSystemHTTP: System reads the real database's figures, and the
// error list holds a failed request with its reference.
func TestPostgresSystemHTTP(t *testing.T) {
	api, pool := newPostgresAPI(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `SET LOCAL ppe.allow_truncate = on; TRUNCATE error_events`); err != nil {
		t.Fatal(err)
	}
	_, admin := api.userWith(t, role.KeyAdmin)
	_, staff := api.userWith(t, role.KeyEmployee)
	if rec := api.do(t, "GET", "/api/v1/system/status", staff, nil); rec.Code != http.StatusForbidden {
		t.Errorf("the employee role reads System: %d", rec.Code)
	}
	rec := api.do(t, "GET", "/api/v1/system/status", admin, nil)
	var st SystemStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil || rec.Code != 200 || st.Database.User != "ppe_app" || st.Database.OwnerRights || st.Database.Version == "" ||
		st.Database.Bytes <= 0 || st.Database.LatestMigration == nil || len(st.Database.Tables) == 0 || st.Pool == nil {
		t.Fatalf("status = %d %s", rec.Code, rec.Body)
	}

	if rec := api.do(t, "POST", "/api/v1/client-errors", staff, map[string]string{"message": "TypeError: boom", "path": "/orders"}); rec.Code != 204 {
		t.Fatalf("report = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "GET", "/api/v1/system/errors", admin, nil)
	page := decode[system.ErrorPage](t, rec.Body.Bytes())
	if rec.Code != 200 || len(page.Errors) != 1 || page.Errors[0].Kind != system.KindClient || page.Errors[0].LastUserName == nil {
		t.Fatalf("errors = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "GET", "/api/v1/system/errors/"+page.Errors[0].ID.String(), admin, nil); rec.Code != 200 {
		t.Errorf("one error = %d", rec.Code)
	}
	rec = api.do(t, "GET", "/api/v1/overview", admin, nil)
	var o Overview
	if err := json.Unmarshal(rec.Body.Bytes(), &o); err != nil || o.Requests == nil || o.Requests.NewErrorKinds != 1 || o.Requests.DatabaseBytes <= 0 {
		t.Errorf("overview = %d %s", rec.Code, rec.Body)
	}
}

// TestPostgresAPIRoleIsLeastPrivileged: the role the API connects as
// (migration 0026) writes the business tables, but cannot change or delete
// the trails, truncate, alter the schema or write the migrations' record; it
// purges only through the owner's functions. The owner cannot truncate a
// trail by mistake either.
func TestPostgresAPIRoleIsLeastPrivileged(t *testing.T) {
	_, owner := newPostgresAPI(t)
	app := dbtest.AppPool(t, owner, dbtest.DSN(t))
	ctx := context.Background()
	var who string
	if err := app.QueryRow(ctx, `SELECT current_user`).Scan(&who); err != nil || who != "ppe_app" {
		t.Fatalf("connected as %q, %v", who, err)
	}
	denied := func(sql string) {
		t.Helper()
		_, err := app.Exec(ctx, sql)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Errorf("%s: %v, want permission denied", sql, err)
		}
	}
	for _, sql := range []string{
		`UPDATE audit_events SET event = event`,
		`DELETE FROM audit_events`,
		`DELETE FROM auth_events`,
		// PPE's own sign-ins and log are frozen since A12-4b; identity's log is
		// only inserted, and purged by its owner's function.
		`INSERT INTO auth_events (id, occurred_at, kind) VALUES (gen_random_uuid(), now(), 'sign_in')`,
		`UPDATE user_sessions SET ip = ip`,
		`DELETE FROM user_sessions`,
		`UPDATE identity.auth_events SET ip = ip`,
		`DELETE FROM identity.auth_events`,
		`TRUNCATE identity.users CASCADE`,
		`UPDATE order_lines SET quantity = quantity`,
		`DELETE FROM audit_seals`,
		`DELETE FROM audit_seal_stamps`,
		`UPDATE audit_seal_stamps SET tsa = tsa`,
		`TRUNCATE users CASCADE`,
		`TRUNCATE app_settings`,
		`INSERT INTO schema_migrations (filename) VALUES ('9999_x.up.sql')`,
		`DELETE FROM dbbackup_runs`,
		`DELETE FROM asset_assignments`,
		`UPDATE asset_numbers SET number = number`,
		`DELETE FROM asset_numbers`,
		`UPDATE asset_signed_copies SET file_name = file_name`,
		`DELETE FROM asset_signed_copies`,
		`INSERT INTO asset_signed_copies SELECT * FROM asset_signed_copies WHERE false`,
		`DELETE FROM catalogue_pictures`,
		`UPDATE vault.versions SET note = note`,
		`DELETE FROM vault.versions`,
		`UPDATE vault.files SET file_name = file_name`,
		`DELETE FROM vault.files`,
		// Data keys are rewritten only through the owner's rewrap functions (0069).
		`UPDATE personnel.subject_keys SET sealed_key = sealed_key`,
		`UPDATE personnel.scans SET sealed_key = sealed_key`,
		`UPDATE vault.document_keys SET sealed_key = sealed_key`,
		`INSERT INTO catalogue_pictures (icon, id, size_group) VALUES ('boot', gen_random_uuid(), 'NONE')`,
		`DROP TRIGGER audit_events_no_update_delete ON audit_events`,
		`ALTER TABLE users ADD COLUMN x int`,
		`CREATE TABLE x (id int)`,
	} {
		denied(sql)
	}
	// What it does need.
	for _, sql := range []string{
		`UPDATE app_settings SET supplier_chat_link = supplier_chat_link`,
		`SELECT purge_auth_events(now() - interval '31 days')`,
		`SELECT identity.purge_auth_events(now() - interval '31 days')`,
		`UPDATE identity.users SET name = name`,
		`UPDATE identity.sessions SET ip = ip`,
		`DELETE FROM identity.recovery_codes WHERE false`,
		`SELECT purge_audit_events(now() - interval '366 days')`,
		`SELECT count(*) FROM pg_stat_activity WHERE state IS NOT NULL`,
		`UPDATE vault.documents SET title = title`,
		`DELETE FROM vault.links WHERE false`,
	} {
		if _, err := app.Exec(ctx, sql); err != nil {
			t.Errorf("%s: %v", sql, err)
		}
	}
	if _, err := app.Exec(ctx, `SELECT purge_audit_events(now() - interval '30 days')`); err == nil {
		t.Error("the purge deleted events younger than a year")
	}
	if _, err := owner.Exec(ctx, `TRUNCATE audit_events`); err == nil || !strings.Contains(err.Error(), "may not be truncated") {
		t.Errorf("the owner truncated the trail: %v", err)
	}
}

// TestPostgresAuditExportHTTP: an export is a file of the chosen days, needs
// audit.export, and is itself on the Audit log; Verify checks the seals.
func TestPostgresAuditExportHTTP(t *testing.T) {
	api, _ := newPostgresAPI(t)
	_, admin := api.userWith(t, role.KeyAdmin)
	_, mgr := api.userWith(t, role.KeyManager)
	if rec := api.do(t, "POST", "/api/v1/employees", admin, map[string]any{"first_name": "=cmd|calc", "last_name": "Ona"}); rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	today := time.Now().Format("2006-01-02")

	if rec := api.do(t, "GET", "/api/v1/audit-events/export?format=csv&from="+today+"&to="+today, mgr, nil); rec.Code != http.StatusForbidden {
		t.Errorf("a manager exports: %d", rec.Code)
	}
	for _, q := range []string{"format=csv", "format=xlsx&from=" + today + "&to=" + today, "format=csv&from=2024-01-01&to=" + today, "format=csv&colour=red"} {
		if rec := api.do(t, "GET", "/api/v1/audit-events/export?"+q, admin, nil); rec.Code != http.StatusBadRequest || rec.Header().Get("Content-Disposition") != "" {
			t.Errorf("%s = %d %s", q, rec.Code, rec.Header())
		}
	}
	rec := api.do(t, "GET", "/api/v1/audit-events/export?format=csv&area=employees&from="+today+"&to="+today, admin, nil)
	body := rec.Body.String()
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/csv") ||
		rec.Header().Get("Content-Disposition") != `attachment; filename="audit-log-`+today+`-`+today+`.csv"` ||
		!strings.HasPrefix(body, "occurred_at,event,") || !strings.Contains(body, "employee.created") || !strings.Contains(body, "'=cmd|calc Ona") {
		t.Fatalf("export = %d %v\n%s", rec.Code, rec.Header(), body)
	}
	rec = api.do(t, "GET", "/api/v1/audit-events?event=audit.exported", admin, nil)
	if !strings.Contains(rec.Body.String(), `"format":"csv"`) || !strings.Contains(rec.Body.String(), `"area":"employees"`) {
		t.Errorf("the export is not on the log: %s", rec.Body)
	}

	rec = api.do(t, "POST", "/api/v1/audit-events/verify", admin, nil)
	v := decode[audit.Verification](t, rec.Body.Bytes())
	if rec.Code != 200 || !v.OK || v.Unsealed < 2 {
		t.Errorf("verify = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "GET", "/api/v1/audit-events/integrity", admin, nil)
	in := decode[Integrity](t, rec.Body.Bytes())
	if rec.Code != 200 || in.Verification == nil || !in.Verification.OK || in.Purges == nil {
		t.Errorf("integrity = %d %s", rec.Code, rec.Body)
	}
}

// Scan SIMs over HTTP: the batch checked, then added; a card says whether it
// has PIN and PUK; Show PIN and PUK for whoever sees SIM cards, however long
// ago they signed in (WARE-37), never cached, recorded without the codes.
func TestPostgresScanSIMsHTTP(t *testing.T) {
	api, pool := newPostgresAPI(t)
	_, mgr := api.userWith(t, role.KeyManager)
	_, admin := api.userWith(t, role.KeyAdmin)
	const a, b = "8937099000000000015", "8937099000000000023"
	body := map[string]any{"provider": "Bitė", "plan": "Business", "non_return_value_cents": 5000,
		"cards": []map[string]string{{"sim_no": a, "pin": "0306", "puk": "93691381"}, {"sim_no": b}, {"sim_no": b + "F"}}}
	rec := api.do(t, "POST", "/api/v1/assets/sim-cards/batch/check", mgr, body)
	problems := decode[map[string][]map[string]any](t, rec.Body.Bytes())["problems"]
	if rec.Code != http.StatusOK || len(problems) != 1 || problems[0]["index"] != float64(2) || problems[0]["code"] != "duplicate" || problems[0]["other"] != float64(1) {
		t.Fatalf("check = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "POST", "/api/v1/assets/sim-cards/batch", mgr, body)
	if rec.Code != http.StatusConflict || decode[map[string]any](t, rec.Body.Bytes())["index"] != float64(2) {
		t.Errorf("add with a duplicate = %d %s", rec.Code, rec.Body)
	}
	body["cards"] = body["cards"].([]map[string]string)[:2]
	rec = api.do(t, "POST", "/api/v1/assets/sim-cards/batch", mgr, body)
	sims := decode[map[string][]map[string]string](t, rec.Body.Bytes())["sims"]
	if rec.Code != http.StatusCreated || len(sims) != 2 || sims[0]["inventory_no"] != "SIM-000001" || sims[1]["sim_no"] != b {
		t.Fatalf("add = %d %s", rec.Code, rec.Body)
	}
	id := sims[0]["id"]
	rec = api.do(t, "POST", "/api/v1/assets/sim-cards/batch/check", mgr, map[string]any{"provider": "Bitė", "cards": []map[string]string{{"sim_no": a + "F"}}})
	if problems := decode[map[string][]map[string]any](t, rec.Body.Bytes())["problems"]; len(problems) != 1 || problems[0]["code"] != "registered" || problems[0]["existing_id"] != id {
		t.Errorf("check against the register = %s", rec.Body)
	}
	if rec := api.do(t, "GET", "/api/v1/assets/"+id, mgr, nil); strings.Contains(rec.Body.String(), "93691381") ||
		!strings.Contains(rec.Body.String(), `"has_sim_codes":true`) {
		t.Errorf("the asset answer holds the PUK or no has_sim_codes: %s", rec.Body)
	}
	if rec := api.do(t, "GET", "/api/v1/assets/"+sims[1]["id"], mgr, nil); !strings.Contains(rec.Body.String(), `"has_sim_codes":false`) {
		t.Errorf("a card without codes: %s", rec.Body)
	}

	if rec := api.do(t, "POST", "/api/v1/assets/"+id+"/sim-codes/show", mgr, nil); rec.Code != http.StatusOK {
		t.Errorf("a manager's Show = %d", rec.Code)
	}
	_, staff := api.userWith(t, role.KeyEmployee)
	if rec := api.do(t, "POST", "/api/v1/assets/"+id+"/sim-codes/show", staff, nil); rec.Code != http.StatusOK {
		t.Errorf("the Employee role's Show = %d", rec.Code)
	}
	rec = api.do(t, "POST", "/api/v1/assets/"+id+"/sim-codes/show", admin, nil)
	if c := decode[map[string]string](t, rec.Body.Bytes()); rec.Code != http.StatusOK || c["pin"] != "0306" || c["puk"] != "93691381" ||
		rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Show = %d %s %v", rec.Code, rec.Body, rec.Header())
	}
	claims, err := api.tokens.parse(admin)
	if err != nil {
		t.Fatal(err)
	}
	claims.AuthTime = jwt.NewNumericDate(time.Now().Add(-13 * time.Hour))
	stale := signClaims(t, jwt.SigningMethodHS256, []byte(testSecret), claims)
	if rec := api.do(t, "POST", "/api/v1/assets/"+id+"/sim-codes/show", stale, nil); rec.Code != http.StatusOK {
		t.Errorf("Show with a sign-in 13 hours old = %d %s", rec.Code, rec.Body)
	}
	other := sims[1]["id"]
	if rec := api.do(t, "POST", "/api/v1/assets/"+other+"/sim-codes/show", admin, nil); rec.Code != http.StatusNotFound {
		t.Errorf("Show without codes = %d", rec.Code)
	}
	if rec := api.do(t, "PUT", "/api/v1/assets/"+other+"/sim-codes", mgr, map[string]string{"pin": "8134", "puk": "906517"}); rec.Code != http.StatusBadRequest ||
		strings.Contains(rec.Body.String(), "906517") {
		t.Errorf("a short PUK = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "PUT", "/api/v1/assets/"+other+"/sim-codes", mgr, map[string]string{"pin": "8134", "puk": "90651799"}); rec.Code != http.StatusNoContent {
		t.Errorf("Set = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "DELETE", "/api/v1/assets/"+other+"/sim-codes", mgr, nil); rec.Code != http.StatusNoContent {
		t.Errorf("Clear = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "DELETE", "/api/v1/assets/"+other+"/sim-codes", mgr, nil); rec.Code != http.StatusNotFound {
		t.Errorf("Clear twice = %d %s", rec.Code, rec.Body)
	}

	rec = api.do(t, "GET", "/api/v1/audit-events/assets/"+id, mgr, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "asset.sim_codes_shown") ||
		strings.Contains(rec.Body.String(), "0306") || strings.Contains(rec.Body.String(), "93691381") {
		t.Errorf("the card's changes = %d %s", rec.Code, rec.Body)
	}
	var plain int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM asset_sim_codes
		WHERE position('93691381'::bytea in sealed) > 0`).Scan(&plain); err != nil || plain != 0 {
		t.Errorf("rows holding the PUK in plain: %d, %v", plain, err)
	}
}

// TestPostgresLauncherHTTP: a tile registered on Manage apps is seen by its
// audience only (testing ones by testers), pins and feedback are the user's,
// and requests from a registered app are recorded under its slug.
func TestPostgresLauncherHTTP(t *testing.T) {
	api, owner := newPostgresAPI(t)
	ctx := context.Background()
	_, admin := api.userWith(t, role.KeyAdmin)
	_, manager := api.userWith(t, role.KeyManager)
	_, tester := api.userWith(t, role.KeyManager, role.KeyTesters)
	_, staff := api.userWith(t, role.KeyEmployee)

	slugsOf := func(tok string) []string {
		t.Helper()
		rec := api.do(t, "GET", "/api/v1/launcher", tok, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("launcher = %d %s", rec.Code, rec.Body)
		}
		var l struct {
			Apps []struct {
				Slug string `json:"slug"`
			} `json:"apps"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &l)
		out := []string{}
		for _, a := range l.Apps {
			out = append(out, a.Slug)
		}
		return out
	}
	if got := slugsOf(staff); slices.Contains(got, "admin") || slices.Contains(got, "sim-scan") || !slices.Contains(got, "workwear") {
		t.Errorf("the employee role sees %v", got)
	}

	poc := map[string]any{"slug": "size-helper", "kind": "app", "group": "workwear", "icon": "flask", "color": "#a33a7c",
		"href": "https://size.example.org/", "tier": "linked", "stage": "poc",
		"names":  map[string]string{"en": "Size Helper", "lt": "Dydžių pagalbininkas", "ru": "Помощник по размерам"},
		"any_of": []string{"assets.manage"}}
	// An audience by a key from before A11-1, as an Administration tab from
	// before A11-4 would send it, is refused since A11-5a, never stored.
	if rec := api.do(t, "POST", "/api/v1/apps", admin, poc); rec.Code != http.StatusBadRequest {
		t.Errorf("register by a key from before A11-1 = %d %s", rec.Code, rec.Body)
	}
	poc["any_of"] = []string{"asset.equipment.write"}
	if rec := api.do(t, "POST", "/api/v1/apps", manager, poc); rec.Code != http.StatusForbidden {
		t.Errorf("register without apps.manage = %d", rec.Code)
	}
	if rec := api.do(t, "POST", "/api/v1/apps", admin, poc); rec.Code != http.StatusCreated {
		t.Fatalf("register = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", "/api/v1/apps", admin, poc); rec.Code != http.StatusConflict {
		t.Errorf("register again = %d", rec.Code)
	}
	// A POC: testers with assets.manage only.
	if slices.Contains(slugsOf(manager), "size-helper") || !slices.Contains(slugsOf(tester), "size-helper") {
		t.Errorf("manager %v, tester %v", slugsOf(manager), slugsOf(tester))
	}
	poc["stage"] = "pilot"
	delete(poc, "slug")
	delete(poc, "kind")
	if rec := api.do(t, "PUT", "/api/v1/apps/size-helper", admin, poc); rec.Code != http.StatusOK {
		t.Fatalf("update = %d %s", rec.Code, rec.Body)
	}
	if !slices.Contains(slugsOf(manager), "size-helper") || slices.Contains(slugsOf(staff), "size-helper") {
		t.Errorf("a pilot is seen by its audience: manager %v, employee %v", slugsOf(manager), slugsOf(staff))
	}
	if rec := api.do(t, "POST", "/api/v1/apps/size-helper/move", admin, map[string]any{"before": "workwear"}); rec.Code != http.StatusOK || slugsOf(manager)[0] != "size-helper" {
		t.Errorf("move = %d, order %v", rec.Code, slugsOf(manager))
	}

	// Pins and feedback, on tiles the user sees.
	if rec := api.do(t, "PUT", "/api/v1/launcher/pins", manager, map[string]any{"slugs": []string{"size-helper", "orders"}}); rec.Code != http.StatusOK {
		t.Fatalf("pins = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "PUT", "/api/v1/launcher/pins", staff, map[string]any{"slugs": []string{"size-helper"}}); rec.Code != http.StatusBadRequest {
		t.Errorf("pinning a tile not seen = %d", rec.Code)
	}
	if rec := api.do(t, "GET", "/api/v1/launcher", manager, nil); !strings.Contains(rec.Body.String(), `"pins":["size-helper","orders"]`) || !strings.Contains(rec.Body.String(), `"preview":false`) {
		t.Errorf("launcher = %s", rec.Body)
	}
	fb := map[string]any{"app": "size-helper", "rating": "confusing", "text": "Which size is mine?", "device": "phone", "language": "lt"}
	if rec := api.do(t, "POST", "/api/v1/launcher/feedback", manager, fb); rec.Code != http.StatusCreated {
		t.Fatalf("feedback = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", "/api/v1/launcher/feedback", staff, fb); rec.Code != http.StatusNotFound {
		t.Errorf("feedback on an app not seen = %d", rec.Code)
	}
	if rec := api.do(t, "GET", "/api/v1/apps/size-helper/feedback", admin, nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Which size is mine?") {
		t.Errorf("feedback list = %d %s", rec.Code, rec.Body)
	}

	// A change sent from Scan SIMs is recorded under its slug; an unknown app is "api".
	sent := func(app string) {
		b, _ := json.Marshal(poc)
		req := httptest.NewRequest("PUT", "/api/v1/apps/size-helper", bytes.NewReader(b))
		req.Header.Set("Authorization", "Bearer "+admin)
		req.Header.Set(appHeader, app)
		rec := httptest.NewRecorder()
		api.handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("update from %s = %d %s", app, rec.Code, rec.Body)
		}
	}
	poc["names"] = map[string]string{"en": "Size Helper 2", "lt": "Dydžių pagalbininkas", "ru": "Помощник по размерам"}
	sent("sim-scan")
	poc["names"] = map[string]string{"en": "Size Helper 3", "lt": "Dydžių pagalbininkas", "ru": "Помощник по размерам"}
	sent("not-an-app")
	rows, err := owner.Query(ctx, `SELECT source FROM audit_events WHERE event = 'app.changed' ORDER BY occurred_at, id`)
	if err != nil {
		t.Fatal(err)
	}
	sources, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || !slices.Equal(sources, []string{"api", "sim-scan", "api"}) {
		t.Errorf("app.changed sources = %v, %v", sources, err)
	}
	var used int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM user_activity WHERE app = 'sim-scan'`).Scan(&used); err != nil || used != 1 {
		t.Errorf("Usage under sim-scan = %d, %v", used, err)
	}
}

// buildTar is a published build as publish-app reads it: name → content.
func buildTar(t *testing.T, files map[string]string) *bytes.Buffer {
	t.Helper()
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return &b
}

func TestPostgresPublishedAppsHTTP(t *testing.T) {
	api, _ := newPostgresAPI(t)
	ctx := context.Background()
	_, admin := api.userWith(t, role.KeyAdmin)
	_, manager := api.userWith(t, role.KeyManager)
	_, tester := api.userWith(t, role.KeyManager, role.KeyTesters)
	cfg := testConfig()
	cfg.AppsDir = t.TempDir()
	handler := routes(cfg, api.svc, api.tokens, testLogger)
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		return rec
	}

	scanSIMs := map[string]string{
		"index.html":      `<html><head><script type="module" crossorigin src="./assets/index.js"></script><link rel="stylesheet" href="./assets/index.css"></head><body></body></html>`,
		"ppe-app.json":    `{"slug":"sim-scan","capabilities":["wasm","workers","camera"]}`,
		"assets/index.js": "console.log(1)",
	}
	publish := func(slug, version, channel string, files map[string]string) (string, error) {
		c := cfg
		c.PublishApp, c.PublishVersion, c.PublishChannel, c.PublishCommit = slug, version, channel, "abc1234"
		var out bytes.Buffer
		err := publishApp(ctx, api.svc, c, buildTar(t, files), &out)
		return out.String(), err
	}
	if out, err := publish("sim-scan", "2027.11.04-aaa", "preview", scanSIMs); err != nil || !strings.Contains(out, "sim-scan 2027.11.04-aaa published (device), preview points at it") {
		t.Fatalf("publish = %q, %v", out, err)
	}
	if _, err := os.Stat(cfg.AppsDir + "/device/sim-scan/2027.11.04-aaa/assets/index.js"); err != nil {
		t.Errorf("the files: %v", err)
	}
	if out, err := publish("sim-scan", "2027.11.04-aaa", "beta", scanSIMs); err != nil || !strings.Contains(out, "already published") {
		t.Errorf("publish again = %q, %v", out, err)
	}
	// The published volume is not backed up: after a restore its folders may be
	// gone while the database still names the versions. Publishing again puts
	// the files back, also over a folder without index.html (a publish killed
	// while moving it).
	if err := os.RemoveAll(cfg.AppsDir + "/device/sim-scan/2027.11.04-aaa"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfg.AppsDir+"/device/sim-scan/2027.11.04-aaa/assets", 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := publish("sim-scan", "2027.11.04-aaa", "beta", scanSIMs); err != nil || !strings.Contains(out, "published again: its files were missing") {
		t.Errorf("publish after the files were lost = %q, %v", out, err)
	}
	if _, err := os.Stat(cfg.AppsDir + "/device/sim-scan/2027.11.04-aaa/assets/index.js"); err != nil {
		t.Errorf("the files put back: %v", err)
	}
	if _, err := publish("sim-scan", "2027.11.04-aaa", "", map[string]string{"index.html": "<head></head>", "ppe-app.json": `{"slug":"sim-scan"}`}); err == nil {
		t.Error("a recorded version was published again with another profile")
	}
	evil := map[string]string{"../evil.js": "x", "index.html": "<head></head>", "ppe-app.json": `{"slug":"sim-scan"}`}
	if _, err := publish("sim-scan", "2027.11.05-bad", "", evil); err == nil {
		t.Error("a build writing outside its folder was published")
	}
	if _, err := publish("sim-scan", "2027.11.05-cap", "", map[string]string{"index.html": "<head></head>", "ppe-app.json": `{"slug":"sim-scan","capabilities":["usb"]}`}); err == nil {
		t.Error("an unknown capability was published")
	}
	if _, err := publish("sim-scan", "2027.11.05-nohead", "", map[string]string{"index.html": "<html><body></body></html>", "ppe-app.json": `{"slug":"sim-scan"}`}); err == nil ||
		!strings.Contains(err.Error(), "</head>") {
		t.Errorf("a page with no </head> (it would run without its meta tags): %v", err)
	}
	if _, err := publish("crew", "2027.11.05-ccc", "", scanSIMs); err == nil {
		t.Error("a linked site was published")
	}
	// A channel other than Stable, Beta or Preview is refused before any file is written or version recorded.
	if _, err := publish("sim-scan", "2027.11.05-nov", "photos-first", scanSIMs); err == nil {
		t.Error("a publish to a named channel succeeded (variants were removed)")
	}
	if _, err := os.Stat(cfg.AppsDir + "/device/sim-scan/2027.11.05-nov"); !os.IsNotExist(err) {
		t.Errorf("a publish refused for its channel left files: %v", err)
	}

	// Stable (set by the first publish), a deep link, a channel and a version, each with where it is mounted.
	for path, mount := range map[string]string{
		"/apps/sim-scan/":                 "/apps/sim-scan/",
		"/apps/sim-scan/review/today":     "/apps/sim-scan/",
		"/apps/sim-scan/preview/":         "/apps/sim-scan/preview/",
		"/apps/sim-scan/beta/review":      "/apps/sim-scan/beta/",
		"/apps/sim-scan/@2027.11.04-aaa/": "/apps/sim-scan/@2027.11.04-aaa/",
	} {
		rec := get(path)
		body := rec.Body.String()
		if rec.Code != http.StatusOK || !strings.Contains(body, `src="/apps/files/device/sim-scan/2027.11.04-aaa/assets/index.js"`) ||
			!strings.Contains(body, `href="/apps/files/device/sim-scan/2027.11.04-aaa/assets/index.css"`) ||
			!strings.Contains(body, `<meta name="ppe-mount" content="`+mount+`">`) || !strings.Contains(body, `<meta name="ppe-version" content="2027.11.04-aaa">`) {
			t.Errorf("%s = %d %s", path, rec.Code, body)
		}
		if rec.Header().Get("Content-Security-Policy") != devicePolicy || rec.Header().Get("Permissions-Policy") != "camera=(self)" || rec.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("%s headers %v", path, rec.Header())
		}
	}
	for path, code := range map[string]int{"/apps/sim-scan/@2026.01.01-zzz/": 404, "/apps/nothing/": 404, "/apps/admin/": 302, "/apps/admin/users": 302} {
		if rec := get(path); rec.Code != code {
			t.Errorf("%s = %d, want %d", path, rec.Code, code)
		}
	}
	if rec := get("/apps/admin/"); rec.Header().Get("Location") != "/admin/" {
		t.Errorf("Administration is at %s", rec.Header().Get("Location"))
	}

	// A build with no capabilities gets the staff app's policy and no camera.
	if _, err := publish("workwear", "2027.11.04-www", "", map[string]string{"index.html": "<head></head>", "ppe-app.json": `{"slug":"workwear","capabilities":[]}`}); err != nil {
		t.Fatal(err)
	}
	if rec := get("/apps/workwear/"); rec.Code != http.StatusOK || rec.Header().Get("Content-Security-Policy") != staffPolicy || rec.Header().Get("Permissions-Policy") != "" {
		t.Errorf("standard = %d %v", rec.Code, rec.Header())
	}

	// Who sees which channel, and a tester's choice.
	channelsOf := func(tok string) (map[string][]launcher.Channel, map[string]string) {
		t.Helper()
		rec := api.do(t, "GET", "/api/v1/launcher", tok, nil)
		var l struct {
			Channels map[string][]launcher.Channel `json:"channels"`
			Choices  map[string]string             `json:"choices"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &l); err != nil {
			t.Fatal(err)
		}
		return l.Channels, l.Choices
	}
	if seen, _ := channelsOf(manager); len(seen["sim-scan"]) != 1 || seen["sim-scan"][0].Name != "stable" {
		t.Errorf("a manager sees %+v", seen["sim-scan"])
	}
	if rec := api.do(t, "PUT", "/api/v1/launcher/choices/sim-scan", manager, map[string]string{"channel": "preview"}); rec.Code != http.StatusBadRequest {
		t.Errorf("a manager choosing Preview = %d", rec.Code)
	}
	if rec := api.do(t, "PUT", "/api/v1/launcher/choices/sim-scan", tester, map[string]string{"channel": "preview"}); rec.Code != http.StatusNoContent {
		t.Fatalf("a tester choosing Preview = %d %s", rec.Code, rec.Body)
	}
	if seen, chosen := channelsOf(tester); len(seen["sim-scan"]) != 3 || chosen["sim-scan"] != "preview" {
		t.Errorf("a tester sees %d channels, chose %v", len(seen["sim-scan"]), chosen)
	}

	// Manage apps: the releases; Stable, Beta and Preview only, each just a version.
	if rec := api.do(t, "GET", "/api/v1/apps/sim-scan/releases", admin, nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"profile":"device"`) {
		t.Errorf("releases = %d %s", rec.Code, rec.Body)
	}
	// Each refusal by its own reason; a build dated before A11-3b is refused
	// first (refuseOldBuilds), so the test's own versions are dated after it.
	for _, c := range []struct {
		name, channel string
		body          map[string]any
		reason        string
	}{
		{"a named channel", "photos-first", map[string]any{"version": "2026.12.05-zzz"}, "name is not stable, beta or preview"},
		{"a channel with an audience of its own", "beta", map[string]any{"version": "2026.12.05-zzz", "any_of": []string{"asset.equipment.write"}}, "request.bad"},
		{"an unpublished version", "beta", map[string]any{"version": "2026.12.05-zzz"}, "is not a published version"},
		{"a build from before A11-3b", "beta", map[string]any{"version": "2026.11.04-old"}, "launcher.version_too_old"},
	} {
		if rec := api.do(t, "PUT", "/api/v1/apps/sim-scan/channels/"+c.channel, admin, c.body); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), c.reason) {
			t.Errorf("%s = %d %s, want 400 %q", c.name, rec.Code, rec.Body, c.reason)
		}
	}
	if seen, _ := channelsOf(manager); len(seen["sim-scan"]) != 1 {
		t.Errorf("a manager (no tester) sees %+v", seen["sim-scan"])
	}
	// A name that is no channel is one of the app's own screens, on Stable.
	if rec := get("/apps/sim-scan/photos-first/"); !strings.Contains(rec.Body.String(), `<meta name="ppe-channel" content="stable">`) ||
		!strings.Contains(rec.Body.String(), `<meta name="ppe-mount" content="/apps/sim-scan/">`) {
		t.Errorf("a screen's address = %s", rec.Body)
	}

	// The Trials view: a tester on Preview used it, reported an error from it and sent feedback on it.
	fromScanSIMs := func(method, path string, body any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(b))
		req.Header.Set("Authorization", "Bearer "+tester)
		req.Header.Set(appHeader, "sim-scan")
		req.Header.Set(appVersionHeader, "2027.11.04-aaa")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	if rec := fromScanSIMs("GET", "/api/v1/users/me", nil); rec.Code != http.StatusOK {
		t.Fatalf("a request from Scan SIMs = %d", rec.Code)
	}
	if rec := fromScanSIMs("POST", "/api/v1/client-errors", map[string]string{"message": "TypeError: x", "path": "/find"}); rec.Code != http.StatusNoContent {
		t.Fatalf("an error from Scan SIMs = %d %s", rec.Code, rec.Body)
	}
	broken := map[string]any{"app": "sim-scan", "rating": "broken", "text": "The camera stays black", "device": "phone", "language": "en"}
	if rec := api.do(t, "POST", "/api/v1/launcher/feedback", tester, broken); rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"version":"2027.11.04-aaa"`) {
		t.Fatalf("feedback = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "GET", "/api/v1/apps/sim-scan/trials", manager, nil); rec.Code != http.StatusForbidden {
		t.Errorf("a manager's Trials = %d", rec.Code)
	}
	rec := api.do(t, "GET", "/api/v1/apps/sim-scan/trials", admin, nil)
	var tr struct {
		Days     int `json:"days"`
		Versions []struct {
			Version  string `json:"version"`
			Channels []struct {
				Name string `json:"name"`
			} `json:"channels"`
			People     int `json:"people"`
			Days       int `json:"days"`
			ErrorKinds int `json:"error_kinds"`
			Errors     int `json:"errors"`
			Feedback   struct {
				Broken int `json:"broken"`
			} `json:"feedback"`
		} `json:"versions"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil || rec.Code != http.StatusOK || len(tr.Versions) != 1 {
		t.Fatalf("Trials = %d %s", rec.Code, rec.Body)
	}
	if v := tr.Versions[0]; v.Version != "2027.11.04-aaa" || v.People != 1 || v.Days != 1 || v.ErrorKinds != 1 || v.Errors != 1 || v.Feedback.Broken != 1 ||
		!slices.ContainsFunc(v.Channels, func(c struct {
			Name string `json:"name"`
		}) bool {
			return c.Name == "beta"
		}) || tr.Days != 30 {
		t.Errorf("Trials = %s", rec.Body)
	}

	// Stable follows deploys: a publish to Preview moves Stable too.
	if rec := api.do(t, "PUT", "/api/v1/apps/sim-scan/stable-follows-deploys", manager, map[string]bool{"on": true}); rec.Code != http.StatusForbidden {
		t.Errorf("a manager turning it on = %d", rec.Code)
	}
	if rec := api.do(t, "PUT", "/api/v1/apps/sim-scan/stable-follows-deploys", admin, map[string]bool{"on": true}); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"stable_follows_deploys":true`) {
		t.Fatalf("turning it on = %d %s", rec.Code, rec.Body)
	}
	// A page is the same until a channel moves: its ETag gets a 304 with the
	// same headers and no body.
	first := get("/apps/sim-scan/")
	etag := first.Header().Get("ETag")
	again := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/apps/sim-scan/review", nil)
	req.Header.Set("If-None-Match", etag)
	handler.ServeHTTP(again, req)
	if etag == "" || again.Code != http.StatusNotModified || again.Body.Len() != 0 || again.Header().Get("Content-Security-Policy") != devicePolicy ||
		again.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("If-None-Match %s = %d %v %q", etag, again.Code, again.Header(), again.Body)
	}
	stableIs := func() string {
		return regexp.MustCompile(`ppe-version" content="([^"]+)"`).FindStringSubmatch(get("/apps/sim-scan/").Body.String())[1]
	}
	for i := 6; i <= 12; i++ {
		if _, err := publish("sim-scan", fmt.Sprintf("2027.11.%02d-v%d", i, i), "preview", scanSIMs); err != nil {
			t.Fatal(err)
		}
	}
	if got := stableIs(); got != "2027.11.12-v12" {
		t.Errorf("Stable after a deploy = %s", got)
	}
	moved := httptest.NewRecorder()
	req = httptest.NewRequest("GET", "/apps/sim-scan/", nil)
	req.Header.Set("If-None-Match", etag)
	handler.ServeHTTP(moved, req)
	if moved.Code != http.StatusOK || moved.Header().Get("ETag") == etag || !strings.Contains(moved.Body.String(), "2027.11.12-v12") {
		t.Errorf("the old ETag once Stable moved = %d %s", moved.Code, moved.Header().Get("ETag"))
	}

	// Pruning keeps what a channel opens (Beta's 2027.11.04-aaa) and the newest five.
	var out bytes.Buffer
	if err := pruneApps(ctx, api.svc, cfg, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "sim-scan 2027.11.06-v6 removed") || !strings.Contains(out.String(), "sim-scan 2027.11.07-v7 removed") ||
		strings.Contains(out.String(), "2027.11.04-aaa") || strings.Contains(out.String(), "2027.11.08-v8") {
		t.Errorf("pruned %s", out.String())
	}
	if _, err := os.Stat(cfg.AppsDir + "/device/sim-scan/2027.11.06-v6"); !os.IsNotExist(err) {
		t.Errorf("a pruned version's files: %v", err)
	}
	if rec := get("/apps/sim-scan/@2027.11.06-v6/"); rec.Code != http.StatusNotFound {
		t.Errorf("a pruned version's address = %d", rec.Code)
	}

	// What no version names goes once it is an hour old: a killed publish's
	// folder, a version folder the registry does not know, and an app's empty
	// folder. A fresh one may be a publish under way, and stays.
	old := time.Now().Add(-2 * time.Hour)
	stray := map[string]time.Time{
		"/.incoming/sim-scan-123":            old,
		"/device/sim-scan/2027.10.01-gone":   old,
		"/standard/size-helper/2027.10.01-x": old,
		"/device/sim-scan/2027.10.02-fresh":  time.Now(),
		// An app's folder with nothing left in it, and one still being filled.
		"/standard/retired-app":  old,
		"/standard/new-app-here": time.Now(),
	}
	for dir, at := range stray {
		if err := os.MkdirAll(cfg.AppsDir+dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(cfg.AppsDir+dir, at, at); err != nil {
			t.Fatal(err)
		}
	}
	out.Reset()
	if err := pruneApps(ctx, api.svc, cfg, &out); err != nil {
		t.Fatal(err)
	}
	for dir, at := range stray {
		_, err := os.Stat(cfg.AppsDir + dir)
		if gone := os.IsNotExist(err); gone != at.Equal(old) {
			t.Errorf("%s gone = %v after pruning: %s", dir, gone, out.String())
		}
	}
	for _, kept := range []string{"/device/sim-scan/2027.11.04-aaa/index.html", "/device/sim-scan/2027.11.12-v12/index.html"} {
		if _, err := os.Stat(cfg.AppsDir + kept); err != nil {
			t.Errorf("a recorded version's files after pruning: %v", err)
		}
	}

	// A channel whose version's files are gone (a restore; the volume is not
	// backed up) fails the prune, so a deploy does not end green while the
	// app answers 500, and says how to put them back.
	if err := os.RemoveAll(cfg.AppsDir + "/device/sim-scan/" + stableIs()); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	err := pruneApps(ctx, api.svc, cfg, &out)
	if err == nil || !strings.Contains(out.String(), "sim-scan: stable opens 2027.11.12-v12, whose files are missing; publish it again: make prod-publish APP=sim-scan REF=abc1234") {
		t.Errorf("prune with Stable's files missing = %v, %s", err, out.String())
	}
}

// TestPostgresCompaniesAndEmploymentHTTP: an administrator adds companies and
// moves the default; Add New Employee adds a candidate or an employee; Employ,
// Move to Another Company and End Employment change the status the list
// filters by; a company employing anyone is not deleted.
func TestPostgresCompaniesAndEmploymentHTTP(t *testing.T) {
	api, _ := newPostgresAPI(t)
	_, staff := api.userWith(t, role.KeyEmployee)
	_, manager := api.userWith(t, role.KeyManager)
	_, adminTok := api.userWith(t, role.KeyAdmin)
	type companyJSON struct {
		ID            string `json:"id"`
		Name          string `json:"name"`
		IsDefault     bool   `json:"is_default"`
		EmployeeCount int    `json:"employee_count"`
	}
	type employeeJSON struct {
		ID      string `json:"id"`
		Status  string `json:"status"`
		Company *struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"company"`
		Employments []struct {
			ID        string  `json:"id"`
			StartedOn *string `json:"started_on"`
			EndedOn   *string `json:"ended_on"`
		} `json:"employments"`
	}

	if rec := api.do(t, "POST", "/api/v1/companies", manager, map[string]string{"name": "X"}); rec.Code != http.StatusForbidden {
		t.Fatalf("manager POST = %d, want 403", rec.Code)
	}
	rec := api.do(t, "POST", "/api/v1/companies", adminTok, map[string]string{"code": "GV", "name": "UAB Gavort", "country": "lt"})
	a := decode[companyJSON](t, rec.Body.Bytes())
	if rec.Code != http.StatusCreated || !a.IsDefault {
		t.Fatalf("first company = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "POST", "/api/v1/companies", adminTok, map[string]string{"name": "UAB Kitas"})
	b := decode[companyJSON](t, rec.Body.Bytes())
	if rec.Code != http.StatusCreated || b.IsDefault {
		t.Fatalf("second company = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", "/api/v1/companies", adminTok, map[string]any{"name": "Y", "is_default": true}); rec.Code != http.StatusBadRequest {
		t.Fatalf("is_default in the body = %d, want 400", rec.Code)
	}

	// Add New Employee: a candidate, and an employee of the default company.
	rec = api.do(t, "POST", "/api/v1/employees", manager, map[string]any{"first_name": "Lukas", "last_name": "Kandidatas"})
	cand := decode[employeeJSON](t, rec.Body.Bytes())
	if rec.Code != http.StatusCreated || cand.Status != "candidate" || cand.Company != nil {
		t.Fatalf("candidate = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "POST", "/api/v1/employees", manager, map[string]any{"first_name": "Ona", "last_name": "Darbuotoja",
		"employment": map[string]any{"company_id": a.ID, "started_on": "2026-01-10"}})
	emp := decode[employeeJSON](t, rec.Body.Bytes())
	if rec.Code != http.StatusCreated || emp.Status != "employee" || emp.Company == nil || emp.Company.Name != "UAB Gavort" {
		t.Fatalf("employee = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", "/api/v1/employees", manager, map[string]any{"first_name": "A", "last_name": "B",
		"employment": map[string]any{"company_id": uuid.NewString()}}); rec.Code != http.StatusBadRequest {
		t.Fatalf("an unknown company = %d %s", rec.Code, rec.Body)
	}

	// Employ the candidate; someone without Manage employee profiles may not.
	_, nobody := api.userWith(t, role.KeyTesters)
	if rec := api.do(t, "POST", "/api/v1/employees/"+cand.ID+"/employments", nobody, map[string]any{"company_id": b.ID}); rec.Code != http.StatusForbidden {
		t.Fatalf("Employ without the permission = %d, want 403", rec.Code)
	}
	rec = api.do(t, "POST", "/api/v1/employees/"+cand.ID+"/employments", manager, map[string]any{"company_id": b.ID, "started_on": "2026-11-01"})
	if got := decode[employeeJSON](t, rec.Body.Bytes()); rec.Code != http.StatusOK || got.Status != "employee" || len(got.Employments) != 1 {
		t.Fatalf("Employ = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", "/api/v1/employees/"+cand.ID+"/employments", manager, map[string]any{"company_id": a.ID, "started_on": "2026-11-05"}); rec.Code != http.StatusConflict {
		t.Fatalf("a second open employment = %d, want 409", rec.Code)
	}
	// Move Ona to the other company, then end it.
	rec = api.do(t, "POST", "/api/v1/employees/"+emp.ID+"/employments", manager, map[string]any{"company_id": b.ID, "started_on": "2026-06-01", "end_current": true})
	moved := decode[employeeJSON](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || moved.Company == nil || moved.Company.ID != b.ID || len(moved.Employments) != 2 {
		t.Fatalf("Move = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "GET", "/api/v1/companies/"+b.ID, staff, nil)
	if got := decode[companyJSON](t, rec.Body.Bytes()); got.EmployeeCount != 2 {
		t.Fatalf("b's employees = %s", rec.Body)
	}
	if rec := api.do(t, "DELETE", "/api/v1/companies/"+b.ID, adminTok, nil); rec.Code != http.StatusConflict {
		t.Fatalf("delete a company employing people = %d, want 409", rec.Code)
	}
	if rec := api.do(t, "DELETE", "/api/v1/companies/"+a.ID, adminTok, nil); rec.Code != http.StatusConflict {
		t.Fatalf("delete the default = %d, want 409", rec.Code)
	}
	rec = api.do(t, "POST", "/api/v1/employees/"+emp.ID+"/employments/"+moved.Employments[0].ID+"/end", manager, map[string]string{"ended_on": "2026-09-30"})
	if got := decode[employeeJSON](t, rec.Body.Bytes()); rec.Code != http.StatusOK || got.Status != "former" || got.Company != nil {
		t.Fatalf("End = %d %s", rec.Code, rec.Body)
	}

	// The list filters by status and company.
	for q, want := range map[string]int{"": 2, "?status=employee": 1, "?status=former": 1, "?status=candidate": 0, "?company=" + b.ID: 1, "?company=" + a.ID: 0} {
		rec := api.do(t, "GET", "/api/v1/employees"+q, staff, nil)
		if list := decode[[]employeeJSON](t, rec.Body.Bytes()); rec.Code != http.StatusOK || len(list) != want {
			t.Errorf("list%s = %d %s, want %d", q, rec.Code, rec.Body, want)
		}
	}
	if rec := api.do(t, "GET", "/api/v1/employees?status=hired", staff, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown status = %d, want 400", rec.Code)
	}

	// Make Default, then the old default may go.
	rec = api.do(t, "PUT", "/api/v1/companies/"+b.ID+"/default", adminTok, nil)
	if got := decode[companyJSON](t, rec.Body.Bytes()); rec.Code != http.StatusOK || !got.IsDefault {
		t.Fatalf("Make Default = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "DELETE", "/api/v1/companies/"+a.ID, adminTok, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete the old default = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "GET", "/api/v1/employees/"+emp.ID, staff, nil)
	if got := decode[employeeJSON](t, rec.Body.Bytes()); len(got.Employments) != 2 {
		t.Fatalf("periods at a deleted company = %s", rec.Body)
	}
}

// Every run of the upkeep is recorded (upkeep_runs), as ppe_app: System shows
// the latest with its runner and tasks, and runs over 30 days old go.
func TestPostgresUpkeepRunsRecorded(t *testing.T) {
	api, pool := newPostgresAPI(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `DELETE FROM upkeep_runs`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO upkeep_runs (id, runner, started_at, finished_at, failed, result, tasks)
		VALUES (gen_random_uuid(), 'api', now() - interval '40 days', now() - interval '40 days', false, '{}', '[]')`); err != nil {
		t.Fatal(err)
	}
	_, admin := api.userWith(t, role.KeyAdmin)

	run := upkeep(ctx, api.svc, testLogger, "manual")
	if run.At == nil || len(run.Tasks) < 9 || run.Tasks[0].Name != "security events purge" {
		t.Fatalf("run = %+v", run)
	}
	rec := api.do(t, "GET", "/api/v1/system/status", admin, nil)
	var st SystemStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil || rec.Code != 200 {
		t.Fatalf("status = %d %s", rec.Code, rec.Body)
	}
	last := st.Retention.LastRun
	if last.At == nil || !last.At.Equal(*run.At) || last.Runner != "manual" || len(last.Tasks) != len(run.Tasks) || last.Failed != run.Failed {
		t.Errorf("System's last run = %+v, want %+v", last, run)
	}
	// The run's check of the seals is recorded, so a process that did not
	// run it (the API, with API_UPKEEP=worker) reads it.
	if run.Verification == nil || last.Verification == nil || !last.Verification.CheckedAt.Equal(run.Verification.CheckedAt) {
		t.Errorf("recorded verification = %+v, run's %+v", last.Verification, run.Verification)
	}
	if v := lastVerification(ctx, api.svc); v == nil || v.CheckedAt.Before(run.Verification.CheckedAt) {
		t.Errorf("lastVerification = %+v, want the run's or newer", v)
	}
	var kept int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM upkeep_runs`).Scan(&kept); err != nil || kept != 1 {
		t.Errorf("runs kept = %d, %v; the 40-day-old one should be gone", kept, err)
	}
}
