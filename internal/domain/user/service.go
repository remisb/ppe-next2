package user

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/domain/role"
)

// Audit event names written by this service, all of entity type "user".
// Password events record that it happened, never a value.
const (
	// EventCreated: name, email, role ids and activity; never the password.
	EventCreated = "user.created"
	// EventUpdated: the changed name or email from an edit, or the language
	// the user set.
	EventUpdated = "user.updated"
	// EventRolesChanged: role_ids before and after.
	EventRolesChanged = "user.roles_changed"
	// EventActivated, EventDeactivated: an edit's change of activity.
	EventActivated   = "user.activated"
	EventDeactivated = "user.deactivated"
	// EventPasswordChanged: the user changed their own password.
	EventPasswordChanged = "user.password_changed"
	// EventPasswordReset: someone who manages users set a new password.
	EventPasswordReset = "user.password_reset"
	// EventDeleted: a soft delete.
	EventDeleted = "user.deleted"
	// EventSecondFactorReset: the user's authenticator app was cleared, by
	// someone who manages users or by the reset command on the server (no
	// actor, which the Audit log shows as no one signed in); it holds no value.
	EventSecondFactorReset = "user.second_factor_reset"
	auditEntity            = "user"
)

// event is an audit event on user id by actor.
func (s *Service) event(actor uuid.UUID, name string, id uuid.UUID, at time.Time, before, after any) (audit.Event, error) {
	return audit.New(s.newID(), &actor, name, auditEntity, id, at, before, after)
}

// noRoles knows no roles: every id is accepted and grants nothing, so nothing
// is refused for permissions. Production always passes WithRoles.
type noRoles struct{}

// Permissions grants nothing.
func (noRoles) Permissions(context.Context, []uuid.UUID) ([]role.Permission, error) { return nil, nil }

// PermissionsOf grants nothing.
func (noRoles) PermissionsOf(context.Context, uuid.UUID) ([]role.Permission, error) { return nil, nil }

// Missing accepts every id.
func (noRoles) Missing(context.Context, []uuid.UUID) ([]uuid.UUID, error) { return nil, nil }

// Service owns user policy: validation, IDs and timestamps, and who may
// give which roles to whom. Passwords and sign-ins are the foundation's
// identity module's (A12-4b), which the repository changes with the user.
type Service struct {
	repo  Repository
	roles Roles
	// guard is the role some active user must always hold (WithGuardRole).
	guard uuid.UUID
	now   func() time.Time
	newID func() uuid.UUID
}

// Option configures a Service.
type Option func(*Service)

// WithClock replaces the clock (UTC, microseconds, as Postgres stores them).
func WithClock(now func() time.Time) Option { return func(s *Service) { s.now = now } }

// WithRoles checks role ids and permissions against the role service: a user
// may give, take away or manage only what their own roles allow.
func WithRoles(roles Roles) Option { return func(s *Service) { s.roles = roles } }

// WithGuardRole keeps at least one active user holding role id (the
// Administrator): a change that would leave none is ErrLastAdministrator.
func WithGuardRole(id uuid.UUID) Option { return func(s *Service) { s.guard = id } }

// NewService is the user service over repo. Without WithRoles and
// WithGuardRole it checks no permissions and guards no role.
func NewService(repo Repository, opts ...Option) *Service {
	s := &Service{
		repo:  repo,
		roles: noRoles{},
		now:   func() time.Time { return time.Now().UTC().Truncate(time.Microsecond) },
		newID: uuid.New,
	}
	for _, o := range opts {
		o(s)
	}
	return s
}

// Create adds a user on behalf of actor: active, in English, with
// user.created. Every role must be live, and the actor may give only what
// role.MayGrant allows (ErrNotPermitted).
func (s *Service) Create(ctx context.Context, p CreateParams, actor uuid.UUID) (User, error) {
	if actor == uuid.Nil {
		return User{}, fieldError("actor", "is required")
	}
	if err := p.Validate(); err != nil {
		return User{}, err
	}
	if err := s.knownRoles(ctx, p.RoleIDs); err != nil {
		return User{}, err
	}
	if err := s.mayGrant(ctx, actor, p.RoleIDs); err != nil {
		return User{}, err
	}
	return s.create(ctx, p, func(uuid.UUID) uuid.UUID { return actor })
}

// Bootstrap creates a user holding roleIDs (the first administrator),
// attributed to itself. It exists for the first account, when there is no
// other user to act as the creator.
func (s *Service) Bootstrap(ctx context.Context, email, name, password string, roleIDs []uuid.UUID) (User, error) {
	p := CreateParams{Email: email, Name: name, Password: password, RoleIDs: roleIDs}
	if err := p.Validate(); err != nil {
		return User{}, err
	}
	if err := s.knownRoles(ctx, p.RoleIDs); err != nil {
		return User{}, err
	}
	return s.create(ctx, p, func(self uuid.UUID) uuid.UUID { return self })
}

// knownRoles refuses ids that name no live role.
func (s *Service) knownRoles(ctx context.Context, ids []uuid.UUID) error {
	missing, err := s.roles.Missing(ctx, ids)
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		return fieldError("role_ids", "contains unknown role "+missing[0].String())
	}
	return nil
}

// mayGrant refuses giving or taking away roleIDs when the actor may not grant
// what they hold (role.MayGrant): only whoever manages roles may grant any
// permission; anyone else only what their own roles allow.
func (s *Service) mayGrant(ctx context.Context, actor uuid.UUID, roleIDs []uuid.UUID) error {
	if len(roleIDs) == 0 {
		return nil
	}
	perms, err := s.roles.Permissions(ctx, roleIDs)
	if err != nil {
		return err
	}
	mine, err := s.roles.PermissionsOf(ctx, actor)
	if err != nil {
		return err
	}
	if !role.MayGrant(perms, mine) {
		return ErrNotPermitted
	}
	return nil
}

// create writes the new user with their password, attributed to
// actorFor(its own id).
func (s *Service) create(ctx context.Context, p CreateParams, actorFor func(self uuid.UUID) uuid.UUID) (User, error) {
	now := s.now()
	id := s.newID()
	actor := actorFor(id)
	u := User{
		ID:              id,
		Email:           p.Email,
		Name:            p.Name,
		RoleIDs:         p.RoleIDs,
		IsActive:        true,
		Language:        LangEnglish,
		CreatedAt:       now,
		UpdatedAt:       now,
		CreatedByUserID: actor,
		UpdatedByUserID: actor,
	}
	ev, err := s.event(actor, EventCreated, id, now, nil, map[string]any{
		"name": u.Name, "email": u.Email, "role_ids": u.RoleIDs, "is_active": u.IsActive})
	if err != nil {
		return User{}, err
	}
	if err := s.repo.Create(ctx, u, p.Password, ev); err != nil {
		return User{}, err
	}
	return u, nil
}

// Get is the live user, or ErrNotFound.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (User, error) {
	return s.repo.Get(ctx, id)
}

// ByEmail is the live user with that email, whatever its case, or ErrNotFound.
func (s *Service) ByEmail(ctx context.Context, email string) (User, error) {
	return s.repo.ByEmail(ctx, normalizeEmail(email))
}

// List is every live user by name.
func (s *Service) List(ctx context.Context) ([]User, error) {
	return s.repo.List(ctx)
}

// Update replaces the profile fields of user id. Unless the actor manages
// roles, they may manage only a user whose roles grant nothing beyond the
// actor's own, and give or take away only such roles. An actor cannot deactivate themselves or take
// managing users or roles away from themselves, which would lock them out
// mid-session. Deactivating a user ends their sign-ins (identity, in the
// repository's transaction); a role change reaches their next request. Each
// kind of change is recorded:
// user.updated (name, email), user.roles_changed, user.activated/deactivated.
func (s *Service) Update(ctx context.Context, id uuid.UUID, p UpdateParams, actor uuid.UUID) (User, error) {
	if actor == uuid.Nil {
		return User{}, fieldError("actor", "is required")
	}
	if err := p.Validate(); err != nil {
		return User{}, err
	}
	u, err := s.repo.Get(ctx, id)
	if err != nil {
		return User{}, err
	}
	if err := s.knownRoles(ctx, p.RoleIDs); err != nil {
		return User{}, err
	}
	if err := s.mayGrant(ctx, actor, append(slices.Clone(u.RoleIDs), changedRoles(u.RoleIDs, p.RoleIDs)...)); err != nil {
		return User{}, err
	}
	if id == actor {
		if !p.IsActive {
			return User{}, fieldError("is_active", "cannot be false for your own account")
		}
		if err := s.keepsOwnAccess(ctx, actor, p.RoleIDs); err != nil {
			return User{}, err
		}
	}
	now := s.now()
	var evs []audit.Event
	add := func(name string, before, after any) error {
		ev, err := s.event(actor, name, id, now, before, after)
		if err == nil {
			evs = append(evs, ev)
		}
		return err
	}
	before, after := map[string]any{}, map[string]any{}
	if u.Name != p.Name {
		before["name"], after["name"] = u.Name, p.Name
	}
	if u.Email != p.Email {
		before["email"], after["email"] = u.Email, p.Email
	}
	if len(after) > 0 {
		if err := add(EventUpdated, before, after); err != nil {
			return User{}, err
		}
	}
	if !slices.Equal(u.RoleIDs, p.RoleIDs) {
		if err := add(EventRolesChanged, map[string]any{"role_ids": u.RoleIDs}, map[string]any{"role_ids": p.RoleIDs}); err != nil {
			return User{}, err
		}
	}
	if u.IsActive != p.IsActive {
		name := EventDeactivated
		if p.IsActive {
			name = EventActivated
		}
		if err := add(name, nil, nil); err != nil {
			return User{}, err
		}
	}
	u.Email = p.Email
	u.Name = p.Name
	u.RoleIDs = p.RoleIDs
	u.IsActive = p.IsActive
	u.UpdatedAt = now
	u.UpdatedByUserID = actor
	if err := s.repo.Update(ctx, u, s.guard, evs); err != nil {
		return User{}, err
	}
	return u, nil
}

// keepsOwnAccess refuses the actor's own new roles when they would drop
// managing users or roles, which the actor holds now.
func (s *Service) keepsOwnAccess(ctx context.Context, actor uuid.UUID, roleIDs []uuid.UUID) error {
	mine, err := s.roles.PermissionsOf(ctx, actor)
	if err != nil {
		return err
	}
	after, err := s.roles.Permissions(ctx, roleIDs)
	if err != nil {
		return err
	}
	for _, keep := range []role.Permission{role.UsersManage, role.RolesManage} {
		if slices.Contains(mine, keep) && !slices.Contains(after, keep) {
			return fieldError("role_ids", "cannot take "+string(keep)+" from your own account")
		}
	}
	return nil
}

// changedRoles are the ids in one of a and b and not the other.
func changedRoles(a, b []uuid.UUID) []uuid.UUID {
	var out []uuid.UUID
	for _, id := range a {
		if !slices.Contains(b, id) {
			out = append(out, id)
		}
	}
	for _, id := range b {
		if !slices.Contains(a, id) {
			out = append(out, id)
		}
	}
	return out
}

// MayManage is nil when actor may manage user id (ending their sessions on
// Security, as well as resetting their password and deleting them here):
// ErrNotPermitted when id holds permissions actor may not grant, so a user who
// manages users but not roles cannot take over an administrator's account;
// ErrNotFound when there is no such user.
func (s *Service) MayManage(ctx context.Context, id, actor uuid.UUID) error {
	return s.mayManage(ctx, id, actor)
}

// mayManage is MayManage.
func (s *Service) mayManage(ctx context.Context, id, actor uuid.UUID) error {
	u, err := s.repo.Get(ctx, id)
	if err != nil {
		return err
	}
	return s.mayGrant(ctx, actor, u.RoleIDs)
}

// SetPassword replaces a user's password without knowing the old one (a reset
// by someone who manages users, who must be allowed to manage them), and ends
// every sign-in of theirs, with user.password_reset, which holds no value.
func (s *Service) SetPassword(ctx context.Context, id uuid.UUID, password string, actor uuid.UUID) error {
	if actor == uuid.Nil {
		return fieldError("actor", "is required")
	}
	if err := s.mayManage(ctx, id, actor); err != nil {
		return err
	}
	if err := validatePassword(password); err != nil {
		return err
	}
	now := s.now()
	ev, err := s.event(actor, EventPasswordReset, id, now, nil, nil)
	if err != nil {
		return err
	}
	return s.repo.SetPassword(ctx, id, password, now, actor, ev)
}

// ResetSecondFactor clears another user's authenticator app and recovery
// codes and ends their sign-ins (a lost phone), by someone who manages users
// and may manage them (A12-5c); they set up a new one at their next
// sign-in. One's own is refused: identity would end the sign-in asking. It
// records user.second_factor_reset naming the actor, with no values; none to
// reset is identity's ErrNoTOTPToReset (409).
func (s *Service) ResetSecondFactor(ctx context.Context, id uuid.UUID, actor uuid.UUID) error {
	if actor == uuid.Nil {
		return fieldError("actor", "is required")
	}
	if id == actor {
		return fieldError("id", "cannot be your own account")
	}
	if err := s.mayManage(ctx, id, actor); err != nil {
		return err
	}
	now := s.now()
	ev, err := s.event(actor, EventSecondFactorReset, id, now, nil, nil)
	if err != nil {
		return err
	}
	return s.repo.ResetSecondFactor(ctx, id, now, actor, ev)
}

// ResetSecondFactorByCommand clears live user id's authenticator app and
// recovery codes and ends their sign-ins, as the reset command on the server
// does (api -reset-second-factor): an Administrator who lost theirs gets
// back in so, setting one up again at the next sign-in. No one is its actor:
// user.second_factor_reset records none, and no values.
func (s *Service) ResetSecondFactorByCommand(ctx context.Context, id uuid.UUID) error {
	now := s.now()
	ev, err := audit.New(s.newID(), nil, EventSecondFactorReset, auditEntity, id, now, nil, nil)
	if err != nil {
		return err
	}
	return s.repo.ResetSecondFactor(ctx, id, now, uuid.Nil, ev)
}

// ChangePassword lets a user replace their own password after proving the
// current one (a wrong one is ErrInvalid naming current_password), with
// user.password_changed. Their other sign-ins end; keep, the one they changed
// it in, stays.
func (s *Service) ChangePassword(ctx context.Context, self, keep uuid.UUID, current, next string) error {
	if self == uuid.Nil {
		return fieldError("actor", "is required")
	}
	if err := validatePassword(next); err != nil {
		return err
	}
	now := s.now()
	ev, err := s.event(self, EventPasswordChanged, self, now, nil, nil)
	if err != nil {
		return err
	}
	return s.repo.ChangePassword(ctx, self, keep, current, next, now, ev)
}

// SetLanguage sets the signed-in user's own interface language; no one sets
// another's. It returns the updated user.
func (s *Service) SetLanguage(ctx context.Context, self uuid.UUID, lang string) (User, error) {
	if self == uuid.Nil {
		return User{}, fieldError("actor", "is required")
	}
	if err := validateLanguage(lang); err != nil {
		return User{}, err
	}
	cur, err := s.repo.Get(ctx, self)
	if err != nil {
		return User{}, err
	}
	if cur.Language == lang {
		return cur, nil
	}
	now := s.now()
	ev, err := s.event(self, EventUpdated, self, now, map[string]any{"language": cur.Language}, map[string]any{"language": lang})
	if err != nil {
		return User{}, err
	}
	if err := s.repo.SetLanguage(ctx, self, lang, now, self, ev); err != nil {
		return User{}, err
	}
	return s.repo.Get(ctx, self)
}

// Delete soft-deletes user id, which ends their sign-ins. Deleting your own
// account is refused.
func (s *Service) Delete(ctx context.Context, id uuid.UUID, actor uuid.UUID) error {
	if actor == uuid.Nil {
		return fieldError("actor", "is required")
	}
	if id == actor {
		return fieldError("id", "cannot delete your own account")
	}
	if err := s.mayManage(ctx, id, actor); err != nil {
		return err
	}
	now := s.now()
	ev, err := s.event(actor, EventDeleted, id, now, nil, nil)
	if err != nil {
		return err
	}
	return s.repo.Delete(ctx, id, now, actor, s.guard, ev)
}
