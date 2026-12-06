package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/remisb/muxstack/middleware"

	"github.com/remisb/applauncher/launcher"
	accessmod "github.com/remisb/foundation/access"
	"github.com/remisb/foundation/kit"
	"github.com/remisb/ppe-next2/internal/audit"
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
	"github.com/remisb/ppe-next2/internal/domain/session"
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

// memRepo is a minimal in-memory user.Repository for exercising the HTTP layer.
// Domain behaviour is covered by the fake in internal/domain/user.
// memRepo is an in-memory user.Repository; users' roles are grants in
// access (A12-2a), given through role.Grants as the Postgres repository does.
type memRepo struct {
	mu     sync.Mutex
	users  map[uuid.UUID]user.User
	grants *role.Grants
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

func (m *memRepo) Create(ctx context.Context, u user.User, _ audit.Event) error {
	m.mu.Lock()
	for _, x := range m.users {
		if x.DeletedAt == nil && strings.EqualFold(x.Email, u.Email) {
			m.mu.Unlock()
			return user.ErrEmailTaken
		}
	}
	m.users[u.ID] = u
	m.mu.Unlock()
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
	return u, nil
}

func (m *memRepo) ByEmail(_ context.Context, email string) (user.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, u := range m.users {
		if u.DeletedAt == nil && strings.EqualFold(u.Email, email) {
			return u, nil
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
			out = append(out, u)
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

func (m *memRepo) SetPasswordHash(_ context.Context, id uuid.UUID, hash string, at time.Time, by uuid.UUID, _ audit.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[id]
	if !ok || u.DeletedAt != nil {
		return user.ErrNotFound
	}
	u.PasswordHash, u.UpdatedAt, u.UpdatedByUserID = hash, at, by
	m.users[id] = u
	return nil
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

// memSessions is an in-memory session.Repository, so the HTTP tests run the
// real session service. It writes its security events to log, as the
// Postgres repository writes them to auth_events.
type memSessions struct {
	mu   sync.Mutex
	rows map[uuid.UUID]session.Session
	log  *memSecurity
}

func (m *memSessions) Create(ctx context.Context, s session.Session, ev security.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows[s.ID] = s
	return m.log.Insert(ctx, ev)
}

func (m *memSessions) ByTokenHash(_ context.Context, hash []byte) (session.Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.rows {
		if s.TokenHash != nil && bytes.Equal(s.TokenHash, hash) {
			return s, nil
		}
	}
	return session.Session{}, session.ErrNotFound
}

func (m *memSessions) Get(_ context.Context, id uuid.UUID) (session.Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.rows[id]
	if !ok {
		return session.Session{}, session.ErrNotFound
	}
	return s, nil
}

func (m *memSessions) Update(_ context.Context, id uuid.UUID, mut session.Mutation) (session.Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.rows[id]
	if !ok {
		return session.Session{}, session.ErrNotFound
	}
	next, ev, err := mut(cur)
	if err != nil {
		return session.Session{}, err
	}
	m.rows[id] = next
	if ev != nil {
		return next, m.log.Insert(context.Background(), *ev)
	}
	return next, nil
}

func (m *memSessions) ListLive(_ context.Context, userID uuid.UUID, now time.Time) ([]session.Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]session.Session, 0)
	for _, s := range m.rows {
		if s.UserID == userID && s.Live(now) {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b session.Session) int { return b.LastUsedAt.Compare(a.LastUsedAt) })
	return out, nil
}

func (m *memSessions) EndAll(ctx context.Context, userID, keep uuid.UUID, at time.Time, reason string, record func(session.Session) security.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, s := range m.rows {
		if s.UserID == userID && id != keep && s.EndedAt == nil {
			s.EndedAt, s.EndReason = &at, reason
			m.rows[id] = s
			if err := m.log.Insert(ctx, record(s)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (m *memSessions) Prune(context.Context, uuid.UUID, time.Time) error { return nil }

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
func (m *memSystem) VersionErrors(context.Context, string) (map[string]system.VersionErrors, error) {
	return map[string]system.VersionErrors{}, nil
}
func (m *memSystem) Database(context.Context, time.Time) (system.Database, error) {
	return system.Database{Connections: map[string]int{}, Tables: []system.Table{}}, nil
}

// memUsage records nothing and reports an empty Usage screen.
type memUsage struct{}

func (memUsage) RecordActivity(context.Context, time.Time, uuid.UUID, string, string) error {
	return nil
}
func (memUsage) VersionUse(context.Context, string, time.Time) (map[string]usage.VersionUse, error) {
	return map[string]usage.VersionUse{}, nil
}
func (memUsage) PurgeActivity(context.Context, time.Time) (int64, error)  { return 0, nil }
func (memUsage) SampleQuality(context.Context, usage.Quality) error       { return nil }
func (memUsage) Read(context.Context, usage.Window) (usage.Report, error) { return usage.Report{}, nil }

// memSecurity is an in-memory security.Store holding the events written, so
// the per-email sign-in limit works in the HTTP tests. Its reads for the
// Security screen find nothing: the Postgres tests cover them.
type memSecurity struct {
	mu     sync.Mutex
	events []security.Event
}

func (m *memSecurity) Insert(_ context.Context, ev security.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = append(m.events, ev)
	return nil
}

// kinds are the kinds of the events written so far, with their reasons.
func (m *memSecurity) kinds() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.events))
	for i, ev := range m.events {
		out[i] = string(ev.Kind)
		if ev.Reason != "" {
			out[i] += ":" + ev.Reason
		}
	}
	return out
}

func (m *memSecurity) List(context.Context, security.Query) ([]security.Entry, error) {
	return nil, nil
}

func (m *memSecurity) Failures(_ context.Context, hash []byte, since time.Time, limit int) ([]time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []time.Time
	for i := len(m.events) - 1; i >= 0 && len(out) < limit; i-- {
		ev := m.events[i]
		if !bytes.Equal(ev.EmailHash, hash) || !ev.OccurredAt.After(since) {
			continue
		}
		if ev.Kind == security.KindSignIn || ev.Kind == security.KindReauth {
			break
		}
		if ev.Reason != security.ReasonTooManyAttempts {
			out = append(out, ev.OccurredAt)
		}
	}
	return out, nil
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

// stubLauncher has the default tiles and no pins or feedback.
type stubLauncher struct{}

func (stubLauncher) List(context.Context) ([]launcher.App, error) { return launcherTiles, nil }
func (stubLauncher) Get(_ context.Context, slug string) (launcher.App, error) {
	for _, a := range launcherTiles {
		if a.Slug == slug {
			return a, nil
		}
	}
	return launcher.App{}, launcher.ErrNotFound
}
func (stubLauncher) Create(_ context.Context, a launcher.App, _ launcher.Event) (launcher.App, error) {
	return a, nil
}
func (s stubLauncher) Update(ctx context.Context, slug string, m launcher.Mutation) (launcher.App, error) {
	cur, err := s.Get(ctx, slug)
	if err != nil {
		return cur, err
	}
	next, _, err := m(cur)
	return next, err
}
func (stubLauncher) Reorder(_ context.Context, m launcher.OrderMutation) ([]launcher.App, error) {
	_, _, err := m(launcherTiles)
	return launcherTiles, err
}
func (stubLauncher) Pins(context.Context, uuid.UUID) ([]string, error)     { return []string{}, nil }
func (stubLauncher) SetPins(context.Context, uuid.UUID, []uuid.UUID) error { return nil }
func (stubLauncher) AddFeedback(context.Context, launcher.Feedback) error  { return nil }
func (stubLauncher) ForgetUser(context.Context, uuid.UUID) error           { return nil }
func (stubLauncher) Versions(context.Context, uuid.UUID) ([]launcher.Version, error) {
	return []launcher.Version{}, nil
}
func (stubLauncher) AddVersion(context.Context, launcher.Version, launcher.Event) error { return nil }
func (stubLauncher) PruneVersions(context.Context, uuid.UUID, launcher.PruneMutation) ([]launcher.Version, error) {
	return []launcher.Version{}, nil
}
func (stubLauncher) Channels(context.Context) ([]launcher.Channel, error) {
	return []launcher.Channel{}, nil
}
func (stubLauncher) AppChannels(context.Context, uuid.UUID) ([]launcher.Channel, error) {
	return []launcher.Channel{}, nil
}
func (stubLauncher) PutChannel(_ context.Context, _ uuid.UUID, _ string, m launcher.ChannelMutation) (launcher.Channel, error) {
	c, _, err := m(nil)
	return c, err
}
func (stubLauncher) Choices(context.Context, uuid.UUID) (map[uuid.UUID]string, error) {
	return map[uuid.UUID]string{}, nil
}
func (stubLauncher) SetChoice(context.Context, uuid.UUID, uuid.UUID, string) error { return nil }
func (stubLauncher) Feedback(context.Context, uuid.UUID) ([]launcher.Feedback, error) {
	return []launcher.Feedback{}, nil
}

type stubBackups struct{}

func (stubBackups) Read(context.Context, int) (backup.Status, error) { return backup.Status{}, nil }

var testLogger = slog.New(slog.NewTextHandler(io.Discard, nil))

func testConfig() config {
	return config{
		LoginRateLimit: 100, LoginRateInterval: time.Minute, RequestTimeout: 5 * time.Second, OrgTimezone: "Europe/Vilnius", PublicBaseURL: "https://work.example.com",
		JWTSecret: testSecret, SIMCodesKey: testCodesKey, SessionMaxAge: 12 * time.Hour, SessionKeepMaxAge: 30 * 24 * time.Hour, SessionKeepIdle: 14 * 24 * time.Hour, RecentSignIn: 12 * time.Hour,
	}
}

type testAPI struct {
	handler http.Handler
	svc     services
	tokens  *tokens
	admin   user.User
	log     *memSecurity
	errors  *memSystem
	// files is the vault's store, in the Postgres tests.
	files files.Store
	// mem is access's repository in memory (newTestAPI); pool the database
	// as its owner (newPostgresAPI). The token helpers make roles in one.
	mem   *roletest.MemAccess
	pool  *pgxpool.Pool
	users *memRepo // newTestAPI's users, whose RoleIDs follow their grants
}

func newTestAPI(t *testing.T) *testAPI {
	t.Helper()
	log := &memSecurity{}
	errs := &memSystem{}
	sessions := session.NewService(&memSessions{rows: map[uuid.UUID]session.Session{}, log: log}, sessionKey(testSecret), sessionLimits(testConfig()))
	userRepo := &memRepo{users: map[uuid.UUID]user.User{}}
	acc, mem, err := roletest.NewMemAccess(memPrincipals{userRepo}, authorization())
	if err != nil {
		t.Fatal(err)
	}
	userRepo.grants = role.NewGrants(acc, time.Now)
	roles := role.NewService(role.NewAccessRepository(acc, time.Now))
	users := user.NewService(userRepo,
		user.WithHasher(func(p string) (string, error) { return "h:" + p, nil }, func(h, p string) bool { return h == "h:"+p }),
		user.WithSessions(sessions), user.WithRoles(roles), user.WithGuardRole(role.AdminID))
	admin, err := users.Bootstrap(context.Background(), "admin@example.com", "Admin", "password123", []uuid.UUID{role.AdminID})
	if err != nil {
		t.Fatal(err)
	}
	svc := newServices(time.UTC, time.Hour, 0, sessions, security.NewService(log, securityConfig(testConfig())), roles, acc, users, stubEmployees{}, stubPhotos{}, stubCatalogue{}, stubSuppliers{}, stubCompanies{}, stubItemSets{}, stubOrders{}, stubAssets{}, nil, testCodes(t), stubDashboard{}, &stubSettings{}, stubTemplates{}, stubLauncher{}, stubBackups{}, stubAudit{}, errs, memUsage{}, nil)
	svc.ready = stubReady{}
	svc.documents = document.NewService(stubDocuments{}, document.Keys{}, nil)
	svc.scans = scan.NewService(nil, document.Keys{}, nil)
	svc.docTemplates = vaulttemplate.NewService(stubDocTemplates{})
	svc.vault = vaultdoc.NewService(stubVault{}, vaultSubjects{})
	svc.shares = share.NewService(nil)
	svc.ai = newTestAI()
	tok := testTokens(time.Now())
	return &testAPI{handler: routes(testConfig(), svc, tok, testLogger), svc: svc, tokens: tok, admin: admin, log: log, errors: errs, mem: mem, users: userRepo}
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

// signIn starts a session for u, as login would, and returns its access token.
func (a *testAPI) signIn(t *testing.T, u user.User) string {
	t.Helper()
	s, _, err := a.svc.sessions.Start(context.Background(), session.StartParams{UserID: u.ID, KeepSignedIn: true})
	if err != nil {
		t.Fatal(err)
	}
	perms, err := a.svc.roles.Permissions(context.Background(), u.RoleIDs)
	if err != nil {
		t.Fatal(err)
	}
	tok, _, err := a.tokens.issue(u, perms, s.ID, s.AuthenticatedAt)
	if err != nil {
		t.Fatal(err)
	}
	return tok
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
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return rec
}

// rule is a route's access: the permission it requires ("" for any signed-in
// user) and who could call it before permissions existed, which the built-in
// roles must keep reproducing (TestSeededRolesKeepPolicy).
type rule struct {
	perm     role.Permission
	audience string
}

// policy pins who may call every route. Changing a route's access, or adding
// a route, must change this table: TestRoutePolicy fails otherwise.
var policy = map[string]rule{
	"GET /health":                       {"", "public"},
	"GET /ready":                        {"", "public"},
	"POST /api/v1/auth/login":           {"", "public"},
	"POST /api/v1/auth/logout":          {"", "public"},
	"POST /api/v1/auth/reauth":          {"", "any"},
	"GET /api/v1/auth/sessions":         {"", "any"},
	"GET /api/v1/auth/session":          {"", "any"},
	"POST /api/v1/auth/session":         {"", "public"},
	"DELETE /api/v1/auth/sessions":      {"", "any"},
	"DELETE /api/v1/auth/sessions/{id}": {"", "any"},

	"GET /api/v1/users/me":               {"", "any"},
	"PUT /api/v1/users/me/password":      {"", "any"},
	"GET /api/v1/users":                  {role.UsersRead, "managers"},
	"GET /api/v1/users/{id}":             {role.UsersRead, "managers"},
	"GET /api/v1/users/by-email/{email}": {role.UsersRead, "managers"},
	"POST /api/v1/users":                 {role.UsersManage, "admins"},
	"PUT /api/v1/users/{id}":             {role.UsersManage, "admins"},
	"PUT /api/v1/users/{id}/password":    {role.UsersManage, "admins"},
	"PUT /api/v1/users/me/language":      {"", "any"},
	"DELETE /api/v1/users/{id}":          {role.UsersManage, "admins"},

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
	"PUT /api/v1/launcher/pins":                                                 {"", "any"},
	"POST /api/v1/launcher/feedback":                                            {"", "any"},
	"PUT /api/v1/launcher/choices/{slug}":                                       {"", "any"},
	"GET /api/v1/apps/{slug}/releases":                                          {role.AppsManage, "admins"},
	"PUT /api/v1/apps/{slug}/channels/{name}":                                   {role.AppsManage, "admins"},
	"PUT /api/v1/apps/{slug}/stable-follows-deploys":                            {role.AppsManage, "admins"},
	"GET /api/v1/apps/{slug}/trials":                                            {role.AppsManage, "admins"},
	"GET /apps/{slug}/{rest...}":                                                {"", "public"},
	"GET /api/v1/apps":                                                          {role.AppsManage, "admins"},
	"POST /api/v1/apps":                                                         {role.AppsManage, "admins"},
	"PUT /api/v1/apps/{slug}":                                                   {role.AppsManage, "admins"},
	"POST /api/v1/apps/{slug}/move":                                             {role.AppsManage, "admins"},
	"GET /api/v1/apps/{slug}/feedback":                                          {role.AppsManage, "admins"},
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
	"GET /api/v1/vault/types":                                                   {"", "documents"},
	"POST /api/v1/vault/search":                                                 {"", "documents"},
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
	for _, pattern := range []string{
		"GET /api/v1/vault/types", "POST /api/v1/vault/search", "GET /api/v1/vault/by-subject/{kind}/{id}",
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
		if rule.audience == "public" {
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

	rt := buildRouter(testConfig(), api.svc, api.tokens)
	registered := map[string]bool{}
	for _, r := range rt.routes {
		registered[r.pattern] = true
		want, ok := policy[r.pattern]
		if !ok {
			t.Errorf("route %q has no entry in the policy table", r.pattern)
			continue
		}
		if r.access.public != (want.audience == "public") || r.access.perm != want.perm || !slices.Equal(r.access.anyOf, anyOf[r.pattern]) {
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
		if rule.audience == "public" {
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
				others := slices.DeleteFunc(slices.Clone(all), func(p role.Permission) bool { return slices.Contains(need, p) })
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

	rec := api.do(t, "POST", "/api/v1/auth/login", "", map[string]string{"email": "ADMIN@example.com", "password": "password123"})
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d: %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("login response must not be cached")
	}
	var resp struct {
		AccessToken string          `json:"access_token"`
		TokenType   string          `json:"token_type"`
		User        json.RawMessage `json:"user"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.TokenType != "Bearer" || resp.AccessToken == "" {
		t.Fatalf("login response = %s", rec.Body)
	}
	if strings.Contains(string(resp.User), "password") || strings.Contains(string(resp.User), "h:") {
		t.Errorf("user JSON leaks the password hash: %s", resp.User)
	}

	if rec := api.do(t, "GET", "/api/v1/users/me", resp.AccessToken, nil); rec.Code != http.StatusOK {
		t.Errorf("me with issued token = %d", rec.Code)
	}
	if rec := api.do(t, "POST", "/api/v1/auth/login", "", map[string]string{"email": "admin@example.com", "password": "wrong-pass"}); rec.Code != http.StatusUnauthorized {
		t.Errorf("wrong password = %d, want 401", rec.Code)
	}
	if rec := api.do(t, "POST", "/api/v1/auth/login", "", map[string]any{"email": "admin@example.com", "password": "password123", "role": "admin"}); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown field = %d, want 400", rec.Code)
	}
}

func TestLoginRateLimited(t *testing.T) {
	api := newTestAPI(t)
	cfg := config{LoginRateLimit: 2, LoginRateInterval: time.Minute, RequestTimeout: 5 * time.Second}
	api.handler = routes(cfg, api.svc, api.tokens, testLogger)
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
	api.svc.security = security.NewService(api.log, securityConfig(cfg))
	api.handler = routes(cfg, api.svc, api.tokens, testLogger)
	login := func(client, email, password string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"email": email, "password": password})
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
	api.handler = routes(cfg, api.svc, api.tokens, testLogger)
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
