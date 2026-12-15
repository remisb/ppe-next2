package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/remisb/muxstack/middleware"
	"golang.org/x/crypto/bcrypt"

	accessmod "github.com/remisb/foundation/access"
	foundationfiles "github.com/remisb/foundation/files"
	"github.com/remisb/foundation/identity"
	"github.com/remisb/foundation/identity/identitytest"
	"github.com/remisb/foundation/kit"
	"github.com/remisb/foundation/launcher"
	"github.com/remisb/foundation/launcher/launchertest"
	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/competence/qualification"
	"github.com/remisb/ppe-next2/internal/competence/topology"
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
	"github.com/remisb/ppe-next2/internal/personnel/document"
	"github.com/remisb/ppe-next2/internal/personnel/scan"
	"github.com/remisb/ppe-next2/internal/security"
	"github.com/remisb/ppe-next2/internal/system"
	"github.com/remisb/ppe-next2/internal/usage"
	vaultdoc "github.com/remisb/ppe-next2/internal/vault/document"
	vaulttemplate "github.com/remisb/ppe-next2/internal/vault/template"
)

// memRepo is an in-memory user.Repository for exercising the HTTP layer:
// PPE's rows, with identity's side (the email, password, activity and
// sign-ins) changed through identity over identitytest, and users' roles as
// grants in access (A12-2a), given through role.Grants, as the Postgres
// repository does. Domain behaviour is covered in internal/domain/user.
type memRepo struct {
	mu     sync.Mutex
	users  map[uuid.UUID]user.User
	grants *role.Grants
	ids    *identity.Service
	store  *identitytest.Repository
}

// testPasswordHash is a bcrypt hash of the tests' password123 at bcrypt's
// lowest cost, made once: identity would hash each new user's at cost 10,
// which hundreds of test users would feel. It checks as any bcrypt hash does.
var testPasswordHash = sync.OnceValue(func() string {
	h, err := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.MinCost)
	if err != nil {
		panic(err)
	}
	return string(h)
})

// actingAs is the system naming actor, as the Postgres repository passes it.
func actingAs(actor uuid.UUID) kit.Principal {
	return kit.Principal{Kind: kit.PrincipalSystem, UserID: actor, Tenant: kit.DefaultTenant}
}

// identityErr maps identity's refusals as the Postgres repository does.
func identityErr(err error) error {
	switch {
	case errors.Is(err, identity.ErrEmailTaken):
		return user.ErrEmailTaken
	case errors.Is(err, identity.ErrUserNotFound):
		return user.ErrNotFound
	case errors.Is(err, identity.ErrWrongPassword):
		return fmt.Errorf("%w: current_password is incorrect", user.ErrInvalid)
	case errors.Is(err, identity.ErrWeakPassword):
		return fmt.Errorf("%w: password must be 8 to 72 bytes, and not your email", user.ErrInvalid)
	}
	return roleErr(err)
}

// roleErr maps the role package's refusals as user.PostgresRepository does.
func roleErr(err error) error {
	switch {
	case errors.Is(err, role.ErrLastGuardian):
		return user.ErrLastAdministrator
	case errors.Is(err, role.ErrNotPermitted):
		return user.ErrNotPermitted
	}
	return err
}

func (m *memRepo) Create(ctx context.Context, u user.User, password string, _ audit.Event) error {
	m.mu.Lock()
	for _, x := range m.users {
		if x.DeletedAt == nil && strings.EqualFold(x.Email, u.Email) {
			m.mu.Unlock()
			return user.ErrEmailTaken
		}
	}
	m.users[u.ID] = u
	m.mu.Unlock()
	in := identity.CreateUserParams{ID: u.ID, Email: u.Email, Name: u.Name, Locale: u.Language, Password: password}
	fast := password == "password123"
	if fast {
		in.Password = ""
	}
	if _, err := m.ids.CreateUserIn(ctx, nil, actingAs(u.CreatedByUserID), in); err != nil {
		return identityErr(err)
	}
	if fast {
		m.store.SetHash(u.ID, testPasswordHash())
	}
	if u.CreatedByUserID == u.ID {
		return roleErr(m.grants.Bootstrap(ctx, nil, u.ID, u.RoleIDs))
	}
	return roleErr(m.grants.SetRoles(ctx, nil, u.CreatedByUserID, u.ID, u.RoleIDs))
}

func (m *memRepo) Get(_ context.Context, id uuid.UUID) (user.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[id]
	if !ok || u.DeletedAt != nil {
		return user.User{}, user.ErrNotFound
	}
	return m.withSecondFactor(u), nil
}

// withSecondFactor is u with identity's word on their authenticator, as the
// Postgres repository reads it (identity.totp, confirmed).
func (m *memRepo) withSecondFactor(u user.User) user.User {
	if iu, err := m.store.User(context.Background(), u.ID); err == nil {
		u.SecondFactor = iu.MFA
	}
	return u
}

func (m *memRepo) ByEmail(_ context.Context, email string) (user.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, u := range m.users {
		if u.DeletedAt == nil && strings.EqualFold(u.Email, email) {
			return m.withSecondFactor(u), nil
		}
	}
	return user.User{}, user.ErrNotFound
}

func (m *memRepo) List(_ context.Context) ([]user.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]user.User, 0)
	for _, u := range m.users {
		if u.DeletedAt == nil {
			out = append(out, m.withSecondFactor(u))
		}
	}
	return out, nil
}

func (m *memRepo) Update(ctx context.Context, u user.User, guard uuid.UUID, _ []audit.Event) error {
	m.mu.Lock()
	x, ok := m.users[u.ID]
	if !ok || x.DeletedAt != nil {
		m.mu.Unlock()
		return user.ErrNotFound
	}
	m.users[u.ID] = u
	m.mu.Unlock()
	in := identity.UpdateUserParams{Email: &u.Email, Name: &u.Name}
	if x.IsActive != u.IsActive {
		in.Active = &u.IsActive
	}
	if _, err := m.ids.UpdateUserIn(ctx, nil, actingAs(u.UpdatedByUserID), u.ID, in); err != nil {
		m.mu.Lock()
		m.users[u.ID] = x
		m.mu.Unlock()
		return identityErr(err)
	}
	if err := roleErr(m.grants.SetRoles(ctx, nil, u.UpdatedByUserID, u.ID, u.RoleIDs)); err != nil {
		m.mu.Lock()
		m.users[u.ID] = x
		m.mu.Unlock()
		return err
	}
	if !u.IsActive && guard != uuid.Nil {
		if err := roleErr(m.grants.KeepsGuard(ctx, nil, u.ID)); err != nil {
			m.mu.Lock()
			m.users[u.ID] = x
			m.mu.Unlock()
			return err
		}
	}
	return nil
}

func (m *memRepo) SetPassword(ctx context.Context, id uuid.UUID, password string, _ time.Time, by uuid.UUID, _ audit.Event) error {
	return identityErr(m.ids.SetPasswordIn(ctx, nil, actingAs(by), id, password))
}

func (m *memRepo) ResetSecondFactor(ctx context.Context, id uuid.UUID, _ time.Time, by uuid.UUID, _ audit.Event) error {
	return identityErr(m.ids.ResetTOTPIn(ctx, nil, actingAs(by), id))
}

func (m *memRepo) ChangePassword(ctx context.Context, self, keep uuid.UUID, current, next string, _ time.Time, _ audit.Event) error {
	p := kit.Principal{Kind: kit.PrincipalUser, ID: self, UserID: self, Tenant: kit.DefaultTenant, SessionID: keep}
	return identityErr(m.ids.ChangePasswordIn(ctx, nil, p, current, next))
}

func (m *memRepo) SetLanguage(_ context.Context, id uuid.UUID, lang string, at time.Time, by uuid.UUID, _ audit.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[id]
	if !ok || u.DeletedAt != nil {
		return user.ErrNotFound
	}
	u.Language, u.UpdatedAt, u.UpdatedByUserID = lang, at, by
	m.users[id] = u
	return nil
}

func (m *memRepo) Delete(ctx context.Context, id uuid.UUID, at time.Time, by uuid.UUID, guard uuid.UUID, _ audit.Event) error {
	if guard != uuid.Nil {
		if err := roleErr(m.grants.KeepsGuard(ctx, nil, id)); err != nil {
			return err
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[id]
	if !ok || u.DeletedAt != nil {
		return user.ErrNotFound
	}
	if err := m.ids.DeleteUserIn(ctx, nil, actingAs(by), id); err != nil {
		return identityErr(err)
	}
	u.DeletedAt, u.DeletedByUserID = &at, &by
	m.users[id] = u
	return nil
}

// setRoleIDs makes ids user id's roles as stored, beside their grants.
func (m *memRepo) setRoleIDs(id uuid.UUID, ids ...uuid.UUID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.users[id]
	u.RoleIDs = ids
	m.users[id] = u
}

// memPrincipals is access's Principals over memRepo: who is active, and who
// still exists.
type memPrincipals struct{ users *memRepo }

func (p memPrincipals) Active(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	return p.users.where(ids, func(u user.User) bool { return u.IsActive && u.DeletedAt == nil }), nil
}

func (p memPrincipals) Live(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	return p.users.where(ids, func(u user.User) bool { return u.DeletedAt == nil }), nil
}

func (m *memRepo) where(ids []uuid.UUID, ok func(user.User) bool) map[uuid.UUID]bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[uuid.UUID]bool{}
	for _, id := range ids {
		if u, found := m.users[id]; found && ok(u) {
			out[id] = true
		}
	}
	return out
}

// memSystem is an in-memory system.Store keeping the errors recorded, so the
// HTTP tests see what the middleware puts on the error list. Folding and the
// database's figures are the Postgres tests'.
type memSystem struct {
	mu     sync.Mutex
	errors []system.ErrorEvent
	upkeep *system.UpkeepRun
}

func (m *memSystem) RecordUpkeep(_ context.Context, run system.UpkeepRun, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.upkeep = &run
	return nil
}

func (m *memSystem) LastUpkeep(context.Context) (system.UpkeepRun, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.upkeep == nil {
		return system.UpkeepRun{}, false, nil
	}
	return *m.upkeep, true, nil
}

func (m *memSystem) RecordError(_ context.Context, ev system.ErrorEvent, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.errors = append(m.errors, ev)
	return nil
}

func (m *memSystem) recorded() []system.ErrorEvent {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.errors)
}

func (m *memSystem) ListErrors(context.Context, system.ErrorQuery) ([]system.ErrorEvent, error) {
	return nil, nil
}
func (m *memSystem) NewErrorKinds(context.Context, time.Time) (int, error) { return 0, nil }
func (m *memSystem) CountErrors(context.Context) (map[system.Kind]int, error) {
	return map[system.Kind]int{system.KindServer: 0, system.KindPanic: 0, system.KindClient: 0}, nil
}
func (m *memSystem) PurgeErrors(context.Context, time.Time) (int64, error) { return 0, nil }
func (m *memSystem) SampleSize(context.Context, time.Time) error           { return nil }
func (m *memSystem) Database(context.Context, time.Time) (system.Database, error) {
	return system.Database{Connections: map[string]int{}, Tables: []system.Table{}}, nil
}

// memUsage records nothing and reports an empty Usage screen.
type memUsage struct{}

func (memUsage) RecordActivity(context.Context, time.Time, uuid.UUID, string) error { return nil }
func (memUsage) PurgeActivity(context.Context, time.Time) (int64, error)            { return 0, nil }
func (memUsage) SampleQuality(context.Context, usage.Quality) error                 { return nil }
func (memUsage) Read(context.Context, usage.Window) (usage.Report, error)           { return usage.Report{}, nil }

// memSecurity is an in-memory security.Store. Its reads for the Security
// screen find nothing: the Postgres tests cover them. identity writes the
// security log (identitytest's in these tests: testAPI.kinds).
type memSecurity struct{}

func (m *memSecurity) List(context.Context, security.Query) ([]security.Entry, error) {
	return nil, nil
}

func (m *memSecurity) LiveSessions(context.Context, time.Time) ([]security.LiveSession, error) {
	return nil, nil
}
func (m *memSecurity) Review(context.Context, time.Time) (security.ReviewData, error) {
	return security.ReviewData{}, nil
}
func (m *memSecurity) Reviewed(context.Context, audit.Event) error { return nil }
func (m *memSecurity) Summary(context.Context, time.Time, time.Time) (security.Summary, error) {
	return security.Summary{}, nil
}
func (m *memSecurity) Purge(context.Context, time.Time) (int64, error) {
	return 0, nil
}

// stubEmployees and stubCatalogue satisfy their repositories for tests that
// only exercise routing and authorization: reads find nothing, writes succeed.
// stubPhotos satisfies employeephoto.Repository: every employee is unknown.
type stubPhotos struct{}

func (stubPhotos) List(context.Context, uuid.UUID) ([]employeephoto.Photo, error) {
	return nil, employeephoto.ErrEmployeeNotFound
}
func (stubPhotos) Photo(context.Context, uuid.UUID, uuid.UUID) (employeephoto.Photo, error) {
	return employeephoto.Photo{}, employeephoto.ErrNotFound
}
func (stubPhotos) Apply(context.Context, uuid.UUID, employeephoto.Change) error {
	return employeephoto.ErrEmployeeNotFound
}

type stubEmployees struct{}

func (stubEmployees) Create(context.Context, employee.Employee, []audit.Event) error { return nil }
func (stubEmployees) Employments(context.Context, uuid.UUID) ([]employee.Employment, error) {
	return []employee.Employment{}, nil
}
func (stubEmployees) UpdateEmployments(context.Context, uuid.UUID, employee.EmploymentMutation) (employee.Employee, error) {
	return employee.Employee{}, employee.ErrNotFound
}
func (stubEmployees) Get(context.Context, uuid.UUID) (employee.Employee, error) {
	return employee.Employee{}, employee.ErrNotFound
}
func (stubEmployees) List(context.Context) ([]employee.Employee, error) {
	return []employee.Employee{}, nil
}
func (stubEmployees) SearchByName(context.Context, string, int) ([]employee.Employee, error) {
	return []employee.Employee{}, nil
}
func (stubEmployees) Update(context.Context, uuid.UUID, employee.Mutation) (employee.Employee, error) {
	return employee.Employee{}, employee.ErrNotFound
}
func (stubEmployees) IDByCode(context.Context, string) (uuid.UUID, bool, error) {
	return uuid.Nil, false, nil
}
func (stubEmployees) DistinctPairs(context.Context) (map[[2]uuid.UUID]bool, error) {
	return map[[2]uuid.UUID]bool{}, nil
}
func (stubEmployees) MarkDistinct(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, time.Time, []audit.Event) error {
	return employee.ErrNotFound
}
func (stubEmployees) MergeContents(context.Context, uuid.UUID, uuid.UUID) (employee.Employee, employee.Employee, employee.MergeContents, error) {
	return employee.Employee{}, employee.Employee{}, employee.MergeContents{}, employee.ErrNotFound
}
func (stubEmployees) Merge(context.Context, uuid.UUID, uuid.UUID, employee.MergeMutation) (employee.Employee, error) {
	return employee.Employee{}, employee.ErrNotFound
}
func (stubEmployees) MergedInto(context.Context, uuid.UUID) (uuid.UUID, bool, error) {
	return uuid.Nil, false, nil
}
func (stubEmployees) MergedFrom(context.Context, uuid.UUID) ([]uuid.UUID, error) {
	return []uuid.UUID{}, nil
}

type stubCatalogue struct{}

func (stubCatalogue) Create(_ context.Context, i catalogue.Item, _ *audit.Event) (catalogue.Item, error) {
	return i, nil
}
func (stubCatalogue) Get(context.Context, uuid.UUID) (catalogue.Item, error) {
	return catalogue.Item{}, catalogue.ErrNotFound
}
func (stubCatalogue) List(context.Context) ([]catalogue.Item, error) { return []catalogue.Item{}, nil }
func (stubCatalogue) ListActive(context.Context) ([]catalogue.Item, error) {
	return []catalogue.Item{}, nil
}
func (stubCatalogue) PriceHistory(context.Context, uuid.UUID) ([]catalogue.PriceEntry, error) {
	return []catalogue.PriceEntry{}, nil
}
func (stubCatalogue) Update(context.Context, uuid.UUID, catalogue.Mutation) (catalogue.Item, error) {
	return catalogue.Item{}, catalogue.ErrNotFound
}
func (stubCatalogue) Reorder(context.Context, catalogue.OrderMutation) ([]catalogue.Item, error) {
	return nil, catalogue.ErrNotFound
}
func (stubCatalogue) Pictures(context.Context) ([]catalogue.Picture, error) {
	return []catalogue.Picture{}, nil
}
func (stubCatalogue) UpdatePicture(context.Context, catalogue.Icon, catalogue.PictureMutation) (catalogue.Picture, error) {
	return catalogue.Picture{}, catalogue.ErrPictureNotFound
}

type stubSuppliers struct{}

type stubCompanies struct{}

func (stubCompanies) Create(_ context.Context, c company.Company, _ audit.Event) (company.Company, error) {
	return c, nil
}
func (stubCompanies) Get(context.Context, uuid.UUID) (company.Company, error) {
	return company.Company{}, company.ErrNotFound
}
func (stubCompanies) Default(context.Context) (company.Company, error) {
	return company.Company{}, company.ErrNotFound
}
func (stubCompanies) List(context.Context) ([]company.Company, error) {
	return []company.Company{}, nil
}
func (stubCompanies) Update(context.Context, uuid.UUID, company.Mutation) (company.Company, error) {
	return company.Company{}, company.ErrNotFound
}
func (stubCompanies) MakeDefault(context.Context, uuid.UUID, func(company.Company, *company.Company) (company.Company, []audit.Event, error)) (company.Company, error) {
	return company.Company{}, company.ErrNotFound
}

func (stubSuppliers) Create(_ context.Context, s supplier.Supplier, _ audit.Event) (supplier.Supplier, error) {
	return s, nil
}
func (stubSuppliers) Get(context.Context, uuid.UUID) (supplier.Supplier, error) {
	return supplier.Supplier{}, supplier.ErrNotFound
}
func (stubSuppliers) List(context.Context) ([]supplier.Supplier, error) {
	return []supplier.Supplier{}, nil
}
func (stubSuppliers) Update(context.Context, uuid.UUID, supplier.Mutation) (supplier.Supplier, error) {
	return supplier.Supplier{}, supplier.ErrNotFound
}

// stubAudit is an empty trail with no seals; it keeps the events written to
// it (an export's record).
type stubAudit struct{ written *[]audit.Event }

func (stubAudit) List(context.Context, audit.Query) ([]audit.Entry, error) { return nil, nil }
func (s stubAudit) Insert(_ context.Context, ev audit.Event) error {
	if s.written != nil {
		*s.written = append(*s.written, ev)
	}
	return nil
}
func (stubAudit) EachRow(context.Context, time.Time, time.Time, func(audit.Row) error) error {
	return nil
}
func (stubAudit) FirstEventAt(context.Context) (*time.Time, error) { return nil, nil }
func (stubAudit) Seals(context.Context) ([]audit.Seal, error)      { return nil, nil }
func (stubAudit) AddSeal(context.Context, audit.Seal) error        { return nil }
func (stubAudit) Stamps(context.Context) ([]audit.Stamp, error)    { return nil, nil }
func (stubAudit) AddStamp(context.Context, audit.Stamp) error      { return nil }
func (stubAudit) Purges(context.Context) ([]audit.Purge, error)    { return nil, nil }
func (stubAudit) Purge(_ context.Context, p audit.Purge, _ func(int64) (audit.Event, error)) (audit.Purge, error) {
	return p, nil
}

type stubItemSets struct{}

func (stubItemSets) Create(context.Context, itemset.ItemSet, audit.Event) error { return nil }
func (stubItemSets) Get(context.Context, uuid.UUID) (itemset.ItemSet, error) {
	return itemset.ItemSet{}, itemset.ErrNotFound
}
func (stubItemSets) List(context.Context) ([]itemset.ItemSet, error) { return []itemset.ItemSet{}, nil }
func (stubItemSets) ListActive(context.Context) ([]itemset.ItemSet, error) {
	return []itemset.ItemSet{}, nil
}
func (stubItemSets) Update(context.Context, uuid.UUID, itemset.Mutation) (itemset.ItemSet, error) {
	return itemset.ItemSet{}, itemset.ErrNotFound
}

type stubOrders struct{}

func (stubOrders) Create(context.Context, uuid.UUID, []uuid.UUID, uuid.UUID, order.Build) (order.Order, error) {
	return order.Order{}, order.ErrEmployeeNotFound
}
func (stubOrders) Get(context.Context, uuid.UUID) (order.Order, error) {
	return order.Order{}, order.ErrNotFound
}
func (stubOrders) List(context.Context, order.ListFilter) ([]order.Order, int, error) {
	return []order.Order{}, 0, nil
}
func (stubOrders) CreateLink(context.Context, uuid.UUID, order.LinkFunc) error {
	return order.ErrNotFound
}
func (stubOrders) LatestLink(context.Context, uuid.UUID) (*order.Confirmation, error) {
	return nil, nil
}
func (stubOrders) LinkByHash(context.Context, string) (order.Confirmation, error) {
	return order.Confirmation{}, order.ErrLinkExpired
}
func (stubOrders) LinkOpened(context.Context, uuid.UUID, time.Time, audit.Event) error { return nil }
func (stubOrders) Confirm(context.Context, uuid.UUID, *uuid.UUID, uuid.UUID, order.ConfirmFunc) (order.Order, error) {
	return order.Order{}, order.ErrNotFound
}
func (stubOrders) Delete(context.Context, uuid.UUID, order.DeleteFunc) error {
	return order.ErrNotFound
}
func (stubOrders) ConfirmedFor(context.Context, uuid.UUID) (order.Confirmation, error) {
	return order.Confirmation{}, order.ErrNotFound
}
func (stubOrders) GivenSince(context.Context, time.Time) ([]uuid.UUID, error) { return nil, nil }

// stubAssets is an empty register: every asset is missing.
type stubAssets struct{}

func (stubAssets) Create(context.Context, asset.Asset, *asset.Bump, audit.Event) error { return nil }
func (stubAssets) Record(context.Context, audit.Event) error                           { return nil }
func (stubAssets) StoredForm(context.Context, uuid.UUID) (asset.Asset, asset.Assignment, error) {
	return asset.Asset{}, asset.Assignment{}, asset.ErrNotFound
}
func (stubAssets) FormsSince(context.Context, time.Time) ([]uuid.UUID, error) { return nil, nil }
func (stubAssets) Get(context.Context, uuid.UUID) (asset.Record, error) {
	return asset.Record{}, asset.ErrNotFound
}
func (stubAssets) Assignments(context.Context, uuid.UUID) ([]asset.Assignment, error) {
	return []asset.Assignment{}, nil
}
func (stubAssets) List(context.Context, asset.ListFilter) ([]asset.Record, int, error) {
	return []asset.Record{}, 0, nil
}
func (stubAssets) Summary(context.Context, asset.Kind) (asset.Summary, error) {
	return asset.Summary{}, nil
}
func (stubAssets) ByNumber(context.Context, string, []asset.Kind, int) ([]asset.Record, error) {
	return []asset.Record{}, nil
}
func (stubAssets) ByEmployee(context.Context, uuid.UUID) ([]asset.Held, error) {
	return []asset.Held{}, nil
}
func (stubAssets) Employee(context.Context, uuid.UUID) (asset.EmployeeView, error) {
	return asset.EmployeeView{}, asset.ErrEmployeeNotFound
}
func (stubAssets) LastNumber(context.Context, string) (int64, error)        { return 0, nil }
func (stubAssets) ImportSIMs(context.Context, []asset.Imported, bool) error { return nil }
func (stubAssets) NumberOwner(context.Context, string) (uuid.UUID, error) {
	return uuid.Nil, asset.ErrNotFound
}
func (stubAssets) SIMOwner(context.Context, string) (uuid.UUID, error) {
	return uuid.Nil, asset.ErrNotFound
}
func (stubAssets) SIMOwners(context.Context, []string) (map[string]uuid.UUID, error) {
	return map[string]uuid.UUID{}, nil
}
func (stubAssets) SIMCodes(context.Context, uuid.UUID) (asset.SealedCodes, error) {
	return asset.SealedCodes{}, asset.ErrNoSIMCodes
}
func (stubAssets) PutSIMCodes(context.Context, asset.SealedCodes, audit.Event) error { return nil }
func (stubAssets) SIMCodesNotUnder(context.Context, int16, uuid.UUID, int) ([]asset.SealedCodes, error) {
	return []asset.SealedCodes{}, nil
}
func (stubAssets) ResealSIMCodes(context.Context, asset.SealedCodes, []byte) (bool, error) {
	return false, nil
}
func (stubAssets) DeleteSIMCodes(context.Context, uuid.UUID, audit.Event) error {
	return asset.ErrNoSIMCodes
}
func (stubAssets) Update(context.Context, uuid.UUID, asset.Mutation) (asset.Record, error) {
	return asset.Record{}, asset.ErrNotFound
}
func (stubAssets) Give(context.Context, uuid.UUID, uuid.UUID, asset.GiveFunc) (asset.Assignment, error) {
	return asset.Assignment{}, asset.ErrNotFound
}
func (stubAssets) UpdateOpen(context.Context, uuid.UUID, asset.OpenMutation) (asset.Assignment, error) {
	return asset.Assignment{}, asset.ErrNotFound
}

type stubDashboard struct{}

func (stubDashboard) ReadSetup(context.Context) (dashboard.Setup, error) {
	return dashboard.Setup{}, nil
}
func (stubDashboard) Read(context.Context, dashboard.Window) (dashboard.Overview, error) {
	return dashboard.Overview{}, nil
}
func (stubDashboard) ReadEmployee(context.Context, dashboard.EmployeeWindow) (dashboard.EmployeeOverview, error) {
	return dashboard.EmployeeOverview{}, nil
}
func (stubDashboard) ReadManager(context.Context, dashboard.ManagerWindow) (dashboard.ManagerFigures, error) {
	return dashboard.ManagerFigures{}, nil
}
func (stubDashboard) ReadReplacements(context.Context, time.Time, time.Time, int) (dashboard.Replacements, error) {
	return dashboard.Replacements{}, nil
}

// stubSettings keeps the settings in memory: the policy test only needs a
// repository that answers.
type stubSettings struct{ cur settings.Settings }

func (s *stubSettings) Get(context.Context) (settings.Settings, error) { return s.cur, nil }
func (s *stubSettings) Update(_ context.Context, m settings.Mutation) (settings.Settings, error) {
	next, _, err := m(s.cur)
	if err == nil {
		s.cur = next
	}
	return next, err
}

// stubTemplates has no saved template: each reads as its default.
type stubTemplates struct{}

func (stubTemplates) List(context.Context) ([]mailtemplate.Template, error) { return nil, nil }
func (stubTemplates) Get(_ context.Context, key string) (mailtemplate.Template, error) {
	return mailtemplate.Template{Key: key}, nil
}
func (stubTemplates) Update(_ context.Context, key string, m mailtemplate.Mutation) (mailtemplate.Template, error) {
	next, _, err := m(mailtemplate.Template{Key: key})
	return next, err
}

// testLauncher is App Launcher over repo, publishing to a folder of the
// test's own, its apps origin appsURL: the in-memory repository has no
// transactions, so its events are kept by a memory auditor; the database's
// go on the audit trail.
func testLauncher(t *testing.T, repo launcher.Repository, authz kit.Authorizer, users *user.Service, appsURL string) *launcher.Service {
	t.Helper()
	store, err := foundationfiles.Open("file://"+t.TempDir(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	var auditor kit.Auditor = audit.Auditor{}
	if _, ok := repo.(*launchertest.Repository); ok {
		auditor = &memAuditor{}
	}
	svc, err := newLauncher(repo, authz, auditor, users, store, appsURL, kit.SystemClock())
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

// memAuditor keeps the events recorded, transaction or not.
type memAuditor struct {
	mu     sync.Mutex
	events []kit.Event
}

func (m *memAuditor) Record(_ context.Context, _ pgx.Tx, evs ...kit.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = append(m.events, evs...)
	return nil
}

type stubBackups struct{}

func (stubBackups) Read(context.Context, int) (backup.Status, error) { return backup.Status{}, nil }

var testLogger = slog.New(slog.NewTextHandler(io.Discard, nil))

func testConfig() config {
	return config{
		LoginRateLimit: 100, LoginRateInterval: time.Minute, RequestTimeout: 5 * time.Second, OrgTimezone: "Europe/Vilnius", PublicBaseURL: "https://work.example.com",
		AuthKey: testSecret, SIMCodesKey: testCodesKey, MFAKey: testMFAKey, MFAKeyID: 1, SessionMaxAge: 12 * time.Hour, SessionKeepMaxAge: 30 * 24 * time.Hour, SessionKeepIdle: 14 * 24 * time.Hour, RecentSignIn: 12 * time.Hour,
	}
}

type testAPI struct {
	handler http.Handler
	svc     services
	admin   user.User
	// ids is identity's store in memory (newTestAPI); newPostgresAPI's is the
	// database's identity schema.
	ids    *identitytest.Repository
	errors *memSystem
	// files is the vault's store, in the Postgres tests.
	files files.Store
	// mem is access's repository in memory (newTestAPI); pool the database
	// as its owner (newPostgresAPI). The token helpers make roles in one.
	mem   *roletest.MemAccess
	pool  *pgxpool.Pool
	users *memRepo // newTestAPI's users, whose RoleIDs follow their grants
	// mfa are the authenticators login's helper set up, by email
	// (secondFactor).
	mfa map[string]*testAuthenticator
}

func newTestAPI(t *testing.T) *testAPI {
	t.Helper()
	return newTestAPIWith(t, testConfig())
}

// newTestAPIWith is newTestAPI under cfg: with an AppsURL, identity hands
// app tokens to the published apps App Launcher's code tiles list (A15-2).
func newTestAPIWith(t *testing.T, cfg config) *testAPI {
	t.Helper()
	errs := &memSystem{}
	sec := security.NewService(&memSecurity{}, securityConfig(testConfig()))
	idRepo := identitytest.New(kit.SystemClock())
	userRepo := &memRepo{users: map[uuid.UUID]user.User{}, store: idRepo}
	acc, mem, err := roletest.NewMemAccess(memPrincipals{userRepo}, authorization())
	if err != nil {
		t.Fatal(err)
	}
	userRepo.grants = role.NewGrants(acc, time.Now)
	appsPort := &launcherApps{}
	var apps identity.Apps
	if cfg.AppsURL != "" {
		apps = appsPort
	}
	ids, err := newIdentity(idRepo, idRepo.Links(), apps, acc, userRepo.grants, sec.EmailHash, cfg, time.UTC, kit.SystemClock())
	if err != nil {
		t.Fatal(err)
	}
	userRepo.ids = ids
	roles := role.NewService(role.NewAccessRepository(acc, time.Now))
	users := user.NewService(userRepo, user.WithRoles(roles), user.WithGuardRole(role.AdminID))
	admin, err := users.Bootstrap(context.Background(), "admin@example.com", "Admin", "password123", []uuid.UUID{role.AdminID})
	if err != nil {
		t.Fatal(err)
	}
	svc := newServices(time.UTC, time.Hour, 0, ids, sec, roles, acc, users, stubEmployees{}, stubPhotos{}, stubCatalogue{}, stubSuppliers{}, stubCompanies{}, stubItemSets{}, stubOrders{}, stubAssets{}, nil, testCodes(t), stubDashboard{}, &stubSettings{}, stubTemplates{}, stubBackups{}, stubAudit{}, errs, memUsage{}, nil)
	svc.ready = stubReady{}
	svc.documents = document.NewService(stubDocuments{}, document.Keys{}, nil)
	svc.scans = scan.NewService(nil, document.Keys{}, nil)
	svc.docTemplates = vaulttemplate.NewService(stubDocTemplates{})
	svc.topology = topology.NewService(&stubTopology{})
	if err := svc.topology.EnsureSeeded(context.Background()); err != nil {
		t.Fatal(err)
	}
	svc.qualifications = qualification.NewService(stubQualifications{}, svc.topology)
	svc.vault = vaultdoc.NewService(stubVault{}, vaultSubjects{})
	svc.shares = share.NewService(nil)
	svc.ai = newTestAI()
	svc.launcher = testLauncher(t, launchertest.New(), acc, users, launcherAppsURL(cfg))
	if err := svc.launcher.EnsureDefaults(context.Background()); err != nil {
		t.Fatal(err)
	}
	appsPort.svc = svc.launcher
	return &testAPI{handler: routes(cfg, svc, kit.SystemClock(), testLogger), svc: svc, admin: admin, ids: idRepo, errors: errs, mem: mem, users: userRepo}
}

// userWith adds a user holding the built-in roles named by keys and signs them in.
func (a *testAPI) userWith(t *testing.T, keys ...string) (user.User, string) {
	t.Helper()
	ids := make([]uuid.UUID, len(keys))
	for i, k := range keys {
		ids[i] = role.BuiltinID(k)
	}
	u, err := a.svc.users.Create(context.Background(), user.CreateParams{
		Email: uuid.NewString()[:8] + "@example.com", Name: "U", Password: "password123", RoleIDs: ids,
	}, a.admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	return u, a.signIn(t, u)
}

// signIn starts a session for u, as login would, and returns its session
// token, which do sends as the session cookie. The session is written
// straight into identity's store, without the password (bcrypt would slow
// hundreds of tests); login itself is tested in auth-routes_test.go.
func (a *testAPI) signIn(t *testing.T, u user.User) string {
	t.Helper()
	_, raw := a.startSession(t, u.ID)
	return raw
}

// startSession is a sign-in of user's kept signed in, live from now, in
// identity's store (identitytest's, or the database's), and its session
// token: identity keeps a token's SHA-256, as PPE did (migration 0079 copies
// them).
func (a *testAPI) startSession(t *testing.T, userID uuid.UUID) (identity.Session, string) {
	t.Helper()
	return a.startSessionAt(t, userID, time.Now())
}

// startSessionAt is startSession whose password was entered at authAt.
func (a *testAPI) startSessionAt(t *testing.T, userID uuid.UUID, authAt time.Time) (identity.Session, string) {
	t.Helper()
	raw := uuid.NewString() + uuid.NewString()
	hash := sha256.Sum256([]byte(raw))
	now := time.Now().UTC().Truncate(time.Microsecond)
	authAt = authAt.UTC().Truncate(time.Microsecond)
	s := identity.Session{
		ID: uuid.New(), UserID: userID, KeepSignedIn: true, CreatedAt: now, AuthenticatedAt: authAt,
		AAL: kit.AAL1, AMR: []string{"pwd"}, LastUsedAt: now,
		IdleExpiresAt: now.Add(14 * 24 * time.Hour), ExpiresAt: now.Add(30 * 24 * time.Hour),
	}
	switch {
	case a.ids != nil:
		a.ids.PutSession(s)
		a.ids.SetSessionToken(s.ID, hash[:])
	case a.pool != nil:
		if _, err := a.pool.Exec(context.Background(), `
			INSERT INTO identity.sessions (id, token_hash, user_id, keep_signed_in, created_at, authenticated_at, aal, amr,
				last_used_at, idle_expires_at, expires_at)
			VALUES ($1, $2, $3, true, $4, $7, 1, '{pwd}', $4, $5, $6)`,
			s.ID, hash[:], userID, now, s.IdleExpiresAt, s.ExpiresAt, authAt); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatal("startSession: no identity store")
	}
	return s, raw
}

// kinds are the security log's events so far, oldest first, as
// "kind:reason" ("kind" when it has none).
func (a *testAPI) kinds(t *testing.T) []string {
	t.Helper()
	var out []string
	switch {
	case a.ids != nil:
		for _, k := range a.ids.Kinds() {
			out = append(out, strings.TrimSuffix(k, ":"))
		}
	case a.pool != nil:
		rows, err := a.pool.Query(context.Background(), `SELECT kind || CASE WHEN reason = '' THEN '' ELSE ':' || reason END
			FROM identity.auth_events ORDER BY at, id`)
		if err != nil {
			t.Fatal(err)
		}
		if out, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// tokenWith returns a token for a new user whose one role grants exactly
// perms: since A12-2b a request's permissions are its user's grants, never
// the token's claim.
func (a *testAPI) tokenWith(t *testing.T, perms ...role.Permission) string {
	t.Helper()
	return a.tokenWithKeys(t, role.Strings(perms)...)
}

// tokenWithKeys is tokenWith with a role of exactly keys, any strings: a key
// the catalogue does not know (one from before A11-1) grants nothing.
func (a *testAPI) tokenWithKeys(t *testing.T, keys ...string) string {
	t.Helper()
	ctx := context.Background()
	u, err := a.svc.users.Create(ctx, user.CreateParams{
		Email: uuid.NewString()[:8] + "@example.com", Name: "Granted", Password: "password123", RoleIDs: []uuid.UUID{role.EmployeeID},
	}, a.admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	a.grantExactly(t, u, keys...)
	return a.signIn(t, u)
}

// grantExactly makes keys u's only permissions: a role of them, written
// straight into access (no requirement checked), u's other roles taken.
func (a *testAPI) grantExactly(t *testing.T, u user.User, keys ...string) {
	t.Helper()
	ctx := context.Background()
	id := uuid.New()
	actions := make([]kit.Action, len(keys))
	for i, k := range keys {
		actions[i] = kit.Action(k)
	}
	switch {
	case a.mem != nil:
		a.mem.PutRole(accessmod.Role{ID: id, Name: "Exactly " + id.String()[:8], Actions: actions})
		a.mem.Take(u.ID)
		a.mem.Give(u.ID, id)
		a.users.setRoleIDs(u.ID, id) // as userColumns reads them from the grants
	case a.pool != nil:
		if _, err := a.pool.Exec(ctx, `INSERT INTO access.roles (id, name, created_at, updated_at) VALUES ($1, $2, now(), now())`, id, "Exactly "+id.String()[:8]); err != nil {
			t.Fatal(err)
		}
		if _, err := a.pool.Exec(ctx, `INSERT INTO access.role_actions (role_id, action) SELECT $1, unnest($2::text[])`, id, keys); err != nil {
			t.Fatal(err)
		}
		if _, err := a.pool.Exec(ctx, `DELETE FROM access.grants WHERE principal_kind = 'user' AND principal_id = $1`, u.ID); err != nil {
			t.Fatal(err)
		}
		if err := roletest.SeedGrants(ctx, a.pool, u.ID, id); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatal("grantExactly: no access to write to")
	}
}

func (a *testAPI) do(t *testing.T, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, r)
	withSession(req, token)
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return rec
}

// withSession signs req in with session token, as an app does: the session
// cookie (testSessionCookie: testConfig's, over https) and the CSRF header.
// An empty token leaves req signed out. A test whose handler serves plain
// http sends ppe_session itself.
func withSession(req *http.Request, token string) {
	if token == "" {
		return
	}
	req.AddCookie(&http.Cookie{Name: testSessionCookie.name(), Value: token})
	req.Header.Set(csrfHeader, "test")
}

// rule is a route's access: the permission it requires ("" for any signed-in
// user) and who could call it before permissions existed, which the built-in
// roles must keep reproducing (TestSeededRolesKeepPolicy).
type rule struct {
	perm     role.Permission
	audience string
}

// appsToo are the routes any signed-in user may call that admit published
// apps' tokens too (rt.forApps, A15-3b): reads the apps need with no
// permission of their own, each handler checking the capped principal.
var appsToo = map[string]bool{
	"GET /api/v1/settings":              true,
	"GET /api/v1/assets/by-number/{q}":  true,
	"GET /api/v1/employees/{id}":        true,
	"GET /api/v1/employees/by-name/{q}": true,
	"POST /api/v1/client-errors":        true,
}

// policy pins who may call every route. Changing a route's access, or adding
// a route, must change this table: TestRoutePolicy fails otherwise.
var policy = map[string]rule{
	"GET /health":                    {"", "public"},
	"GET /ready":                     {"", "public"},
	"POST /api/v1/auth/login":        {"", "public"},
	"POST /api/v1/auth/totp":         {"", "public"},
	"POST /api/v1/auth/totp/enroll":  {"", "public"},
	"POST /api/v1/auth/totp/confirm": {"", "public"},
	"POST /api/v1/auth/logout":       {"", "public"},
	"POST /api/v1/auth/reauth":       {"", "any"},
	"GET /api/v1/auth/sessions":      {"", "any"},
	"GET /api/v1/auth/session":       {"", "any"},
	"POST /api/v1/auth/session":      {"", "public"},
	// Published apps' sign-in (A15-2): the hand-over is the session's (not
	// signed in, a redirect to App Launcher), the exchange the app's code;
	// the rest an app token's alone (TestAppTokensReachOnlyTheirRoutes).
	"GET /api/v1/apps/authorize":        {"", "public"},
	"POST /api/v1/apps/token":           {"", "public"},
	"GET /api/v1/apps/me":               {"", "apps"},
	"POST /api/v1/apps/token/refresh":   {"", "apps"},
	"DELETE /api/v1/apps/token":         {"", "apps"},
	"DELETE /api/v1/auth/sessions":      {"", "any"},
	"DELETE /api/v1/auth/sessions/{id}": {"", "any"},

	"GET /api/v1/users/me":                    {"", "any"},
	"PUT /api/v1/users/me/password":           {"", "any"},
	"GET /api/v1/users":                       {role.UsersRead, "managers"},
	"GET /api/v1/users/{id}":                  {role.UsersRead, "managers"},
	"GET /api/v1/users/by-email/{email}":      {role.UsersRead, "managers"},
	"POST /api/v1/users":                      {role.UsersManage, "admins"},
	"PUT /api/v1/users/{id}":                  {role.UsersManage, "admins"},
	"PUT /api/v1/users/{id}/password":         {role.UsersManage, "admins"},
	"PUT /api/v1/users/me/language":           {"", "any"},
	"DELETE /api/v1/users/{id}/second-factor": {role.UsersManage, "admins"},
	"DELETE /api/v1/users/{id}":               {role.UsersManage, "admins"},

	"GET /api/v1/permissions":   {role.UsersRead, "managers"},
	"GET /api/v1/roles":         {role.UsersRead, "managers"},
	"GET /api/v1/roles/{id}":    {role.UsersRead, "managers"},
	"POST /api/v1/roles":        {role.RolesManage, "admins"},
	"PUT /api/v1/roles/{id}":    {role.RolesManage, "admins"},
	"DELETE /api/v1/roles/{id}": {role.RolesManage, "admins"},

	"GET /api/v1/employees":                             {"", "any"},
	"GET /api/v1/employees/{id}":                        {"", "any"},
	"GET /api/v1/employees/by-name/{q}":                 {"", "any"},
	"POST /api/v1/employees":                            {role.EmployeeProfilesManage, "staff"},
	"PUT /api/v1/employees/{id}":                        {role.EmployeeProfilesManage, "staff"},
	"POST /api/v1/employees/{id}/employments":           {role.EmployeeProfilesManage, "staff"},
	"PUT /api/v1/employees/{id}/employments/{eid}":      {role.EmployeeProfilesManage, "staff"},
	"POST /api/v1/employees/{id}/employments/{eid}/end": {role.EmployeeProfilesManage, "staff"},
	"DELETE /api/v1/employees/{id}/employments/{eid}":   {role.EmployeeProfilesManage, "staff"},
	"POST /api/v1/employees/{id}/migris":                {role.EmployeeProfilesManage, "staff"},
	"PUT /api/v1/employees/{id}/migris":                 {role.EmployeeProfilesManage, "staff"},
	"PUT /api/v1/employees/{id}/sizes":                  {role.EmployeeSizesManage, "staff"},
	"DELETE /api/v1/employees/{id}":                     {role.EmployeesDelete, "managers"},
	"POST /api/v1/employees/similar":                    {role.EmployeeProfilesManage, "staff"},
	"GET /api/v1/employees/possible-duplicates":         {role.EmployeesMerge, "managers"},
	"POST /api/v1/employees/distinct-pairs":             {role.EmployeesMerge, "managers"},
	"GET /api/v1/employees/{id}/merge/{remove}":         {role.EmployeesMerge, "managers"},
	"POST /api/v1/employees/{id}/merge/{remove}":        {role.EmployeesMerge, "managers"},

	"GET /api/v1/employee-photos/{id}":                   {role.EmployeeProfilesRead, "staff"},
	"POST /api/v1/employee-photos/{id}":                  {"", "staff+personnel"},
	"GET /api/v1/employee-photos/{id}/{photoID}":         {role.EmployeeProfilesRead, "staff"},
	"PUT /api/v1/employee-photos/{id}/{photoID}":         {role.EmployeeProfilesManage, "staff"},
	"PUT /api/v1/employee-photos/{id}/{photoID}/default": {role.EmployeeProfilesManage, "staff"},
	"DELETE /api/v1/employee-photos/{id}/{photoID}":      {role.EmployeeProfilesManage, "staff"},
	"POST /api/v1/employee-photos/{id}/{photoID}/edits":  {role.EmployeeProfilesManage, "staff"},
	// Personnel files (ADR 0007): Personnel Documents alone; the validity line, anyone.
	"POST /api/v1/personnel/documents/check":                    {role.PersonnelDocumentsManage, "personnel"},
	"POST /api/v1/personnel/documents/match":                    {role.PersonnelDocumentsManage, "personnel"},
	"POST /api/v1/personnel/documents":                          {role.PersonnelDocumentsManage, "personnel"},
	"GET /api/v1/personnel/documents/by-employee/{id}":          {role.PersonnelDocumentsRead, "personnel"},
	"GET /api/v1/personnel/documents/by-employee/{id}/validity": {"", "any"},
	"POST /api/v1/personnel/documents/{id}/show":                {role.PersonnelDocumentsRead, "personnel"},
	"POST /api/v1/personnel/documents/{id}/copies/{side}/show":  {role.PersonnelDocumentsRead, "personnel"},
	"PUT /api/v1/personnel/documents/{id}/employee-record":      {role.PersonnelDocumentsManage, "personnel"},
	"DELETE /api/v1/personnel/documents/{id}":                   {role.PersonnelDocumentsManage, "personnel"},
	"GET /api/v1/personnel/subjects/{id}":                       {role.PersonnelDocumentsRead, "personnel"},
	"PUT /api/v1/personnel/subjects/{id}/employment-ended":      {role.PersonnelDocumentsManage, "personnel"},
	"PUT /api/v1/personnel/subjects/{id}/hold":                  {role.PersonnelDocumentsManage, "personnel"},
	"POST /api/v1/personnel/scans":                              {role.PersonnelDocumentsManage, "personnel"},
	"GET /api/v1/personnel/scans":                               {role.PersonnelDocumentsManage, "personnel"},
	"GET /api/v1/personnel/scans/{id}/archive":                  {role.PersonnelDocumentsManage, "personnel"},
	"GET /api/v1/personnel/scans/{id}/pages/{n}":                {role.PersonnelDocumentsManage, "personnel"},
	"DELETE /api/v1/personnel/scans/{id}":                       {role.PersonnelDocumentsManage, "personnel"},

	"GET /api/v1/catalogue":                    {"", "any"},
	"GET /api/v1/catalogue/active":             {"", "any"},
	"GET /api/v1/catalogue/pictures":           {"", "any"},
	"PUT /api/v1/catalogue/pictures/{icon}":    {role.CatalogueManage, "managers"},
	"GET /api/v1/catalogue/{id}":               {"", "any"},
	"GET /api/v1/catalogue/{id}/price-history": {"", "any"},
	"POST /api/v1/catalogue":                   {role.CatalogueManage, "managers"},
	"PUT /api/v1/catalogue/{id}":               {role.CatalogueManage, "managers"},
	"POST /api/v1/catalogue/{id}/activate":     {role.CatalogueManage, "managers"},
	"POST /api/v1/catalogue/{id}/deactivate":   {role.CatalogueManage, "managers"},
	"DELETE /api/v1/catalogue/{id}":            {role.CatalogueManage, "managers"},
	"POST /api/v1/catalogue/{id}/move":         {role.CatalogueManage, "managers"},

	"GET /api/v1/suppliers":              {"", "any"},
	"GET /api/v1/suppliers/{id}":         {"", "any"},
	"POST /api/v1/suppliers":             {role.SuppliersManage, "admins"},
	"PUT /api/v1/suppliers/{id}":         {role.SuppliersManage, "admins"},
	"DELETE /api/v1/suppliers/{id}":      {role.SuppliersManage, "admins"},
	"GET /api/v1/companies":              {"", "any"},
	"GET /api/v1/companies/{id}":         {"", "any"},
	"POST /api/v1/companies":             {role.CompaniesManage, "admins"},
	"PUT /api/v1/companies/{id}":         {role.CompaniesManage, "admins"},
	"PUT /api/v1/companies/{id}/default": {role.CompaniesManage, "admins"},
	"DELETE /api/v1/companies/{id}":      {role.CompaniesManage, "admins"},

	"GET /api/v1/item-sets":                         {role.ItemSetsRead, "staff"},
	"GET /api/v1/item-sets/active":                  {"", "any"},
	"GET /api/v1/item-sets/{id}":                    {role.ItemSetsRead, "staff"},
	"POST /api/v1/item-sets":                        {role.ItemSetsManage, "managers"},
	"PUT /api/v1/item-sets/{id}":                    {role.ItemSetsManage, "managers"},
	"DELETE /api/v1/item-sets/{id}":                 {role.ItemSetsManage, "managers"},
	"GET /api/v1/item-sets/{id}/apply/{employeeID}": {"", "any"},
	"GET /api/v1/sizes":                             {"", "any"},
	"POST /api/v1/orders/resolve":                   {"", "any"},
	"POST /api/v1/orders":                           {"", "any"},
	"GET /api/v1/orders":                            {"", "any"},
	"GET /api/v1/settings":                          {"", "any"},
	// Settings → AI and AI Usage (ADR 0007); colouring is given to no built-in role.
	"GET /api/v1/settings/ai":                    {role.SettingsManage, "admins"},
	"PUT /api/v1/settings/ai":                    {role.SettingsManage, "admins"},
	"PUT /api/v1/settings/ai/key":                {role.SettingsManage, "admins"},
	"DELETE /api/v1/settings/ai/key":             {role.SettingsManage, "admins"},
	"POST /api/v1/settings/ai/key/test":          {role.SettingsManage, "admins"},
	"GET /api/v1/ai-usage":                       {role.AIUsageRead, "admins"},
	"GET /api/v1/ai-usage/calls":                 {role.AIUsageRead, "admins"},
	"GET /api/v1/ai-usage/calls.csv":             {role.AIUsageRead, "admins"},
	"GET /api/v1/personnel/portraits/colorize":   {role.PersonnelPortraitsColorize, "nobody"},
	"POST /api/v1/personnel/portraits/colorize":  {role.PersonnelPortraitsColorize, "nobody"},
	"PUT /api/v1/settings/supplier-chat":         {role.SettingsManage, "admins"},
	"PUT /api/v1/settings/sim-providers":         {role.SettingsManage, "admins"},
	"POST /api/v1/orders/{id}/confirmation-link": {"", "any"},
	"POST /api/v1/orders/{id}/confirm-paper":     {"", "any"},
	"POST /api/v1/orders/{id}/confirm-in-person": {"", "any"},
	"GET /api/v1/orders/{id}/record":             {"", "any"},
	"GET /api/v1/orders/{id}/record.pdf":         {"", "any"},
	"POST /api/v1/shares":                        {"", "any"},
	"GET /api/v1/shares":                         {"", "any"},
	"DELETE /api/v1/shares/{id}":                 {"", "any"},
	"POST /api/v1/shares/view":                   {"", "public"},

	"POST /api/v1/confirmations/view":                                           {"", "public"},
	"POST /api/v1/confirmations/confirm":                                        {"", "public"},
	"GET /api/v1/orders/{id}":                                                   {"", "any"},
	"DELETE /api/v1/orders/{id}":                                                {role.OrdersDelete, "manager"},
	"GET /api/v1/assets":                                                        {"", "any"},
	"GET /api/v1/assets/summary/{kind}":                                         {"", "any"},
	"GET /api/v1/assets/sim-cards.pdf":                                          {role.SIMCardsRead, "staff"},
	"GET /api/v1/assets/by-number/{q}":                                          {"", "any"},
	"GET /api/v1/assets/by-employee/{id}":                                       {"", "any"},
	"GET /api/v1/assets/next-number/{prefix}":                                   {"", "managers"},
	"GET /api/v1/assets/{id}":                                                   {"", "any"},
	"POST /api/v1/assets":                                                       {"", "managers"},
	"POST /api/v1/assets/sim-cards/batch/check":                                 {role.SIMCardsManage, "managers"},
	"POST /api/v1/assets/sim-cards/batch":                                       {role.SIMCardsManage, "managers"},
	"POST /api/v1/assets/{id}/sim-codes/show":                                   {role.SIMCardsRead, "staff"},
	"PUT /api/v1/assets/{id}/sim-codes":                                         {role.SIMCardsManage, "managers"},
	"DELETE /api/v1/assets/{id}/sim-codes":                                      {role.SIMCardsManage, "managers"},
	"PUT /api/v1/assets/{id}":                                                   {"", "managers"},
	"PUT /api/v1/assets/{id}/status":                                            {"", "managers"},
	"POST /api/v1/assets/{id}/form-printed":                                     {"", "managers"},
	"POST /api/v1/assets/{id}/assignments/{assignmentID}/form-printed":          {"", "any"},
	"GET /api/v1/assets/{id}/emails/{kind}":                                     {role.SIMCardsManage, "managers"},
	"POST /api/v1/assets/{id}/emails/{kind}/copied":                             {role.SIMCardsManage, "managers"},
	"GET /api/v1/assets/{id}/assignments/preview.pdf":                           {"", "managers"},
	"GET /api/v1/assets/{id}/assignments/{assignmentID}/form.pdf":               {"", "any"},
	"POST /api/v1/assets/{id}/assignments/preview":                              {"", "managers"},
	"POST /api/v1/assets/{id}/assignments":                                      {"", "managers"},
	"POST /api/v1/assets/{id}/return":                                           {"", "managers"},
	"POST /api/v1/assets/{id}/not-returned":                                     {"", "managers"},
	"GET /api/v1/assets/{id}/assignments/{assignmentID}/form":                   {"", "any"},
	"POST /api/v1/assets/{id}/assignments/{assignmentID}/signed-copies":         {"", "managers"},
	"GET /api/v1/assets/{id}/assignments/{assignmentID}/signed-copies/{copyID}": {"", "any"},
	"GET /api/v1/audit-events/assets/{id}":                                      {"", "any"},
	"GET /api/v1/dashboard":                                                     {role.DashboardOverview, "admins"},
	"GET /api/v1/dashboard/manager":                                             {role.DashboardManager, "manager"},
	"GET /api/v1/dashboard/employee":                                            {role.DashboardEmployee, "employee"},
	"GET /api/v1/replacements":                                                  {"", "any"},
	"GET /api/v1/backups":                                                       {role.BackupsRead, "admins"},
	"GET /api/v1/mail-templates":                                                {role.MailTemplatesManage, "admins"},
	"GET /api/v1/mail-templates/{key}":                                          {role.MailTemplatesManage, "admins"},
	"PUT /api/v1/mail-templates/{key}":                                          {role.MailTemplatesManage, "admins"},
	"POST /api/v1/mail-templates/{key}/preview":                                 {role.MailTemplatesManage, "admins"},
	"GET /api/v1/launcher":                                                      {"", "any"},
	"GET /api/v1/launcher/app":                                                  {"", "apps"},
	"PUT /api/v1/launcher/pins":                                                 {"", "any"},
	"POST /api/v1/launcher/feedback":                                            {"", "any"},
	"PUT /api/v1/launcher/channels/{slug}":                                      {"", "any"},
	"GET /api/v1/launcher/apps":                                                 {role.AppsManage, "admins"},
	"POST /api/v1/launcher/apps":                                                {role.AppsManage, "admins"},
	"GET /api/v1/launcher/apps/{slug}":                                          {role.AppsManage, "admins"},
	"PUT /api/v1/launcher/apps/{slug}":                                          {role.AppsManage, "admins"},
	"POST /api/v1/launcher/apps/{slug}/move":                                    {role.AppsManage, "admins"},
	"GET /api/v1/launcher/apps/{slug}/releases":                                 {role.AppsManage, "admins"},
	"PUT /api/v1/launcher/apps/{slug}/channels/{name}":                          {role.AppsManage, "admins"},
	"GET /api/v1/launcher/apps/{slug}/feedback":                                 {role.AppsManage, "admins"},
	"GET /apps/{slug}/{rest...}":                                                {"", "public"},
	"GET /api/v1/audit-events/apps/{id}":                                        {role.AppsManage, "admins"},
	"GET /api/v1/audit-events":                                                  {role.AuditRead, "admins"},
	"GET /api/v1/audit-events/{id}":                                             {role.AuditRead, "admins"},
	"GET /api/v1/audit-events/integrity":                                        {role.AuditRead, "admins"},
	"POST /api/v1/audit-events/verify":                                          {role.AuditRead, "admins"},
	"GET /api/v1/audit-events/export":                                           {role.AuditExport, "admins"},
	"GET /api/v1/audit-events/employees/{id}":                                   {"", "any"},
	"GET /api/v1/audit-events/catalogue/{id}":                                   {"", "any"},
	"GET /api/v1/audit-events/orders/{id}":                                      {"", "any"},
	"GET /api/v1/audit-events/item-sets/{id}":                                   {role.ItemSetsRead, "staff"},
	"GET /api/v1/audit-events/users/{id}":                                       {role.UsersRead, "managers"},
	"GET /api/v1/security/events":                                               {role.SecurityRead, "admins"},
	"GET /api/v1/security/sessions":                                             {role.SecurityRead, "admins"},
	"DELETE /api/v1/security/sessions/{id}":                                     {role.UsersManage, "admins"},
	"DELETE /api/v1/security/users/{id}/sessions":                               {role.UsersManage, "admins"},
	"GET /api/v1/security/access-review":                                        {role.SecurityRead, "admins"},
	"POST /api/v1/security/access-review":                                       {role.SecurityRead, "admins"},
	"GET /api/v1/system/status":                                                 {role.SystemRead, "admins"},
	"GET /api/v1/system/errors":                                                 {role.SystemRead, "admins"},
	"GET /api/v1/system/worker":                                                 {role.SystemRead, "admins"},
	"GET /api/v1/system/errors/{id}":                                            {role.SystemRead, "admins"},
	"POST /api/v1/client-errors":                                                {"", "any"},
	"GET /api/v1/overview":                                                      {"", "any"},
	"GET /api/v1/usage":                                                         {role.UsageRead, "admins"},
	"GET /api/v1/audit-events/vault/{id}":                                       {"", "documents"},
	"GET /api/v1/vault/types":                                                   {"", "documents+personnel"},
	"POST /api/v1/vault/search":                                                 {"", "documents+personnel"},
	"GET /api/v1/vault/by-subject/{kind}/{id}":                                  {"", "documents"},
	"POST /api/v1/vault/documents":                                              {"", "documents"},
	"GET /api/v1/vault/documents/{id}":                                          {"", "documents"},
	"PUT /api/v1/vault/documents/{id}":                                          {"", "documents"},
	"DELETE /api/v1/vault/documents/{id}":                                       {"", "documents"},
	"POST /api/v1/vault/documents/{id}/versions":                                {"", "documents"},
	"GET /api/v1/vault/documents/{id}/versions/{n}/file":                        {"", "documents"},
	"PUT /api/v1/vault/documents/{id}/hold":                                     {"", "documents"},
	"POST /api/v1/vault/documents/{id}/versions/{n}/read-again":                 {"", "documents"},
	"GET /api/v1/vault/documents/{id}/verify":                                   {"", "documents"},
	"GET /api/v1/document-templates":                                            {role.DocumentTemplatesManage, "admins"},
	"GET /api/v1/qualifications/topology":                                       {"", "managers"},
	"GET /api/v1/qualifications/employees":                                      {role.QualificationsRead, "managers"},
	"GET /api/v1/qualifications/employees/{id}":                                 {role.QualificationsRead, "managers"},
	"PUT /api/v1/qualifications/employees/{id}":                                 {role.QualificationsManage, "managers"},
	"GET /api/v1/qualifications/topology/versions":                              {role.TopologyRead, "managers"},
	"GET /api/v1/qualifications/topology/versions/{n}":                          {role.TopologyRead, "managers"},
	"GET /api/v1/qualifications/topology/draft":                                 {role.TopologyManage, "admins"},
	"POST /api/v1/qualifications/topology/draft":                                {role.TopologyManage, "admins"},
	"DELETE /api/v1/qualifications/topology/draft":                              {role.TopologyManage, "admins"},
	"PUT /api/v1/qualifications/topology/draft/groups/{code}":                   {role.TopologyManage, "admins"},
	"DELETE /api/v1/qualifications/topology/draft/groups/{code}":                {role.TopologyManage, "admins"},
	"PUT /api/v1/qualifications/topology/draft/tags/{code}":                     {role.TopologyManage, "admins"},
	"DELETE /api/v1/qualifications/topology/draft/tags/{code}":                  {role.TopologyManage, "admins"},
	"POST /api/v1/qualifications/topology/draft/publish":                        {role.TopologyManage, "admins"},
	"PUT /api/v1/qualifications/topology/draft/layout":                          {role.TopologyManage, "admins"},
	"POST /api/v1/qualifications/topology/draft/locks/{kind}/{code}":            {role.TopologyManage, "admins"},
	"DELETE /api/v1/qualifications/topology/draft/locks/{kind}/{code}":          {role.TopologyManage, "admins"},
	"POST /api/v1/qualifications/topology/draft/locks/{kind}/{code}/take-over":  {role.TopologyManage, "admins"},
	"GET /api/v1/document-templates/fields":                                     {role.DocumentTemplatesManage, "admins"},
	"POST /api/v1/document-templates":                                           {role.DocumentTemplatesManage, "admins"},
	"GET /api/v1/document-templates/{id}":                                       {role.DocumentTemplatesManage, "admins"},
	"PUT /api/v1/document-templates/{id}":                                       {role.DocumentTemplatesManage, "admins"},
	"PUT /api/v1/document-templates/{id}/draft":                                 {role.DocumentTemplatesManage, "admins"},
	"POST /api/v1/document-templates/{id}/draft/docx":                           {role.DocumentTemplatesManage, "admins"},
	"GET /api/v1/document-templates/{id}/versions/{n}/docx":                     {role.DocumentTemplatesManage, "admins"},
	"POST /api/v1/document-templates/{id}/publish":                              {role.DocumentTemplatesManage, "admins"},
	"POST /api/v1/document-templates/{id}/retire":                               {role.DocumentTemplatesManage, "admins"},
	"POST /api/v1/document-templates/preview":                                   {role.DocumentTemplatesManage, "admins"},
	"GET /api/v1/vault/templates":                                               {"", "documents"},
	"POST /api/v1/vault/generate/preview":                                       {"", "documents"},
	"POST /api/v1/vault/generate":                                               {"", "documents"},
	"GET /api/v1/vault/renders/{id}":                                            {"", "documents"},
	"POST /api/v1/vault/documents/{id}/versions/{n}/file":                       {role.VaultEmploymentRead, "employment"},
}

// stubDocTemplates is a vaulttemplate.Repository with no templates.
// stubTopology keeps the topology's versions in memory: the seed, which
// newTestAPI writes.
type stubTopology struct{ versions []topology.Version }

func (s *stubTopology) Latest(context.Context) (topology.Version, error) {
	if len(s.versions) == 0 {
		return topology.Version{}, topology.ErrNonePublished
	}
	return s.versions[len(s.versions)-1], nil
}
func (s *stubTopology) List(context.Context) ([]topology.Summary, error) {
	out := []topology.Summary{}
	for _, v := range s.versions {
		out = append(out, v.Summary)
	}
	return out, nil
}
func (s *stubTopology) Get(_ context.Context, n int) (topology.Version, error) {
	for _, v := range s.versions {
		if v.Number == n {
			return v, nil
		}
	}
	return topology.Version{}, topology.ErrNotFound
}
func (s *stubTopology) Seed(_ context.Context, v topology.Version) (bool, error) {
	if len(s.versions) > 0 {
		return false, nil
	}
	s.versions = append(s.versions, v)
	return true, nil
}
func (s *stubTopology) Draft(context.Context) (topology.Version, error) {
	return topology.Version{}, topology.ErrNoDraft
}
func (s *stubTopology) StartDraft(context.Context, func(topology.Version) topology.Version) (topology.Version, error) {
	return topology.Version{}, topology.ErrNoDraft
}
func (s *stubTopology) UpdateDraft(context.Context, topology.DraftMutation) (topology.Version, error) {
	return topology.Version{}, topology.ErrNoDraft
}
func (s *stubTopology) DeleteDraft(context.Context, func(topology.Version) ([]audit.Event, error)) error {
	return topology.ErrNoDraft
}
func (s *stubTopology) Locks(context.Context) (topology.Locks, error) {
	return nil, topology.ErrNoDraft
}
func (s *stubTopology) UpdateLocks(context.Context, topology.LockMutation) (topology.Locks, error) {
	return nil, topology.ErrNoDraft
}

// stubQualifications knows no person.
type stubQualifications struct{}

func (stubQualifications) Get(context.Context, uuid.UUID) (qualification.Card, error) {
	return qualification.Card{}, qualification.ErrNotFound
}
func (stubQualifications) List(context.Context) ([]qualification.Holdings, error) { return nil, nil }
func (stubQualifications) Update(context.Context, uuid.UUID, qualification.Mutation) (qualification.Card, error) {
	return qualification.Card{}, qualification.ErrNotFound
}

type stubDocTemplates struct{}

func (stubDocTemplates) Create(context.Context, vaulttemplate.Template, vaulttemplate.Version, audit.Event) error {
	return nil
}
func (stubDocTemplates) Get(context.Context, uuid.UUID) (vaulttemplate.Template, error) {
	return vaulttemplate.Template{}, vaulttemplate.ErrNotFound
}
func (stubDocTemplates) List(context.Context) ([]vaulttemplate.Template, error) { return nil, nil }
func (stubDocTemplates) Update(context.Context, uuid.UUID, vaulttemplate.Mutation) (vaulttemplate.Template, error) {
	return vaulttemplate.Template{}, vaulttemplate.ErrNotFound
}

// stubVault is a vaultdoc.Repository with no documents.
type stubVault struct{}

func (stubVault) Create(context.Context, vaultdoc.Document, []vaultdoc.Link, audit.Event) error {
	return nil
}
func (stubVault) Get(context.Context, uuid.UUID) (vaultdoc.Document, error) {
	return vaultdoc.Document{}, vaultdoc.ErrNotFound
}
func (stubVault) Update(context.Context, uuid.UUID, vaultdoc.Mutation) (vaultdoc.Document, error) {
	return vaultdoc.Document{}, vaultdoc.ErrNotFound
}
func (stubVault) AddVersion(context.Context, uuid.UUID, vaultdoc.VersionMutation) (vaultdoc.Document, error) {
	return vaultdoc.Document{}, vaultdoc.ErrNotFound
}
func (stubVault) Search(context.Context, vaultdoc.Query, []string) (vaultdoc.Page, error) {
	return vaultdoc.Page{Documents: []vaultdoc.Hit{}}, nil
}
func (stubVault) Subjects(context.Context) ([]vaultdoc.Subject, error) { return nil, nil }
func (stubVault) Relabel(context.Context, vaultdoc.Subject, string) (int, error) {
	return 0, nil
}
func (stubVault) NextNumber(context.Context, string, int) (int, error)             { return 1, nil }
func (stubVault) Record(context.Context, audit.Event) error                        { return nil }
func (stubVault) Retained(context.Context, []string) ([]vaultdoc.Candidate, error) { return nil, nil }
func (stubVault) SetRetainUntil(context.Context, uuid.UUID, *string) error         { return nil }
func (stubVault) Shred(context.Context, uuid.UUID, time.Time, string, audit.Event) ([]string, error) {
	return nil, nil
}
func (stubVault) VersionDocument(context.Context, uuid.UUID) (uuid.UUID, error) {
	return uuid.Nil, vaultdoc.ErrNotFound
}
func (stubVault) SetText(context.Context, uuid.UUID, vaultdoc.TextUpdate) error { return nil }
func (stubVault) ReadAgain(context.Context, uuid.UUID, time.Time) error         { return nil }
func (stubVault) QueueUnread(context.Context, bool, time.Time) (int64, error)   { return 0, nil }
func (stubVault) SourceDocument(context.Context, string, uuid.UUID) (uuid.UUID, error) {
	return uuid.Nil, vaultdoc.ErrNotFound
}
func (stubVault) AddSourced(context.Context, vaultdoc.Document, vaultdoc.VersionMutation) (vaultdoc.Document, error) {
	return vaultdoc.Document{}, nil
}
func (stubVault) SourcedFiles(context.Context, string, []uuid.UUID) ([]vaultdoc.SourcedFile, error) {
	return nil, nil
}
func (stubVault) Sources(context.Context, string) ([]uuid.UUID, error) { return nil, nil }
func (stubVault) QueueArchives(context.Context, string, []uuid.UUID, time.Time) (int64, error) {
	return 0, nil
}
func (stubVault) CreateRender(context.Context, vaultdoc.Render) error { return nil }
func (stubVault) GetRender(context.Context, uuid.UUID) (vaultdoc.Render, error) {
	return vaultdoc.Render{}, vaultdoc.ErrNotFound
}
func (stubVault) FinishRender(context.Context, uuid.UUID, string, *string, time.Time) error {
	return nil
}
func (stubVault) CompleteRender(context.Context, uuid.UUID, vaultdoc.Document, []vaultdoc.Link, audit.Event, time.Time) (uuid.UUID, error) {
	return uuid.Nil, vaultdoc.ErrNotFound
}
func (stubVault) StaleRenders(context.Context, time.Time) ([]uuid.UUID, error) { return nil, nil }
func (stubVault) DeleteRender(context.Context, uuid.UUID) error                { return nil }
func (stubVault) Unarchived(context.Context, string, []uuid.UUID) ([]uuid.UUID, error) {
	return nil, nil
}

// allowedRoles is who each audience was before permissions: the three fixed
// roles, and Equipment Assignments, which reaches what any signed-in user does
// but not "staff", what only the three fixed roles do (seeing Item Sets).
// Testers and Personnel Documents reach what any signed-in user does, and
// "personnel" is what Personnel Documents alone reaches (ADR 0007).
var allowedRoles = map[string][]string{
	"any": {role.KeyAdmin, role.KeyManager, role.KeyEmployee, role.KeyEquipment, role.KeyTesters, role.KeyPersonnel, role.KeyEmployment},
	// documents: the Document Vault's routes, open to its own documents' readers or the employment documents' (ADR 0008).
	"documents":  {role.KeyAdmin, role.KeyManager, role.KeyEmployment},
	"employment": {role.KeyEmployment},
	"personnel":  {role.KeyPersonnel},
	// documents+personnel: the vault's list, where Personnel files' readers find identity documents (ADR 0010).
	"documents+personnel": {role.KeyAdmin, role.KeyManager, role.KeyEmployment, role.KeyPersonnel},
	// "nobody": what no built-in role holds, given by an administrator (AI colouring).
	"nobody": {},
	// staff+personnel: an employee's photo, added by staff or by Import Documents' portrait.
	"staff+personnel": {role.KeyAdmin, role.KeyManager, role.KeyEmployee, role.KeyPersonnel},
	"staff":           {role.KeyAdmin, role.KeyManager, role.KeyEmployee},
	"managers":        {role.KeyAdmin, role.KeyManager},
	"admins":          {role.KeyAdmin},
	"manager":         {role.KeyManager},
	"employee":        {role.KeyEmployee},
}

// anyOf is the routes open to any of several permissions (router.restrictedAny):
// their policy entry has no perm, and the handler checks the permission of
// the asset's kind (SIM cards sim_cards.manage, Equipment & Furniture
// assets.manage).
var anyOf = map[string][]role.Permission{}

func init() {
	managers := []role.Permission{role.SIMCardsManage, role.AssetsManage}
	anyOf["POST /api/v1/employee-photos/{id}"] = []role.Permission{role.EmployeeProfilesManage, role.PersonnelDocumentsManage}
	anyOf["GET /api/v1/qualifications/topology"] = []role.Permission{role.QualificationsRead, role.TopologyRead}
	for _, pattern := range []string{"GET /api/v1/vault/types", "POST /api/v1/vault/search"} {
		anyOf[pattern] = []role.Permission{role.VaultRead, role.VaultEmploymentRead, role.PersonnelDocumentsRead}
	}
	for _, pattern := range []string{
		"GET /api/v1/vault/by-subject/{kind}/{id}",
		"GET /api/v1/vault/documents/{id}", "GET /api/v1/vault/documents/{id}/versions/{n}/file", "GET /api/v1/audit-events/vault/{id}",
		"GET /api/v1/vault/documents/{id}/verify",
	} {
		anyOf[pattern] = []role.Permission{role.VaultRead, role.VaultEmploymentRead}
	}
	for _, pattern := range []string{
		"POST /api/v1/vault/documents", "PUT /api/v1/vault/documents/{id}", "DELETE /api/v1/vault/documents/{id}",
		"PUT /api/v1/vault/documents/{id}/hold", "POST /api/v1/vault/documents/{id}/versions",
		"POST /api/v1/vault/documents/{id}/versions/{n}/read-again", "GET /api/v1/vault/templates", "POST /api/v1/vault/generate/preview", "POST /api/v1/vault/generate",
		"GET /api/v1/vault/renders/{id}",
	} {
		anyOf[pattern] = []role.Permission{role.VaultManage, role.VaultEmploymentManage}
	}
	for _, pattern := range []string{
		"GET /api/v1/assets/next-number/{prefix}",
		"POST /api/v1/assets",
		"PUT /api/v1/assets/{id}",
		"PUT /api/v1/assets/{id}/status",
		"POST /api/v1/assets/{id}/form-printed",
		"GET /api/v1/assets/{id}/assignments/preview.pdf",
		"POST /api/v1/assets/{id}/assignments/preview",
		"POST /api/v1/assets/{id}/assignments",
		"POST /api/v1/assets/{id}/return",
		"POST /api/v1/assets/{id}/not-returned",
		"POST /api/v1/assets/{id}/assignments/{assignmentID}/signed-copies",
	} {
		anyOf[pattern] = managers
	}
}

// required is the permissions a route needs one of, none for any signed-in user.
func required(pattern string, rule rule) []role.Permission {
	if perms, ok := anyOf[pattern]; ok {
		return perms
	}
	if rule.perm != "" {
		return []role.Permission{rule.perm}
	}
	return nil
}

var wildcard = regexp.MustCompile(`\{[^}]+\}`)

// TestSeededRolesKeepPolicy pins that the built-in roles' permissions grant
// each route to exactly the roles that could call it before permissions.
func TestSeededRolesKeepPolicy(t *testing.T) {
	for pattern, rule := range policy {
		if rule.audience == "public" || rule.audience == "apps" {
			continue
		}
		need := required(pattern, rule)
		for _, key := range role.BuiltinKeys() {
			held := role.BuiltinPermissions([]string{key})
			granted := len(need) == 0 || slices.ContainsFunc(need, func(p role.Permission) bool { return slices.Contains(held, p) })
			if want := slices.Contains(allowedRoles[rule.audience], key); granted != want {
				t.Errorf("%s: role %s granted %v, want %v", pattern, key, granted, want)
			}
		}
	}
}

// implied are the actions p implies, as the foundation's registry declares
// them.
func implied(t *testing.T, p role.Permission) []kit.Action {
	t.Helper()
	reg, err := role.Registry()
	if err != nil {
		t.Fatal(err)
	}
	spec, _ := reg.Action(kit.Action(p))
	return spec.Implies
}

func TestRoutePolicy(t *testing.T) {
	api := newTestAPI(t)
	clerk, _ := api.userWith(t, role.KeyPersonnel)
	employmentClerk, _ := api.userWith(t, role.KeyEmployment)
	roleTokens := map[string]string{}
	for _, key := range role.BuiltinKeys() {
		_, roleTokens[key] = api.userWith(t, key)
	}
	all := make([]role.Permission, 0)
	for _, p := range role.Catalogue() {
		all = append(all, p.Key)
	}

	rt := buildRouter(testConfig(), api.svc, kit.SystemClock())
	registered := map[string]bool{}
	for _, r := range rt.routes {
		registered[r.pattern] = true
		want, ok := policy[r.pattern]
		if !ok {
			t.Errorf("route %q has no entry in the policy table", r.pattern)
			continue
		}
		if r.access.public != (want.audience == "public") || r.access.apps != (want.audience == "apps" || appsToo[r.pattern]) || r.access.perm != want.perm || !slices.Equal(r.access.anyOf, anyOf[r.pattern]) {
			t.Errorf("%s: registered %+v, policy says %+v, any of %v", r.pattern, r.access, want, anyOf[r.pattern])
		}
	}
	for pattern := range policy {
		if !registered[pattern] {
			t.Errorf("policy entry %q matches no registered route", pattern)
		}
	}

	// Behaviour: no token is 401; a token lacking the route's permission is
	// 403 and one holding only it gets past authorization (any status but
	// 401/403); and each built-in role gets exactly its old access.
	for pattern, rule := range policy {
		// A route for apps answers a session's request as identity does (401:
		// no app token); TestAppTokensReachOnlyTheirRoutes covers them.
		if rule.audience == "public" || rule.audience == "apps" {
			continue
		}
		method, path, _ := strings.Cut(pattern, " ")
		path = wildcard.ReplaceAllString(path, uuid.NewString())
		var body any
		if method == http.MethodPost || method == http.MethodPut {
			body = map[string]any{}
		}
		t.Run(pattern, func(t *testing.T) {
			if code := api.do(t, method, path, "", body).Code; code != http.StatusUnauthorized {
				t.Errorf("no token: %d, want 401", code)
			}
			check := func(who, token string, allowed bool) {
				code := api.do(t, method, path, token, body).Code
				switch {
				case allowed && (code == http.StatusUnauthorized || code == http.StatusForbidden):
					t.Errorf("%s: %d, want access", who, code)
				case !allowed && code != http.StatusForbidden:
					t.Errorf("%s: %d, want 403", who, code)
				}
			}
			if need := required(pattern, rule); len(need) > 0 {
				// Leave out what grants a needed permission by implying it too
				// (identity.user.write implies identity.user.read, A12-4b).
				others := slices.DeleteFunc(slices.Clone(all), func(p role.Permission) bool {
					return slices.Contains(need, p) || slices.ContainsFunc(implied(t, p), func(a kit.Action) bool { return slices.Contains(need, role.Permission(a)) })
				})
				check("every other permission", api.tokenWith(t, others...), false)
				for _, p := range need {
					only := api.tokenWith(t, p)
					// Show Document and opening a sealed document check the
					// user's roles as they are now (sensitive): the token's user
					// must hold the permission too.
					switch rule.audience {
					case "personnel":
						only = api.tokenAs(t, clerk, p)
					case "employment":
						only = api.tokenAs(t, employmentClerk, p)
					}
					check("only "+string(p), only, true)
					// A11-5a: a token carrying the permission's key before
					// A11-1 alone is refused; one with its key alone gets in.
					if rule.audience != "personnel" && rule.audience != "employment" {
						if old := keysBeforeA11(t)[p]; old != "" {
							check("only the key before A11-1 "+old, api.tokenWithKeys(t, old), false)
						}
						check("only the key "+string(p), api.tokenWithKeys(t, string(p)), true)
					}
				}
			} else {
				check("no permissions", api.tokenWith(t), true)
			}
			for _, key := range role.BuiltinKeys() {
				check("role "+key, roleTokens[key], slices.Contains(allowedRoles[rule.audience], key))
			}
		})
	}
}

func TestLoginFlow(t *testing.T) {
	api := newTestAPI(t)

	// An Employee, whom no second factor is asked of (second-factor_test.go).
	if _, err := api.svc.users.Create(context.Background(), user.CreateParams{Email: "emma@example.com", Name: "Emma", Password: "password123", RoleIDs: []uuid.UUID{role.EmployeeID}}, api.admin.ID); err != nil {
		t.Fatal(err)
	}
	rec := api.do(t, "POST", "/api/v1/auth/login", "", map[string]string{"email": "EMMA@example.com", "password": "password123"})
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d: %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("login response must not be cached")
	}
	var resp struct {
		User json.RawMessage `json:"user"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	c := sessionCookieOf(rec)
	if c == nil || len(resp.User) == 0 {
		t.Fatalf("login response = %s, cookie %v", rec.Body, c)
	}
	if strings.Contains(string(resp.User), "password") || strings.Contains(string(resp.User), "h:") {
		t.Errorf("user JSON leaks the password hash: %s", resp.User)
	}

	if rec := api.do(t, "GET", "/api/v1/users/me", c.Value, nil); rec.Code != http.StatusOK {
		t.Errorf("me with the session cookie = %d", rec.Code)
	}
	if rec := api.do(t, "POST", "/api/v1/auth/login", "", map[string]string{"email": "emma@example.com", "password": "wrong-pass"}); rec.Code != http.StatusUnauthorized {
		t.Errorf("wrong password = %d, want 401", rec.Code)
	}
	if rec := api.do(t, "POST", "/api/v1/auth/login", "", map[string]any{"email": "emma@example.com", "password": "password123", "role": "admin"}); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown field = %d, want 400", rec.Code)
	}
}

func TestLoginRateLimited(t *testing.T) {
	api := newTestAPI(t)
	cfg := config{LoginRateLimit: 2, LoginRateInterval: time.Minute, RequestTimeout: 5 * time.Second}
	api.handler = routes(cfg, api.svc, kit.SystemClock(), testLogger)
	var last int
	for range 3 {
		last = api.do(t, "POST", "/api/v1/auth/login", "", map[string]string{"email": "x@example.com", "password": "password123"}).Code
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("third attempt = %d, want 429", last)
	}
}

// Failed sign-ins for one account are limited whatever address they come
// from; another account is not affected, and the account's owner can sign in
// again once the window ends.
func TestLoginLimitedPerEmail(t *testing.T) {
	api := newTestAPI(t)
	trusted, _ := middleware.ParseTrustedProxies([]string{"127.0.0.1"})
	cfg := testConfig()
	cfg.TrustedProxies, cfg.LoginEmailFailures, cfg.LoginEmailInterval = trusted, 2, time.Minute
	// The per-email limit is identity's (A12-4b): it over the same store, with cfg's.
	ids, err := newIdentity(api.ids, api.ids.Links(), nil, api.svc.access, api.users.grants, api.svc.security.EmailHash, cfg, time.UTC, kit.SystemClock())
	if err != nil {
		t.Fatal(err)
	}
	api.svc.identity = ids
	api.handler = routes(cfg, api.svc, kit.SystemClock(), testLogger)
	login := func(client, email, password string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]any{"email": email, "password": password, "second_factor": true})
		req := httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewReader(body))
		req.RemoteAddr = "127.0.0.1:40000"
		req.Header.Set("X-Forwarded-For", client)
		rec := httptest.NewRecorder()
		api.handler.ServeHTTP(rec, req)
		return rec
	}
	// A success clears earlier failures.
	login("203.0.113.1", "admin@example.com", "wrong-password")
	if rec := login("203.0.113.1", "admin@example.com", "password123"); rec.Code != http.StatusOK {
		t.Fatalf("sign-in after one failure = %d, want 200", rec.Code)
	}
	// Two failures from two addresses, then even the right password is refused.
	login("203.0.113.1", "admin@example.com", "wrong-password")
	login("203.0.113.2", "ADMIN@example.com", "wrong-password")
	rec := login("203.0.113.3", "admin@example.com", "password123")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("third attempt = %d, want 429", rec.Code)
	}
	if ra := rec.Header().Get("Retry-After"); ra == "" || ra == "0" {
		t.Errorf("Retry-After = %q, want seconds", ra)
	}
	if !strings.Contains(rec.Body.String(), "too many failed sign-ins") {
		t.Errorf("body = %s", rec.Body)
	}
	// Another account still signs in (it has no such user, so 401, not 429).
	if rec := login("203.0.113.3", "someone@example.com", "password123"); rec.Code != http.StatusUnauthorized {
		t.Errorf("other account = %d, want 401", rec.Code)
	}
}

// Behind a trusted proxy each client has its own login budget; without the
// proxy setting, every client behind it would share one.
func TestLoginRateLimitPerClientBehindProxy(t *testing.T) {
	api := newTestAPI(t)
	trusted, _ := middleware.ParseTrustedProxies([]string{"127.0.0.1"})
	cfg := config{LoginRateLimit: 2, LoginRateInterval: time.Minute, RequestTimeout: 5 * time.Second, TrustedProxies: trusted}
	api.handler = routes(cfg, api.svc, kit.SystemClock(), testLogger)
	login := func(remote, xff string) int {
		body := strings.NewReader(`{"email":"x@example.com","password":"password123"}`)
		req := httptest.NewRequest("POST", "/api/v1/auth/login", body)
		req.RemoteAddr = remote
		if xff != "" {
			req.Header.Set("X-Forwarded-For", xff)
		}
		rec := httptest.NewRecorder()
		api.handler.ServeHTTP(rec, req)
		return rec.Code
	}
	for range 2 {
		login("127.0.0.1:40000", "203.0.113.1")
	}
	if code := login("127.0.0.1:40000", "203.0.113.1"); code != http.StatusTooManyRequests {
		t.Fatalf("first client, third attempt = %d, want 429", code)
	}
	if code := login("127.0.0.1:40000", "203.0.113.2"); code == http.StatusTooManyRequests {
		t.Fatal("a second client behind the proxy was limited by the first")
	}
	// An untrusted peer cannot dodge its own limit by inventing a header.
	for range 2 {
		login("198.51.100.9:5000", "")
	}
	if code := login("198.51.100.9:5000", "203.0.113.99"); code != http.StatusTooManyRequests {
		t.Fatalf("spoofed X-Forwarded-For from an untrusted peer = %d, want 429", code)
	}
}

func TestDeletedUserTokenIsUnauthenticated(t *testing.T) {
	api := newTestAPI(t)
	u, tok := api.userWith(t, role.KeyEmployee)
	if err := api.svc.users.Delete(context.Background(), u.ID, api.admin.ID); err != nil {
		t.Fatal(err)
	}
	if rec := api.do(t, "GET", "/api/v1/users/me", tok, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("me for deleted user = %d, want 401", rec.Code)
	}
}

func TestHealthIsOpen(t *testing.T) {
	api := newTestAPI(t)
	if rec := api.do(t, "GET", "/health", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("health = %d", rec.Code)
	}
}
