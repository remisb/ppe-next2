package role

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/foundation/access"
	"github.com/remisb/foundation/access/accesspg"
	"github.com/remisb/foundation/identity"
	"github.com/remisb/foundation/kit"
	"github.com/remisb/foundation/kit/apperr"

	"github.com/remisb/ppe-next2/internal/audit"
)

// Roles live in the foundation's access module since A12-2a (migration
// 0077): access.roles, role_actions and grants, each user's roles as
// tenant-wide grants. This package keeps its API and rules; AccessRepository
// stores through access.Service, which also records the changes
// (access.role_created … access.grant_removed).

// The events access records for roles and users' roles since A12-2a:
// entity types access.role and access.grant. role.created … role.deleted
// (EventCreated …) are the history from before.
const (
	EventAccessRoleCreated   = "access.role_created"
	EventAccessRoleUpdated   = "access.role_updated"
	EventAccessRoleDeleted   = "access.role_deleted"
	EventAccessBuiltinSynced = "access.builtin_synced"
	EventAccessGrantAdded    = "access.grant_added"
	EventAccessGrantRemoved  = "access.grant_removed"
)

// Actions registers PPE's catalogue with the foundation's registry: every
// permission but those access itself registers. None implies another: a
// permission's requirements are checked when a role is saved, never granted
// with it (Config.ValidateRole).
type Actions struct{}

// Name is "ppe".
func (Actions) Name() string { return "ppe" }

// Register adds the catalogue's actions access and identity do not (since
// A12-4b identity registers identity.user.read and identity.user.write, the
// latter implying the former and asking a recent sign-in, as PPE's user
// routes do).
func (Actions) Register(r *kit.Registry) {
	var specs []kit.ActionSpec
	for _, info := range catalogue {
		switch kit.Action(info.Key) {
		case access.WriteRoles, identity.ReadUsers, identity.WriteUsers:
			continue
		}
		specs = append(specs, kit.ActionSpec{Action: kit.Action(info.Key)})
	}
	r.Actions(specs...)
}

// Registry is the foundation's registry of PPE's actions with access's and
// identity's (A12-4b: identity checks its own, which only the system passes),
// and more's (App Launcher's schema and tiles, A15-3c).
func Registry(more ...kit.Module) (*kit.Registry, error) {
	return kit.NewRegistry(append([]kit.Module{access.Module{}, accesspg.Module{}, identity.Module{}, Actions{}}, more...)...)
}

// NewAccess is the access service PPE's roles live in, over pool: the seven
// built-ins (Administrator locked and guarded, the others' permissions
// editable), PPE's granting rule (managing roles grants any; managing users
// grants what one holds), a recent sign-in within recent for step-up, and a
// role's permissions needing their requirements. Its changes go on the
// audit trail at clock's time.
func NewAccess(pool *pgxpool.Pool, recent time.Duration, clock kit.Clock, opts ...AccessOption) (*access.Service, error) {
	return NewAccessOver(accesspg.New(pool), users{pool}, audit.Auditor{Now: clock.Now}, recent, clock, opts...)
}

// AccessOption adds to access's configuration what PPE's other packages
// declare: the employee's field groups, the vault's labels (A12-2b).
type AccessOption func(*access.Config)

// WithAuthorization gives access the field groups Mask hides and the labels
// Check requires, as the API's authorizer.
func WithAuthorization(fields map[string]map[string]kit.Action, labels map[string]kit.Action) AccessOption {
	return func(c *access.Config) { c.Fields, c.Labels = fields, labels }
}

// NewAccessOver is NewAccess over another repository, principals and
// auditor: the API's tests run it in memory (roletest.MemAccess).
func NewAccessOver(repo access.Repository, principals access.Principals, auditor kit.Auditor, recent time.Duration, clock kit.Clock, opts ...AccessOption) (*access.Service, error) {
	reg, err := Registry()
	if err != nil {
		return nil, err
	}
	cfg := access.Config{
		Registry: reg,
		Builtins: accessBuiltins(),
		Grants:   access.GrantPolicy{Read: kit.Action(UsersRead), Grant: kit.Action(UsersManage), Manage: kit.Action(RolesManage)},
		Recent: func(p kit.Principal, now time.Time) bool {
			return !p.AuthTime.IsZero() && now.Sub(p.AuthTime) <= recent
		},
		ValidateRole: validateActions,
		Principals:   principals,
	}
	for _, o := range opts {
		o(&cfg)
	}
	return access.NewService(repo, auditor, clock, cfg)
}

// accessBuiltins are the built-in roles as access declares them: those
// holding a permission of SecondFactorPermissions require a second factor
// (A12-5b), which access keeps at this flag for an edited one.
func accessBuiltins() []access.BuiltinRole {
	out := make([]access.BuiltinRole, 0, len(builtinRoles))
	for _, b := range builtinRoles {
		out = append(out, access.BuiltinRole{
			ID: b.id, Key: b.key, Name: b.name, Description: b.description,
			Actions:     actionsOf(builtins[b.key]),
			RequiresMFA: NeedsSecondFactor(builtins[b.key]),
			Guarded:     b.key == KeyAdmin,
			Editable:    b.key != KeyAdmin,
		})
	}
	return out
}

// validateActions is the catalogue's rule on a role's actions: each known,
// each with its requirements.
func validateActions(actions []kit.Action) error {
	var keys []string
	for _, a := range actions {
		if !IsKnown(string(a)) {
			return fieldError("permissions", "contains unknown permission "+string(a))
		}
		keys = append(keys, string(a))
	}
	if missing := MissingRequirements(Known(keys)); len(missing) > 0 {
		return fieldError("permissions", "need "+strings.Join(missing, ", "))
	}
	return nil
}

func actionsOf(perms []Permission) []kit.Action {
	out := make([]kit.Action, 0, len(perms))
	for _, p := range perms {
		out = append(out, kit.Action(p))
	}
	return out
}

func permissionsOf(actions []kit.Action) []Permission {
	keys := make([]string, 0, len(actions))
	for _, a := range actions {
		keys = append(keys, string(a))
	}
	return Known(keys)
}

// users is access's Principals over the users table: who is active (and not
// deleted), and who still exists.
type users struct{ pool *pgxpool.Pool }

var _ access.LivePrincipals = users{}

// Active and Live read the foundation's identity module, which holds whether
// a user may sign in since A12-4b (migration 0079).
func (u users) Active(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	return u.where(ctx, ids, `active AND deleted_at IS NULL`)
}

func (u users) Live(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	return u.where(ctx, ids, `deleted_at IS NULL`)
}

func (u users) where(ctx context.Context, ids []uuid.UUID, cond string) (map[uuid.UUID]bool, error) {
	rows, err := u.pool.Query(ctx, `SELECT id FROM identity.users WHERE id = ANY($1) AND `+cond, ids)
	if err != nil {
		return nil, err
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]bool, len(found))
	for _, id := range found {
		out[id] = true
	}
	return out, nil
}

// EnsureBuiltins puts the built-in roles where they are missing; an existing
// one keeps its permissions (Administrator's are the code's). The API runs it
// at start-up and -seed-admin before the first administrator.
func EnsureBuiltins(ctx context.Context, acc *access.Service) error {
	return acc.EnsureBuiltins(ctx)
}

var system = kit.Principal{Kind: kit.PrincipalSystem, Tenant: kit.DefaultTenant}

// principalFor is actor as access sees it: the request's own principal
// (kit.PrincipalFrom, set by the API's router since A12-2b) when it is the
// actor's, with its real sign-in time, or a published app's token acting for
// them (A15-2), capped and never stepped up; else actorPrincipal.
func principalFor(ctx context.Context, actor uuid.UUID, now time.Time) kit.Principal {
	if p, ok := kit.PrincipalFrom(ctx); ok && (p.Kind == kit.PrincipalUser || p.Kind == kit.PrincipalAppToken) && p.UserID == actor {
		return p
	}
	return actorPrincipal(actor, now)
}

// actorPrincipal is actor as access sees it outside a request (the seed,
// tests): a user acting with their own grants (no action ceiling), who
// signed in recently. PPE vouches for that: every route that changes roles
// or a user's roles is sensitive (requireSensitive), and a request passes
// its own principal (principalFor).
func actorPrincipal(actor uuid.UUID, now time.Time) kit.Principal {
	return kit.Principal{
		Kind: kit.PrincipalUser, ID: actor, UserID: actor, Tenant: kit.DefaultTenant,
		AuthTime: now, AAL: kit.AAL1, Caps: kit.CapsFull,
	}
}

// AccessRepository is the Repository over access.Service. It reads as the
// system (the routes decided who may), and writes as the actor the role
// records (CreatedByUserID, UpdatedByUserID, DeletedByUserID).
type AccessRepository struct {
	acc *access.Service
	now func() time.Time
}

var _ Repository = (*AccessRepository)(nil)

// NewAccessRepository is the role repository over acc.
func NewAccessRepository(acc *access.Service, now func() time.Time) *AccessRepository {
	return &AccessRepository{acc: acc, now: now}
}

// fromAccess is r as this package answers it: its key, its catalogue
// permissions, locked unless editable, the live users holding it, and
// whether its holders need a second factor.
func fromAccess(r access.Role, counts map[uuid.UUID]int) Role {
	out := Role{
		ID: r.ID, Name: r.Name, Description: r.Description, Permissions: permissionsOf(r.Actions),
		Locked: r.Builtin && !r.Editable, UserCount: counts[r.ID],
		CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC(),
	}
	out.SecondFactor = r.RequiresMFA || NeedsSecondFactor(out.Permissions)
	if r.Key != "" {
		k := r.Key
		out.Key = &k
	}
	return out
}

// Create stores r as a new role and answers its id (access's).
func (a *AccessRepository) Create(ctx context.Context, r Role, _ *audit.Event) (uuid.UUID, error) {
	if r.CreatedByUserID == nil {
		return uuid.Nil, fieldError("actor", "is required")
	}
	stored, err := a.acc.CreateRole(ctx, principalFor(ctx, *r.CreatedByUserID, a.now()), access.RoleParams{
		Name: r.Name, Description: r.Description, Actions: actionsOf(r.Permissions),
	})
	if err != nil {
		return uuid.Nil, translateAccess(err, nil)
	}
	return stored.ID, nil
}

// Get is the role with its user count, or ErrNotFound.
func (a *AccessRepository) Get(ctx context.Context, id uuid.UUID) (Role, error) {
	r, err := a.acc.Role(ctx, system, id)
	if err != nil {
		return Role{}, translateAccess(err, nil)
	}
	counts, err := a.acc.HolderCounts(ctx, system)
	if err != nil {
		return Role{}, err
	}
	return fromAccess(r, counts), nil
}

// List is every role, the built-ins first in their order, then by name.
func (a *AccessRepository) List(ctx context.Context) ([]Role, error) {
	roles, err := a.acc.Roles(ctx, system)
	if err != nil {
		return nil, err
	}
	counts, err := a.acc.HolderCounts(ctx, system)
	if err != nil {
		return nil, err
	}
	out := make([]Role, 0, len(roles))
	for _, r := range roles {
		out = append(out, fromAccess(r, counts))
	}
	return out, nil
}

// Update applies m to the role as it is and stores the result: a role m
// gives DeletedAt is deleted. m's audit event is not written: access records
// its own. access checks again what m did (containment, in use, built-ins).
//
// The read, m and the write are not serialised as PostgresRepository's FOR
// UPDATE did: two edits of one role at once each check the state they read,
// and the later write wins. No one gains a permission by it (access checks
// containment in its own write), and role edits are an administrator's,
// rare and by few. Serialising them needs a lock access does not offer yet.
func (a *AccessRepository) Update(ctx context.Context, id uuid.UUID, m Mutation) (Role, error) {
	cur, err := a.Get(ctx, id)
	if err != nil {
		return Role{}, err
	}
	next, _, err := m(cur)
	if err != nil {
		return Role{}, err
	}
	switch {
	case next.DeletedAt != nil:
		if next.DeletedByUserID == nil {
			return Role{}, fieldError("actor", "is required")
		}
		return next, translateAccess(a.acc.DeleteRole(ctx, principalFor(ctx, *next.DeletedByUserID, a.now()), id), &cur)
	case next.UpdatedByUserID == nil:
		return Role{}, fieldError("actor", "is required")
	}
	if _, err := a.acc.UpdateRole(ctx, principalFor(ctx, *next.UpdatedByUserID, a.now()), id, access.RoleParams{
		Name: next.Name, Description: next.Description, Actions: actionsOf(next.Permissions),
	}); err != nil {
		return Role{}, translateAccess(err, &cur)
	}
	return next, nil
}

// HeldBy is what access holds for user (every grant, cached by their
// version), those the catalogue knows: role.Service.PermissionsOf over access.
func (a *AccessRepository) HeldBy(ctx context.Context, user uuid.UUID) ([]Permission, error) {
	actions, err := a.acc.Held(ctx, kit.Principal{Kind: kit.PrincipalUser, ID: user, UserID: user, Tenant: kit.DefaultTenant, Caps: kit.CapsFull})
	if err != nil {
		return nil, err
	}
	return permissionsOf(actions), nil
}

// Permissions are those of the roles among ids, in catalogue order.
func (a *AccessRepository) Permissions(ctx context.Context, ids []uuid.UUID) ([]Permission, error) {
	roles, err := a.acc.Roles(ctx, system)
	if err != nil {
		return nil, err
	}
	var all []kit.Action
	for _, r := range roles {
		if slices.Contains(ids, r.ID) {
			all = append(all, r.Actions...)
		}
	}
	return permissionsOf(all), nil
}

// OfUser are the roles user id holds by a live tenant-wide grant, in List's order.
func (a *AccessRepository) OfUser(ctx context.Context, userID uuid.UUID) ([]Role, error) {
	grants, err := a.acc.Grants(ctx, system, kit.PrincipalUser, userID)
	if err != nil {
		return nil, err
	}
	now := a.now()
	var held []uuid.UUID
	for _, g := range grants {
		if g.Scope.Type == "tenant" && (g.ExpiresAt == nil || now.Before(*g.ExpiresAt)) {
			held = append(held, g.RoleID)
		}
	}
	// The roles alone, in List's order: their user counts are not wanted
	// here (PermissionsOf, on every request's permissions).
	all, err := a.acc.Roles(ctx, system)
	if err != nil {
		return nil, err
	}
	out := make([]Role, 0, len(held))
	for _, r := range all {
		if slices.Contains(held, r.ID) {
			out = append(out, fromAccess(r, nil))
		}
	}
	return out, nil
}

// Missing returns the ids that name no role.
func (a *AccessRepository) Missing(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	roles, err := a.acc.Roles(ctx, system)
	if err != nil {
		return nil, err
	}
	var out []uuid.UUID
	for _, id := range ids {
		if !slices.ContainsFunc(roles, func(r access.Role) bool { return r.ID == id }) && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out, nil
}

// translateAccess maps access's answers onto this package's, so every answer
// keeps its code and text; cur is the role being changed, when there is one.
func translateAccess(err error, cur *Role) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, access.ErrRoleNotFound):
		return ErrNotFound
	case errors.Is(err, access.ErrRoleNameTaken):
		return ErrNameTaken
	case errors.Is(err, access.ErrRoleInUse):
		return ErrInUse
	case errors.Is(err, access.ErrBuiltin):
		if cur == nil || cur.Locked {
			return ErrBuiltIn
		}
		return fieldError("id", "names a built-in role, which cannot be deleted")
	case errors.Is(err, access.ErrContainment), errors.Is(err, access.ErrStepUp), errors.Is(err, access.ErrLastGuardian):
		return ErrNotPermitted
	}
	if e, ok := apperr.As(err); ok {
		switch {
		case e.Code == "not_found": // access's gate: the actor may not manage roles
			return ErrNotPermitted
		case e.Kind == apperr.Invalid:
			if errors.Is(err, ErrInvalid) {
				return err
			}
			return fieldError(e.Field, e.Detail)
		}
	}
	return err
}

// Grants keeps users' roles in access, in the user's own transaction (the
// user repository's port).
type Grants struct {
	acc *access.Service
	now func() time.Time
}

// NewGrants is the user repository's port to access.
func NewGrants(acc *access.Service, now func() time.Time) *Grants {
	return &Grants{acc: acc, now: now}
}

// ErrUnknownRole: a role id names no role (deleted meanwhile).
var ErrUnknownRole = errors.New("role: unknown role")

// ErrLastGuardian: the write would leave no active user holding
// Administrator.
var ErrLastGuardian = errors.New("role: the last administrator")

// SetRoles makes roleIDs user's roles, in tx, as actor (who may be user,
// editing their own account).
func (g *Grants) SetRoles(ctx context.Context, tx pgx.Tx, actor, user uuid.UUID, roleIDs []uuid.UUID) error {
	_, _, err := g.acc.SetRolesIn(ctx, tx, principalFor(ctx, actor, g.now()), kit.PrincipalUser, user, roleIDs)
	return grantError(err)
}

// Bootstrap gives the first administrator, created by -seed-admin, their
// roles as the system: no one holds a role to give yet.
func (g *Grants) Bootstrap(ctx context.Context, tx pgx.Tx, user uuid.UUID, roleIDs []uuid.UUID) error {
	_, _, err := g.acc.SetRolesIn(ctx, tx, system, kit.PrincipalUser, user, roleIDs)
	return grantError(err)
}

// KeepsGuard is ErrLastGuardian when user, about to stop acting (deactivated
// or deleted), is the last active Administrator.
func (g *Grants) KeepsGuard(ctx context.Context, tx pgx.Tx, user uuid.UUID) error {
	return grantError(g.acc.KeepsGuardians(ctx, tx, user))
}

func grantError(err error) error {
	var pg *pgconn.PgError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, access.ErrLastGuardian):
		return ErrLastGuardian
	case errors.Is(err, access.ErrRoleNotFound), errors.As(err, &pg) && pg.ConstraintName == "grants_role_id_fkey":
		return ErrUnknownRole
	case errors.Is(err, access.ErrContainment), errors.Is(err, access.ErrStepUp):
		return ErrNotPermitted
	}
	if e, ok := apperr.As(err); ok && e.Code == "not_found" {
		return ErrNotPermitted
	}
	return fmt.Errorf("role: grants: %w", err)
}
