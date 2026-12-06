package role

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/remisb/ppe-next2/internal/db/dbtest"
)

// newTestPool connects to the package's database, dbtest.DSN (skipping without it), empties users
// (and so roles) and puts the built-in roles back.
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
	if _, err := pool.Exec(ctx, `SET LOCAL ppe.allow_truncate = on; TRUNCATE users CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	if err := EnsureBuiltins(ctx, pool); err != nil {
		t.Fatalf("built-in roles: %v", err)
	}
	return pool
}

// addUser inserts a user holding roles, attributed to itself.
func addUser(t *testing.T, pool *pgxpool.Pool, roles ...uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	id := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, email, name, password_hash, created_at, updated_at, created_by_user_id, updated_by_user_id)
		VALUES ($1, $2, 'U', 'h', now(), now(), $1, $1)`, id, id.String()+"@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO user_roles (user_id, role_id) SELECT $1, unnest($2::uuid[])`, id, roles); err != nil {
		t.Fatal(err)
	}
	return id
}

// The built-in roles the database holds are the ones in code, and putting
// them back leaves a changed one as it is.
func TestPostgresBuiltinsMatchCode(t *testing.T) {
	pool := newTestPool(t)
	svc := NewService(NewPostgresRepository(pool))
	ctx := context.Background()
	list, err := svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != len(builtinRoles) {
		t.Fatalf("roles = %+v, want the %d built-ins", list, len(builtinRoles))
	}
	for i, b := range builtinRoles {
		r := list[i]
		if r.ID != b.id || r.Key == nil || *r.Key != b.key || r.Name != b.name || r.Description != b.description || !slices.Equal(r.Permissions, builtins[b.key]) {
			t.Errorf("built-in %d = %+v, want %s with %v", i, r, b.key, builtins[b.key])
		}
		if r.Locked != (b.key == KeyAdmin) || r.CreatedByUserID != nil {
			t.Errorf("%s locked %v, created by %v", b.key, r.Locked, r.CreatedByUserID)
		}
	}
	admin := addUser(t, pool, AdminID)
	if _, err := svc.Update(ctx, EmployeeID, Params{Name: "Employee", Description: builtinRoles[2].description, Permissions: []string{"dashboard.employee.read", "order.order.delete"}}, admin); err != nil {
		t.Fatal(err)
	}
	if err := EnsureBuiltins(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if r, _ := svc.Get(ctx, EmployeeID); !r.Grants(OrdersDelete) {
		t.Errorf("EnsureBuiltins reset a changed built-in: %v", r.Permissions)
	}
}

// The migration's built-ins are code's too: a fresh database (where
// EnsureBuiltins has nothing to add) holds the same permissions.
func TestPostgresMigrationBuiltins(t *testing.T) {
	pool := newTestPool(t)
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM role_permissions`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	want := 0
	for _, perms := range builtins {
		want += len(perms)
	}
	if n != want {
		t.Errorf("role_permissions rows = %d, want %d", n, want)
	}
}

func TestPostgresRoles(t *testing.T) {
	pool := newTestPool(t)
	svc := NewService(NewPostgresRepository(pool))
	ctx := context.Background()
	admin := addUser(t, pool, AdminID)

	r, err := svc.Create(ctx, Params{Name: "Storekeeper", Description: "Keeps the store", Permissions: []string{"order.order.delete", "catalogue.item.write"}}, admin)
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(ctx, r.ID)
	if err != nil || got.Name != "Storekeeper" || !slices.Equal(got.Permissions, []Permission{CatalogueManage, OrdersDelete}) || got.UserCount != 0 || *got.CreatedByUserID != admin {
		t.Fatalf("round trip = %+v, %v", got, err)
	}
	if _, err := svc.Create(ctx, Params{Name: "STOREKEEPER"}, admin); !errors.Is(err, ErrNameTaken) {
		t.Errorf("same name: %v, want ErrNameTaken", err)
	}
	if _, err := svc.Create(ctx, Params{Name: "Ghost's"}, uuid.New()); !errors.Is(err, ErrActorNotFound) {
		t.Errorf("unknown actor: %v", err)
	}

	// Custom roles list after the built-ins; a holder counts.
	holder := addUser(t, pool, r.ID, EmployeeID)
	list, _ := svc.List(ctx)
	if n := len(builtinRoles); len(list) != n+1 || list[n].ID != r.ID || list[n].UserCount != 1 {
		t.Errorf("list = %+v", list)
	}
	if perms, _ := svc.PermissionsOf(ctx, holder); !slices.Equal(perms, []Permission{DataExport, EmployeeProfilesRead, EmployeeProfilesManage, EmployeeSizesRead, EmployeeSizesManage, CatalogueManage, ItemSetsRead, OrdersDelete, SIMCardsRead, DashboardEmployee}) {
		t.Errorf("holder's permissions = %v", perms)
	}
	if err := svc.Delete(ctx, r.ID, admin); !errors.Is(err, ErrInUse) {
		t.Errorf("delete a held role: %v, want ErrInUse", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM user_roles WHERE user_id = $1 AND role_id = $2`, holder, r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, r.ID, Params{Name: "Store", Permissions: []string{"catalogue.item.write"}}, admin); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, r.ID, admin); err != nil {
		t.Fatal(err)
	}
	if missing, _ := svc.Missing(ctx, []uuid.UUID{r.ID, ManagerID}); !slices.Equal(missing, []uuid.UUID{r.ID}) {
		t.Errorf("missing = %v", missing)
	}
	if perms, _ := svc.Permissions(ctx, []uuid.UUID{r.ID, EmployeeID}); !slices.Equal(perms, []Permission{DataExport, EmployeeProfilesRead, EmployeeProfilesManage, EmployeeSizesRead, EmployeeSizesManage, ItemSetsRead, SIMCardsRead, DashboardEmployee}) {
		t.Errorf("a deleted role grants %v", perms)
	}
	var events []string
	rows, _ := pool.Query(ctx, `SELECT event FROM audit_events WHERE entity_id = $1 ORDER BY occurred_at, event`, r.ID)
	for rows.Next() {
		var e string
		_ = rows.Scan(&e)
		events = append(events, e)
	}
	rows.Close()
	if !slices.Equal(events, []string{EventCreated, EventUpdated, EventDeleted}) {
		t.Errorf("audit = %v", events)
	}
	if err := svc.Delete(ctx, AdminID, admin); !errors.Is(err, ErrBuiltIn) {
		t.Errorf("delete Administrator: %v", err)
	}
}

// rolePermissions is every role's stored keys, sorted.
func rolePermissions(t *testing.T, pool *pgxpool.Pool) map[uuid.UUID][]string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT role_id, array_agg(permission ORDER BY permission) FROM role_permissions GROUP BY role_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[uuid.UUID][]string{}
	for rows.Next() {
		var id uuid.UUID
		var keys []string
		if err := rows.Scan(&id, &keys); err != nil {
			t.Fatal(err)
		}
		out[id] = keys
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func sorted(keys []string) []string {
	out := slices.Clone(keys)
	slices.Sort(out)
	return out
}

// Migration 0075 (A11-5a) deletes every role's keys from before A11-1, built-in
// or not, and nothing else; its down migration puts each back beside its new
// key, as 0071 left them; 0076 (A11-5b) deletes them again.
func TestPostgresLegacyKeysGone(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	admin := addUser(t, pool, AdminID)
	svc := NewService(NewPostgresRepository(pool))
	if _, err := svc.Create(ctx, Params{Name: "Storekeeper", Permissions: []string{"catalogue.item.write", "order.order.delete", "vault.employment.read"}}, admin); err != nil {
		t.Fatal(err)
	}
	// A role holding every permission, so each of 0075's keys is deleted, those
	// no built-in role holds (personnel.portrait.colorize) included.
	if _, err := svc.Create(ctx, Params{Name: "Everything", Permissions: Strings(func() []Permission {
		var ps []Permission
		for _, p := range catalogue {
			ps = append(ps, p.Key)
		}
		return ps
	}())}, admin); err != nil {
		t.Fatal(err)
	}
	up, err := os.ReadFile("../../db/migrations/0075_legacy_keys_gone.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	down, err := os.ReadFile("../../db/migrations/0075_legacy_keys_gone.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	// withOld is keys with each one's key before A11-1 beside it, sorted.
	withOld := func(keys []string) []string {
		out := slices.Clone(keys)
		for _, k := range keys {
			if old, ok := keysBeforeA11[Permission(k)]; ok {
				out = append(out, string(old))
			}
		}
		return sorted(out)
	}
	now := rolePermissions(t, pool) // as the code since A11-5a writes them
	for id, keys := range now {
		if got := Strings(Known(keys)); !slices.Equal(sorted(got), keys) {
			t.Errorf("role %s stores %v, want its permissions' keys alone", id, keys)
		}
	}
	up76, err := os.ReadFile("../../db/migrations/0076_requires_gone.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	down76, err := os.ReadFile("../../db/migrations/0076_requires_gone.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec := func(sql []byte) {
		t.Helper()
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			t.Fatal(err)
		}
	}
	// 0075 down needs 0076's requires back first. The second pass runs 0076
	// up straight after 0075 down, as its sweep would meet a role the A11-4
	// API wrote while A11-5a deployed (old keys, the strict CHECK): it deletes
	// the old keys and leaves the labels-only CHECK.
	for _, alone := range []bool{false, true} {
		exec(down76)
		exec(down)
		before := rolePermissions(t, pool) // as the code before A11-5a wrote them
		for id, keys := range now {
			if want := withOld(keys); !slices.Equal(before[id], want) {
				t.Errorf("role %s: after down %v, want %v", id, before[id], want)
			}
		}
		if !alone {
			exec(up)
		}
		exec(up76)
		after := rolePermissions(t, pool)
		if len(after) != len(now) {
			t.Fatalf("%d roles after, %d before", len(after), len(now))
		}
		for id, keys := range now {
			if !slices.Equal(after[id], keys) {
				t.Errorf("role %s: after 0076 alone %v: %v, want %v", id, alone, after[id], keys)
			}
		}
		var check string
		if err := pool.QueryRow(ctx, `SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = 'documents_labelled'`).Scan(&check); err != nil {
			t.Fatalf("0076 alone %v: the documents' CHECK: %v", alone, err)
		}
		if check != "CHECK ((cardinality(labels) > 0))" {
			t.Errorf("0076 alone %v: the documents' CHECK is %s", alone, check)
		}
	}
}

// Since A11-5a a role is stored by its permissions' keys alone, and a key from
// before A11-1 is refused like any unknown one.
func TestPostgresRolesStoreTheKeysAlone(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	admin := addUser(t, pool, AdminID)
	svc := NewService(NewPostgresRepository(pool))
	r, err := svc.Create(ctx, Params{Name: "Store", Permissions: []string{"catalogue.item.write"}}, admin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, r.ID, Params{Name: "Store", Permissions: []string{"catalogue.item.write", "asset.sim.read"}}, admin); err != nil {
		t.Fatal(err)
	}
	if got, want := rolePermissions(t, pool)[r.ID], sorted([]string{"catalogue.item.write", "asset.sim.read"}); !slices.Equal(got, want) {
		t.Errorf("stored %v, want %v", got, want)
	}
	if _, err := svc.Update(ctx, ManagerID, Params{Name: "Manager", Description: builtinRoles[1].description, Permissions: []string{"order.order.delete", "dashboard.manager.read"}}, admin); err != nil {
		t.Fatal(err)
	}
	if got, want := rolePermissions(t, pool)[ManagerID], sorted([]string{"order.order.delete", "dashboard.manager.read"}); !slices.Equal(got, want) {
		t.Errorf("Manager stored %v, want %v", got, want)
	}
	if _, err := svc.Create(ctx, Params{Name: "Old", Permissions: []string{"catalogue.manage"}}, admin); !errors.Is(err, ErrInvalid) {
		t.Errorf("a role with a key from before A11-1: %v, want ErrInvalid", err)
	}
}
