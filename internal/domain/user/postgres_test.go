package user

import (
	"context"
	"crypto/sha256"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/foundation/identity"
	"github.com/remisb/foundation/identity/identitypg"
	"github.com/remisb/foundation/kit"
	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/db/dbtest"
	"github.com/remisb/ppe-next2/internal/domain/role"
	"github.com/remisb/ppe-next2/internal/domain/role/roletest"
	"github.com/remisb/ppe-next2/internal/platform/identitykeys"
	"github.com/remisb/ppe-next2/internal/platform/ppeidentity"
)

// newTestPool connects to the package's database, dbtest.DSN, skipping when it is unset so
// `go test ./...` passes without a database. It empties users first.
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
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping test db: %v", err)
	}
	if _, err := pool.Exec(ctx, `SET LOCAL ppe.allow_truncate = on; SET LOCAL identity.allow_truncate = on; TRUNCATE identity.users, identity.auth_events, users CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	// Roles and grants live in access, which the truncation does not reach.
	if err := roletest.Reset(ctx, pool); err != nil {
		t.Fatalf("built-in roles: %v", err)
	}
	return pool
}

func newPostgresService(t *testing.T) (*Service, User) {
	t.Helper()
	st := newPostgresStack(t)
	return st.svc, st.admin
}

// pgStack is the user service over Postgres with the foundation's identity,
// as the API runs them (A12-4b).
type pgStack struct {
	svc   *Service
	admin User
	pool  *pgxpool.Pool
	ids   *identity.Service
}

// emailHash stands in for PPE's keyed email hash.
func emailHash(email string) []byte {
	sum := sha256.Sum256([]byte(email))
	return sum[:]
}

func newPostgresIdentity(t *testing.T, pool *pgxpool.Pool) (*identity.Service, *role.Grants) {
	t.Helper()
	acc, err := role.NewAccess(pool, 12*time.Hour, kit.SystemClock())
	if err != nil {
		t.Fatal(err)
	}
	grants := role.NewGrants(acc, time.Now)
	ids, err := ppeidentity.New(identitypg.New(pool), ppeidentity.NoLinks{}, nil, acc, grants, role.HeldNeedsSecondFactor, identitykeys.Ring{EmailHash: emailHash}, kit.SystemClock(), ppeidentity.Config())
	if err != nil {
		t.Fatal(err)
	}
	return ids, grants
}

func newPostgresStack(t *testing.T) pgStack {
	t.Helper()
	pool := newTestPool(t)
	acc, err := role.NewAccess(pool, 12*time.Hour, kit.SystemClock())
	if err != nil {
		t.Fatal(err)
	}
	roles := role.NewService(role.NewAccessRepository(acc, time.Now))
	ids, grants := newPostgresIdentity(t, pool)
	svc := NewService(NewPostgresRepository(pool, grants, ids), WithRoles(roles), WithGuardRole(role.AdminID))
	admin, err := svc.Bootstrap(context.Background(), "admin@example.com", "Admin", "password123", adminRoles)
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	return pgStack{svc: svc, admin: admin, pool: pool, ids: ids}
}

// signIn signs email in with pw through identity, failing the test if it
// cannot.
func (st pgStack) signIn(t *testing.T, email, pw string) identity.SignedIn {
	t.Helper()
	in, err := st.ids.SignIn(context.Background(), email, pw, false)
	if err != nil {
		t.Fatalf("sign in %s: %v", email, err)
	}
	return in
}

func TestPostgresRoundTrip(t *testing.T) {
	svc, admin := newPostgresService(t)
	ctx := context.Background()

	u, err := svc.Create(ctx, CreateParams{Email: "Emp@Example.com", Name: "Emp", Password: "password123", RoleIDs: []uuid.UUID{role.EmployeeID, role.ManagerID}}, admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.ByEmail(ctx, "EMP@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != u.ID || got.Email != "emp@example.com" || !got.IsActive || !slices.Equal(got.RoleIDs, []uuid.UUID{role.ManagerID, role.EmployeeID}) || got.CreatedByUserID != admin.ID {
		t.Errorf("round trip = %+v", got)
	}
	list, err := svc.List(ctx)
	if err != nil || len(list) != 2 {
		t.Errorf("list = %d users, %v", len(list), err)
	}
}

func TestPostgresUniqueEmailAmongLiveRows(t *testing.T) {
	svc, admin := newPostgresService(t)
	ctx := context.Background()
	p := CreateParams{Email: "dup@example.com", Name: "Dup", Password: "password123", RoleIDs: employeeRoles}

	first, err := svc.Create(ctx, p, admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	p.Email = "DUP@example.com"
	if _, err := svc.Create(ctx, p, admin.ID); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("duplicate err = %v, want ErrEmailTaken", err)
	}
	if err := svc.Delete(ctx, first.ID, admin.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, first.ID, admin.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete err = %v, want ErrNotFound", err)
	}
	if _, err := svc.Get(ctx, first.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("get deleted err = %v, want ErrNotFound", err)
	}
	if _, err := svc.Create(ctx, p, admin.ID); err != nil {
		t.Errorf("reuse after delete: %v", err)
	}
}

// The repository turns an actor key naming no user into ErrActorNotFound.
func TestPostgresUnknownActor(t *testing.T) {
	pool := newTestPool(t)
	ids, grants := newPostgresIdentity(t, pool)
	repo := NewPostgresRepository(pool, grants, ids)
	now := time.Now().UTC()
	id, ghost := uuid.New(), uuid.New()
	ev, _ := audit.New(uuid.New(), &ghost, EventCreated, "user", id, now, nil, nil)
	err := repo.Create(context.Background(), User{
		ID: id, Email: "x@example.com", Name: "X", RoleIDs: employeeRoles, IsActive: true,
		Language: LangEnglish, CreatedAt: now, UpdatedAt: now, CreatedByUserID: ghost, UpdatedByUserID: ghost,
	}, "password123", ev)
	if !errors.Is(err, ErrActorNotFound) {
		t.Fatalf("err = %v, want ErrActorNotFound", err)
	}
}

// identity holds the email, activity and password: an edit, a reset, a
// change, a deactivation and a delete reach it in the same transaction, and
// end the user's sign-ins as each should.
func TestPostgresUpdateAndPassword(t *testing.T) {
	st := newPostgresStack(t)
	svc, admin := st.svc, st.admin
	ctx := context.Background()
	u, _ := svc.Create(ctx, CreateParams{Email: "u@example.com", Name: "U", Password: "password123", RoleIDs: employeeRoles}, admin.ID)
	before := st.signIn(t, "u@example.com", "password123")

	upd, err := svc.Update(ctx, u.ID, UpdateParams{Email: "u2@example.com", Name: "U2", RoleIDs: managerRoles, IsActive: false}, admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := svc.Get(ctx, u.ID)
	if got.Email != "u2@example.com" || got.IsActive || !slices.Equal(got.RoleIDs, managerRoles) || got.UpdatedByUserID != admin.ID || !got.UpdatedAt.Equal(upd.UpdatedAt) {
		t.Errorf("after update = %+v", got)
	}
	if _, err := st.ids.Resolve(ctx, before.Token); !errors.Is(err, identity.ErrSessionNotFound) {
		t.Errorf("a deactivated user's sign-in: %v", err)
	}
	if _, err := svc.Update(ctx, u.ID, UpdateParams{Email: "u2@example.com", Name: "U2", RoleIDs: managerRoles, IsActive: true}, admin.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetPassword(ctx, u.ID, "password999", admin.ID); err != nil {
		t.Fatal(err)
	}
	phone := st.signIn(t, "U2@example.com", "password999")
	laptop := st.signIn(t, "u2@example.com", "password999")
	// A change needs the current password, keeps the sign-in it is made in,
	// and identity's rules (not the email) name PPE's fields.
	if err := svc.ChangePassword(ctx, u.ID, phone.Session.ID, "not it", "password777"); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "current_password") {
		t.Errorf("a wrong current password: %v", err)
	}
	if err := svc.ChangePassword(ctx, u.ID, phone.Session.ID, "password999", "u2@example.com"); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "new_password") {
		t.Errorf("the email as the password: %v", err)
	}
	if err := svc.ChangePassword(ctx, u.ID, phone.Session.ID, "password999", "password777"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ids.Resolve(ctx, phone.Token); err != nil {
		t.Errorf("the sign-in the change was made in: %v", err)
	}
	if _, err := st.ids.Resolve(ctx, laptop.Token); !errors.Is(err, identity.ErrSessionNotFound) {
		t.Errorf("another sign-in after a change: %v", err)
	}
	if _, err := svc.Update(ctx, uuid.New(), UpdateParams{Email: "n@example.com", Name: "N", RoleIDs: employeeRoles, IsActive: true}, admin.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("update unknown err = %v", err)
	}
	if _, err := svc.Update(ctx, u.ID, UpdateParams{Email: "admin@example.com", Name: "U2", RoleIDs: managerRoles, IsActive: true}, admin.ID); !errors.Is(err, ErrEmailTaken) {
		t.Errorf("a taken email: %v", err)
	}
	if err := svc.Delete(ctx, u.ID, admin.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ids.Resolve(ctx, phone.Token); !errors.Is(err, identity.ErrSessionNotFound) {
		t.Errorf("a deleted user's sign-in: %v", err)
	}
	if _, err := svc.Create(ctx, CreateParams{Email: "u2@example.com", Name: "Again", Password: "password123", RoleIDs: employeeRoles}, admin.ID); err != nil {
		t.Errorf("the deleted user's email is free: %v", err)
	}
	// PPE's own row has no email, password or activity since 0080.
	var cols int
	if err := st.pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'users'
		AND column_name IN ('email', 'password_hash', 'is_active', 'last_sign_in_at')`).Scan(&cols); err != nil || cols != 0 {
		t.Errorf("PPE's row has %d of identity's columns (%v)", cols, err)
	}
}

func TestPostgresLanguage(t *testing.T) {
	svc, admin := newPostgresService(t)
	ctx := context.Background()
	if admin.Language != LangEnglish {
		t.Errorf("new account language = %q, want en", admin.Language)
	}
	if _, err := svc.SetLanguage(ctx, admin.ID, LangRussian); err != nil {
		t.Fatal(err)
	}
	u, err := svc.Get(ctx, admin.ID)
	if err != nil || u.Language != LangRussian {
		t.Errorf("read %+v, %v; want language ru", u, err)
	}
}

// Two administrators demoting each other at once: the guard serialises them,
// so one succeeds and the other is ErrLastAdministrator. A role change is
// audited in the same transaction.
func TestPostgresLastAdministratorUnderConcurrency(t *testing.T) {
	st := newPostgresStack(t)
	svc, admin, pool := st.svc, st.admin, st.pool
	ctx := context.Background()
	other, err := svc.Create(ctx, CreateParams{Email: "a2@example.com", Name: "A2", Password: "password123", RoleIDs: adminRoles}, admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	demote := func(target User, actor uuid.UUID) error {
		_, err := svc.Update(ctx, target.ID, UpdateParams{Email: target.Email, Name: target.Name, RoleIDs: employeeRoles, IsActive: true}, actor)
		return err
	}
	var wg sync.WaitGroup
	errs := make([]error, 2)
	wg.Add(2)
	go func() { defer wg.Done(); errs[0] = demote(other, admin.ID) }()
	go func() { defer wg.Done(); errs[1] = demote(admin, other.ID) }()
	wg.Wait()
	ok, last := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, ErrLastAdministrator), errors.Is(err, ErrNotPermitted):
			last++
		default:
			t.Errorf("unexpected error %v", err)
		}
	}
	if ok != 1 || last != 1 {
		t.Fatalf("results %v: want one demotion and one refusal", errs)
	}
	var admins, events int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM access.grants g JOIN identity.users u ON u.id = g.principal_id
		WHERE g.role_id = $1 AND u.active AND u.deleted_at IS NULL`, role.AdminID).Scan(&admins); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE event = $1`, EventRolesChanged).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if admins != 1 || events != 1 {
		t.Errorf("administrators left %d, roles_changed events %d; want 1 and 1", admins, events)
	}
}

func TestPostgresUnknownRole(t *testing.T) {
	svc, admin := newPostgresService(t)
	_, err := svc.Create(context.Background(), CreateParams{Email: "x@example.com", Name: "X", Password: "password123", RoleIDs: []uuid.UUID{uuid.New()}}, admin.ID)
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid", err)
	}
}
