package roletest

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/remisb/foundation/access"
	"github.com/remisb/foundation/kit"

	"github.com/remisb/ppe-next2/internal/domain/role"
)

// MemAccess is access's Repository in memory, for the API's tests without
// a database: they run the access.Service the API runs (A12-2b), over this.
// A failed InTx puts back what its fn changed, as a transaction would.
type MemAccess struct {
	mu       sync.Mutex
	roles    map[uuid.UUID]access.Role
	grants   map[uuid.UUID]access.Grant
	versions map[string]int64
}

var _ access.Repository = (*MemAccess)(nil)

// NewMemAccess is access as role.NewAccess configures it, over a MemAccess,
// with principals telling who is active, its changes recorded nowhere, and
// the built-ins in place.
func NewMemAccess(principals access.Principals, opts ...role.AccessOption) (*access.Service, *MemAccess, error) {
	m := &MemAccess{roles: map[uuid.UUID]access.Role{}, grants: map[uuid.UUID]access.Grant{}, versions: map[string]int64{}}
	acc, err := role.NewAccessOver(m, principals, discard{}, 12*time.Hour, kit.SystemClock(), opts...)
	if err != nil {
		return nil, nil, err
	}
	return acc, m, acc.EnsureBuiltins(context.Background())
}

type discard struct{}

func (discard) Record(context.Context, pgx.Tx, ...kit.Event) error { return nil }

// PutRole stores a role as it is, unchecked: a test's role of any actions.
func (m *MemAccess) PutRole(r access.Role) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r.CreatedAt.IsZero() {
		r.CreatedAt, r.UpdatedAt = time.Now(), time.Now()
	}
	m.roles[r.ID] = r
	m.bumpHoldersLocked(r.ID)
}

// Give grants user the roles tenant-wide, unchecked, and bumps their version.
func (m *MemAccess) Give(user uuid.UUID, roleIDs ...uuid.UUID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range roleIDs {
		g := access.Grant{ID: uuid.New(), PrincipalKind: kit.PrincipalUser, PrincipalID: user, RoleID: r,
			Scope: kit.TenantScope(kit.DefaultTenant), GrantedAt: time.Now()}
		if !m.hasLocked(g) {
			m.grants[g.ID] = g
		}
	}
	m.versions[key(kit.PrincipalUser, user)]++
}

// Take removes user's tenant-wide grants of the roles (all with none), and
// bumps their version.
func (m *MemAccess) Take(user uuid.UUID, roleIDs ...uuid.UUID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, g := range m.grants {
		if g.PrincipalKind == kit.PrincipalUser && g.PrincipalID == user && (len(roleIDs) == 0 || slices.Contains(roleIDs, g.RoleID)) {
			delete(m.grants, id)
		}
	}
	m.versions[key(kit.PrincipalUser, user)]++
}

func (m *MemAccess) hasLocked(g access.Grant) bool {
	for _, o := range m.grants {
		if o.PrincipalKind == g.PrincipalKind && o.PrincipalID == g.PrincipalID && o.RoleID == g.RoleID && o.Scope == g.Scope {
			return true
		}
	}
	return false
}

func (m *MemAccess) bumpHoldersLocked(roleID uuid.UUID) {
	for _, g := range m.grants {
		if g.RoleID == roleID {
			m.versions[key(g.PrincipalKind, g.PrincipalID)]++
		}
	}
}

func key(kind kit.PrincipalKind, id uuid.UUID) string { return string(kind) + ":" + id.String() }

func (m *MemAccess) InTx(_ context.Context, fn func(pgx.Tx) error) error {
	m.mu.Lock()
	roles, grants, versions := maps.Clone(m.roles), maps.Clone(m.grants), maps.Clone(m.versions)
	m.mu.Unlock()
	if err := fn(nil); err != nil {
		m.mu.Lock()
		m.roles, m.grants, m.versions = roles, grants, versions
		m.mu.Unlock()
		return err
	}
	return nil
}

func (m *MemAccess) Roles(context.Context) ([]access.Role, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]access.Role, 0, len(m.roles))
	for _, r := range m.roles {
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b access.Role) int { return strings.Compare(a.ID.String(), b.ID.String()) })
	return out, nil
}

func (m *MemAccess) Role(_ context.Context, id uuid.UUID) (access.Role, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.roles[id]
	if !ok {
		return access.Role{}, access.ErrRoleNotFound
	}
	return r, nil
}

func (m *MemAccess) SaveRole(_ context.Context, _ pgx.Tx, r access.Role) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, o := range m.roles {
		if o.ID != r.ID && strings.EqualFold(o.Name, r.Name) {
			return access.ErrRoleNameTaken
		}
	}
	m.roles[r.ID] = r
	return nil
}

func (m *MemAccess) DeleteRole(_ context.Context, _ pgx.Tx, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.roles[id]; !ok {
		return access.ErrRoleNotFound
	}
	for _, g := range m.grants {
		if g.RoleID == id {
			return access.ErrRoleInUse
		}
	}
	delete(m.roles, id)
	return nil
}

func (m *MemAccess) RoleInUse(_ context.Context, _ pgx.Tx, id uuid.UUID) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, g := range m.grants {
		if g.RoleID == id {
			return true, nil
		}
	}
	return false, nil
}

func (m *MemAccess) Grants(_ context.Context, kind kit.PrincipalKind, id uuid.UUID) ([]access.Grant, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []access.Grant
	for _, g := range m.grants {
		if g.PrincipalKind == kind && g.PrincipalID == id {
			out = append(out, g)
		}
	}
	return out, nil
}

func (m *MemAccess) Grant(_ context.Context, _ pgx.Tx, id uuid.UUID) (access.Grant, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.grants[id]
	if !ok {
		return access.Grant{}, access.ErrGrantNotFound
	}
	return g, nil
}

func (m *MemAccess) AddGrant(_ context.Context, _ pgx.Tx, g access.Grant) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.hasLocked(g) {
		return access.ErrGrantExists
	}
	if _, ok := m.roles[g.RoleID]; !ok {
		return errors.New("roletest: a grant of no role")
	}
	m.grants[g.ID] = g
	return nil
}

func (m *MemAccess) RemoveGrant(_ context.Context, _ pgx.Tx, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.grants, id)
	return nil
}

func (m *MemAccess) Holders(_ context.Context, _ pgx.Tx, roleID uuid.UUID) ([]access.Grant, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []access.Grant
	for _, g := range m.grants {
		if g.RoleID == roleID {
			out = append(out, g)
		}
	}
	slices.SortFunc(out, func(a, b access.Grant) int { return a.GrantedAt.Compare(b.GrantedAt) })
	return out, nil
}

func (m *MemAccess) Version(_ context.Context, kind kit.PrincipalKind, id uuid.UUID) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.versions[key(kind, id)], nil
}

func (m *MemAccess) BumpVersion(_ context.Context, _ pgx.Tx, kind kit.PrincipalKind, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.versions[key(kind, id)]++
	return nil
}

func (m *MemAccess) LockGuard(context.Context, pgx.Tx) error { return nil }
