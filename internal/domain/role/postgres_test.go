package role

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/foundation/access"
	"github.com/remisb/foundation/kit"

	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/db/dbtest"
)

// newTestPool connects to the package's database, dbtest.DSN (skipping
// without it), empties users and the roles in access, and puts the built-in
// roles back.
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
	if _, err := pool.Exec(ctx, `SET LOCAL ppe.allow_truncate = on; SET LOCAL identity.allow_truncate = on; TRUNCATE identity.users, identity.auth_events, users CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	if err := reset(ctx, pool); err != nil {
		t.Fatalf("built-in roles: %v", err)
	}
	return pool
}

// reset and seedGrants are roletest's Reset and SeedGrants, which this
// package's own tests cannot import (roletest imports role).
func reset(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, `TRUNCATE access.grants, access.role_actions, access.roles, access.versions`); err != nil {
		return err
	}
	acc, err := NewAccess(pool, 12*time.Hour, kit.SystemClock())
	if err != nil {
		return err
	}
	return EnsureBuiltins(ctx, acc)
}

func seedGrants(ctx context.Context, pool *pgxpool.Pool, user uuid.UUID, roleIDs ...uuid.UUID) error {
	if _, err := pool.Exec(ctx, `INSERT INTO access.grants (id, principal_kind, principal_id, role_id, scope_type, scope_id, granted_at)
		SELECT gen_random_uuid(), 'user', $1, r, 'tenant', '00000000-0000-0000-0000-000000000001', now()
		FROM unnest($2::uuid[]) r ON CONFLICT DO NOTHING`, user, roleIDs); err != nil {
		return err
	}
	_, err := pool.Exec(ctx, `INSERT INTO access.versions (principal_kind, principal_id, version) VALUES ('user', $1, 1)
		ON CONFLICT (principal_kind, principal_id) DO UPDATE SET version = access.versions.version + 1`, user)
	return err
}

// newAccess is access over pool, as the API builds it.
func newAccess(t *testing.T, pool *pgxpool.Pool) *access.Service {
	t.Helper()
	acc, err := NewAccess(pool, 12*time.Hour, kit.SystemClock())
	if err != nil {
		t.Fatal(err)
	}
	return acc
}

// newAccessService is the role service over access on pool.
func newAccessService(t *testing.T, pool *pgxpool.Pool) (*Service, *access.Service) {
	t.Helper()
	acc := newAccess(t, pool)
	return NewService(NewAccessRepository(acc, time.Now)), acc
}

// addUser inserts a user holding roles, attributed to itself.
func addUser(t *testing.T, pool *pgxpool.Pool, roles ...uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	id := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, name, created_at, updated_at, created_by_user_id, updated_by_user_id)
		VALUES ($1, 'U', now(), now(), $1, $1)`, id); err != nil {
		t.Fatal(err)
	}
	// Who is active and live is identity's since A12-4b.
	if _, err := pool.Exec(ctx, `INSERT INTO identity.users (id, email, name, created_at, updated_at)
		VALUES ($1, $2, 'U', now(), now())`, id, id.String()+"@example.com"); err != nil {
		t.Fatal(err)
	}
	if err := seedGrants(ctx, pool, id, roles...); err != nil {
		t.Fatal(err)
	}
	return id
}

// The built-in roles access holds are the ones in code, and putting them
// back leaves a changed one as it is.
func TestPostgresBuiltinsMatchCode(t *testing.T) {
	pool := newTestPool(t)
	svc, acc := newAccessService(t, pool)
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
		if r.ID != b.id || r.Key == nil || *r.Key != b.key || r.Name != b.name || r.Description != b.description || !slices.Equal(r.Permissions, Known(Strings(builtins[b.key]))) {
			t.Errorf("built-in %d = %+v, want %s with %v", i, r, b.key, builtins[b.key])
		}
		if r.Locked != (b.key == KeyAdmin) {
			t.Errorf("%s locked %v", b.key, r.Locked)
		}
	}
	admin := addUser(t, pool, AdminID)
	if _, err := svc.Update(ctx, EmployeeID, Params{Name: "Employee", Description: builtinRoles[2].description, Permissions: []string{"dashboard.employee.read", "order.order.delete"}}, admin); err != nil {
		t.Fatal(err)
	}
	if err := EnsureBuiltins(ctx, acc); err != nil {
		t.Fatal(err)
	}
	if r, _ := svc.Get(ctx, EmployeeID); !r.Grants(OrdersDelete) {
		t.Errorf("EnsureBuiltins reset a changed built-in: %v", r.Permissions)
	}
}

func TestPostgresRoles(t *testing.T) {
	pool := newTestPool(t)
	svc, _ := newAccessService(t, pool)
	ctx := audit.WithRequest(context.Background(), audit.Request{ID: "req-roles", Source: audit.SourceAdmin})
	admin := addUser(t, pool, AdminID)

	r, err := svc.Create(ctx, Params{Name: "Storekeeper", Description: "Keeps the store", Permissions: []string{"order.order.delete", "catalogue.item.write"}}, admin)
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(ctx, r.ID)
	if err != nil || got.ID != r.ID || got.Name != "Storekeeper" || !slices.Equal(got.Permissions, []Permission{CatalogueManage, OrdersDelete}) || got.UserCount != 0 {
		t.Fatalf("round trip = %+v, %v", got, err)
	}
	if _, err := svc.Create(ctx, Params{Name: "STOREKEEPER"}, admin); !errors.Is(err, ErrNameTaken) {
		t.Errorf("same name: %v, want ErrNameTaken", err)
	}
	if _, err := svc.Create(ctx, Params{Name: "Ghost's"}, uuid.New()); !errors.Is(err, ErrNotPermitted) {
		t.Errorf("an actor who holds nothing: %v, want ErrNotPermitted", err)
	}

	// Custom roles list after the built-ins; a holder counts, a deleted one does not.
	holder := addUser(t, pool, r.ID, EmployeeID)
	gone := addUser(t, pool, r.ID)
	if _, err := pool.Exec(ctx, `UPDATE identity.users SET deleted_at = now() WHERE id = $1`, gone); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET deleted_at = now(), deleted_by_user_id = id WHERE id = $1`, gone); err != nil {
		t.Fatal(err)
	}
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
	if _, err := pool.Exec(ctx, `DELETE FROM access.grants WHERE principal_id = $1 AND role_id = $2`, holder, r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, r.ID, Params{Name: "Store", Permissions: []string{"catalogue.item.write"}}, admin); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, r.ID, admin); err != nil {
		t.Fatalf("delete a role only a deleted user holds: %v", err)
	}
	if missing, _ := svc.Missing(ctx, []uuid.UUID{r.ID, ManagerID}); !slices.Equal(missing, []uuid.UUID{r.ID}) {
		t.Errorf("missing = %v", missing)
	}
	if perms, _ := svc.Permissions(ctx, []uuid.UUID{r.ID, EmployeeID}); !slices.Equal(perms, []Permission{DataExport, EmployeeProfilesRead, EmployeeProfilesManage, EmployeeSizesRead, EmployeeSizesManage, ItemSetsRead, SIMCardsRead, DashboardEmployee}) {
		t.Errorf("a deleted role grants %v", perms)
	}
	// access records the changes, by the actor, under the request.
	rows, err := pool.Query(ctx, `SELECT event, actor_user_id, request_id, source FROM audit_events
		WHERE entity_id = $1 ORDER BY occurred_at, event`, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	var events []string
	for rows.Next() {
		var e string
		var actor *uuid.UUID
		var request, source *string
		if err := rows.Scan(&e, &actor, &request, &source); err != nil {
			t.Fatal(err)
		}
		if actor == nil || *actor != admin || request == nil || *request != "req-roles" || source == nil || *source != "admin" {
			t.Errorf("%s by %v under %v from %v, want the admin's request", e, actor, request, source)
		}
		events = append(events, e)
	}
	rows.Close()
	if !slices.Equal(events, []string{"access.role_created", "access.role_updated", "access.role_deleted"}) {
		t.Errorf("audit = %v", events)
	}
	if err := svc.Delete(ctx, AdminID, admin); !errors.Is(err, ErrBuiltIn) {
		t.Errorf("delete Administrator: %v", err)
	}
	if err := svc.Delete(ctx, ManagerID, admin); !errors.Is(err, ErrInvalid) {
		t.Errorf("delete Manager: %v, want ErrInvalid", err)
	}
}

// setRoles gives user roleIDs as actor, through Grants in a transaction of
// its own, as the user repository does.
func setRoles(ctx context.Context, pool *pgxpool.Pool, acc *access.Service, actor, user uuid.UUID, roleIDs ...uuid.UUID) error {
	g := NewGrants(acc, time.Now)
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return g.SetRoles(ctx, tx, actor, user, roleIDs) })
}

// An Administrator gives and changes roles beyond what they hold, as role
// managers may: Manager, Personnel Documents and Employment Documents hold
// permissions Administrator does not, and a built-in's permissions take ones
// Administrator lacks.
func TestPostgresAdministratorManagesEveryRole(t *testing.T) {
	pool := newTestPool(t)
	svc, acc := newAccessService(t, pool)
	ctx := context.Background()
	admin := addUser(t, pool, AdminID)
	someone := addUser(t, pool)
	if err := setRoles(ctx, pool, acc, admin, someone, ManagerID, PersonnelID, EmploymentID); err != nil {
		t.Fatalf("an administrator gives Manager, Personnel and Employment: %v", err)
	}
	if perms, _ := svc.PermissionsOf(ctx, someone); !slices.Contains(perms, VaultEmploymentRead) || !slices.Contains(perms, PersonnelDocumentsRead) {
		t.Errorf("their permissions = %v", perms)
	}
	// Editing their own roles, an administrator acts as themself, not the
	// system: the grant is theirs on the trail.
	if err := setRoles(ctx, pool, acc, admin, admin, AdminID, TestersID); err != nil {
		t.Fatalf("an administrator gives themself Testers: %v", err)
	}
	var by *uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT actor_user_id FROM audit_events WHERE event = $1
		AND after ->> 'principal_id' = $2 AND after ->> 'role_id' = $3`, EventAccessGrantAdded, admin.String(), TestersID.String()).Scan(&by); err != nil || by == nil || *by != admin {
		t.Errorf("a self-edit's grant recorded by %v, %v; want the administrator", by, err)
	}
	desc := builtinRoles[1].description
	if _, err := svc.Update(ctx, ManagerID, Params{Name: "Manager", Description: desc, Permissions: []string{"vault.employment.read", "order.order.delete"}}, admin); err != nil {
		t.Errorf("an administrator gives Manager what they do not hold: %v", err)
	}
	// Someone who manages users but not roles gives only what they hold.
	hr := addUser(t, pool)
	hrRole, err := svc.Create(ctx, Params{Name: "HR", Permissions: []string{"identity.user.read", "identity.user.write", "catalogue.item.write"}}, admin)
	if err != nil {
		t.Fatal(err)
	}
	if err := seedGrants(ctx, pool, hr, hrRole.ID); err != nil {
		t.Fatal(err)
	}
	if err := setRoles(ctx, pool, acc, hr, someone, TestersID); !errors.Is(err, ErrNotPermitted) {
		t.Errorf("HR gives Testers, which they do not hold: %v, want ErrNotPermitted", err)
	}
}

// The role copied by 0077 from a database at 0076: every live role with its
// permissions, every live user's live roles, nothing deleted; and the
// built-ins as the code declares them, so putting them back changes nothing.
func TestPostgresRolesMigrate(t *testing.T) {
	pool := newTestPool(t)
	dbtest.OldRoleTables(t, pool, "../../db/migrations")
	ctx := context.Background()
	up, err := os.ReadFile("../../db/migrations/0077_access_roles.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	// 0076's tables as production holds them: the built-ins, a custom role, a
	// deleted one, users (one deleted) and their roles.
	exec(`SET LOCAL ppe.allow_truncate = on; SET LOCAL identity.allow_truncate = on; TRUNCATE identity.users, identity.auth_events, users CASCADE`)
	alive, gone := uuid.New(), uuid.New()
	exec(`INSERT INTO users (id, name, created_at, updated_at, created_by_user_id, updated_by_user_id)
		VALUES ($1, 'A', now(), now(), $1, $1), ($2, 'G', now(), now(), $1, $1)`, alive, gone)
	exec(`UPDATE users SET deleted_at = now(), deleted_by_user_id = $1 WHERE id = $2`, alive, gone)
	for _, b := range builtinRoles {
		exec(`INSERT INTO roles (id, key, name, description, created_at, updated_at) VALUES ($1, $2, $3, $4, now(), now())`, b.id, b.key, b.name, b.description)
		exec(`INSERT INTO role_permissions (role_id, permission) SELECT $1, unnest($2::text[])`, b.id, Strings(builtins[b.key]))
	}
	store, dropped := uuid.New(), uuid.New()
	exec(`INSERT INTO roles (id, name, description, created_at, updated_at, created_by_user_id, updated_by_user_id)
		VALUES ($1, 'Store', 'Keeps it', now(), now(), $3, $3), ($2, 'Old', '', now(), now(), $3, $3)`, store, dropped, alive)
	exec(`UPDATE roles SET deleted_at = now(), deleted_by_user_id = $2 WHERE id = $1`, dropped, alive)
	exec(`INSERT INTO role_permissions VALUES ($1, 'catalogue.item.write'), ($1, 'order.order.delete'), ($2, 'catalogue.item.write')`, store, dropped)
	exec(`INSERT INTO user_roles VALUES ($1, $2), ($1, $3), ($1, $4), ($5, $2)`, alive, AdminID, store, dropped, gone)

	exec(`DROP SCHEMA access CASCADE`)
	exec(string(up))

	type role struct {
		key, name, desc string
		builtin         bool
		guarded         bool
		actions         []string
	}
	roles := map[uuid.UUID]role{}
	rows, err := pool.Query(ctx, `SELECT r.id, coalesce(r.key, ''), r.name, r.description, r.builtin, r.guarded,
		coalesce(array_agg(a.action ORDER BY a.action) FILTER (WHERE a.action IS NOT NULL), '{}')
		FROM access.roles r LEFT JOIN access.role_actions a ON a.role_id = r.id GROUP BY r.id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id uuid.UUID
		var r role
		if err := rows.Scan(&id, &r.key, &r.name, &r.desc, &r.builtin, &r.guarded, &r.actions); err != nil {
			t.Fatal(err)
		}
		roles[id] = r
	}
	rows.Close()
	if len(roles) != len(builtinRoles)+1 {
		t.Fatalf("%d roles copied, want the built-ins and Store", len(roles))
	}
	for _, b := range builtinRoles {
		r := roles[b.id]
		if r.key != b.key || r.name != b.name || r.desc != b.description || !r.builtin || r.guarded != (b.key == KeyAdmin) || !slices.Equal(r.actions, sorted(Strings(builtins[b.key]))) {
			t.Errorf("built-in %s copied as %+v", b.key, r)
		}
	}
	if r := roles[store]; r.key != "" || r.builtin || r.name != "Store" || !slices.Equal(r.actions, []string{"catalogue.item.write", "order.order.delete"}) {
		t.Errorf("Store copied as %+v", r)
	}
	if _, ok := roles[dropped]; ok {
		t.Error("a deleted role was copied")
	}
	var grants []string
	rows, err = pool.Query(ctx, `SELECT principal_id::text || ' ' || role_id::text || ' ' || scope_type || ' ' || scope_id::text
		FROM access.grants WHERE principal_kind = 'user' ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var g string
		if err := rows.Scan(&g); err != nil {
			t.Fatal(err)
		}
		grants = append(grants, g)
	}
	rows.Close()
	want := []string{
		alive.String() + " " + AdminID.String() + " tenant " + kit.DefaultTenant.String(),
		alive.String() + " " + store.String() + " tenant " + kit.DefaultTenant.String(),
	}
	slices.Sort(want)
	if !slices.Equal(grants, want) {
		t.Errorf("grants = %v, want %v (no deleted role's, no deleted user's)", grants, want)
	}
	// The copied built-ins are the code's but for the second factor A12-5b
	// asks of three of them: putting them back syncs those alone.
	var before, after int
	count := `SELECT count(*) FROM audit_events WHERE event = 'access.builtin_synced'`
	if err := pool.QueryRow(ctx, count).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err := EnsureBuiltins(ctx, newAccess(t, pool)); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, count).Scan(&after); err != nil {
		t.Fatal(err)
	}
	mfa := 0
	for _, b := range accessBuiltins() {
		if b.RequiresMFA {
			mfa++
		}
	}
	if after-before != mfa {
		t.Errorf("EnsureBuiltins after 0077 synced %d built-ins, want the %d needing a second factor", after-before, mfa)
	}

	// 0078 drops the tables; its down rebuilds them from access, every role
	// with its permissions and every unexpired tenant-wide user grant, and up
	// drops them again.
	up78, err := os.ReadFile("../../db/migrations/0078_old_roles_gone.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	down78, err := os.ReadFile("../../db/migrations/0078_old_roles_gone.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(string(up78))
	var left int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tablename IN ('roles', 'role_permissions', 'user_roles')`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("after 0078 up %d of the old tables left, %v", left, err)
	}
	exec(string(down78))
	var differ int
	if err := pool.QueryRow(ctx, `WITH live AS (SELECT principal_id, role_id FROM access.grants
		WHERE principal_kind = 'user' AND scope_type = 'tenant' AND (expires_at IS NULL OR expires_at > now())
			AND principal_id IN (SELECT id FROM users))
	SELECT
		(SELECT count(*) FROM (SELECT id, key, name, description, created_at, updated_at FROM access.roles
			EXCEPT SELECT id, key, name, description, created_at, updated_at FROM roles) x)
		+ (SELECT count(*) FROM (SELECT id, key, name, description, created_at, updated_at FROM roles
			EXCEPT SELECT id, key, name, description, created_at, updated_at FROM access.roles) x)
		+ (SELECT count(*) FROM (SELECT role_id, action FROM access.role_actions EXCEPT SELECT role_id, permission FROM role_permissions) x)
		+ (SELECT count(*) FROM (SELECT role_id, permission FROM role_permissions EXCEPT SELECT role_id, action FROM access.role_actions) x)
		+ (SELECT count(*) FROM (SELECT principal_id, role_id FROM live EXCEPT SELECT user_id, role_id FROM user_roles) x)
		+ (SELECT count(*) FROM (SELECT user_id, role_id FROM user_roles EXCEPT SELECT principal_id, role_id FROM live) x)`).Scan(&differ); err != nil || differ != 0 {
		t.Errorf("after 0078 down the old tables differ from access in %d rows, %v", differ, err)
	}
}

// accessActions is every role's actions in access, sorted.
func accessActions(t *testing.T, pool *pgxpool.Pool) map[uuid.UUID][]string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT role_id, array_agg(action ORDER BY action) FROM access.role_actions GROUP BY role_id`)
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

// rolePermissions is every role's stored keys in the tables before 0077, sorted.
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
// key, as 0071 left them; 0076 (A11-5b) deletes them again. They run on the
// tables before 0077, written here directly.
func TestPostgresLegacyKeysGone(t *testing.T) {
	pool := newTestPool(t)
	dbtest.OldRoleTables(t, pool, "../../db/migrations")
	ctx := context.Background()
	admin := addUser(t, pool)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	// A role holding every permission, so each of 0075's keys is deleted, those
	// no built-in role holds (personnel.portrait.colorize) included.
	var every []string
	for _, p := range catalogue {
		every = append(every, string(p.Key))
	}
	for name, keys := range map[string][]string{
		"Storekeeper": {"catalogue.item.write", "order.order.delete", "vault.employment.read"},
		"Everything":  every,
	} {
		id := uuid.New()
		exec(`INSERT INTO roles (id, name, created_at, updated_at, created_by_user_id, updated_by_user_id) VALUES ($1, $2, now(), now(), $3, $3)`, id, name, admin)
		exec(`INSERT INTO role_permissions (role_id, permission) SELECT $1, unnest($2::text[])`, id, keys)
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
	now := rolePermissions(t, pool) // as the code since A11-5a wrote them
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
	// 0075 down needs 0076's requires back first. The second pass runs 0076
	// up straight after 0075 down, as its sweep would meet a role the A11-4
	// API wrote while A11-5a deployed (old keys, the strict CHECK): it deletes
	// the old keys and leaves the labels-only CHECK.
	for _, alone := range []bool{false, true} {
		exec(string(down76))
		exec(string(down))
		before := rolePermissions(t, pool) // as the code before A11-5a wrote them
		for id, keys := range now {
			if want := withOld(keys); !slices.Equal(before[id], want) {
				t.Errorf("role %s: after down %v, want %v", id, before[id], want)
			}
		}
		if !alone {
			exec(string(up))
		}
		exec(string(up76))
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

// A role is stored by its permissions' keys alone, and a key from before
// A11-1 is refused like any unknown one.
func TestPostgresRolesStoreTheKeysAlone(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	admin := addUser(t, pool, AdminID)
	svc, _ := newAccessService(t, pool)
	r, err := svc.Create(ctx, Params{Name: "Store", Permissions: []string{"catalogue.item.write"}}, admin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, r.ID, Params{Name: "Store", Permissions: []string{"catalogue.item.write", "asset.sim.read"}}, admin); err != nil {
		t.Fatal(err)
	}
	if got, want := accessActions(t, pool)[r.ID], sorted([]string{"catalogue.item.write", "asset.sim.read"}); !slices.Equal(got, want) {
		t.Errorf("stored %v, want %v", got, want)
	}
	if _, err := svc.Update(ctx, ManagerID, Params{Name: "Manager", Description: builtinRoles[1].description, Permissions: []string{"order.order.delete", "dashboard.manager.read"}}, admin); err != nil {
		t.Fatal(err)
	}
	if got, want := accessActions(t, pool)[ManagerID], sorted([]string{"order.order.delete", "dashboard.manager.read"}); !slices.Equal(got, want) {
		t.Errorf("Manager stored %v, want %v", got, want)
	}
	if _, err := svc.Create(ctx, Params{Name: "Old", Permissions: []string{"catalogue.manage"}}, admin); !errors.Is(err, ErrInvalid) {
		t.Errorf("a role with a key from before A11-1: %v, want ErrInvalid", err)
	}
}
