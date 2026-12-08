package user

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/domain/role"
)

// Repository is the persistence the user service needs. Implementations only
// read and write rows; they translate storage errors into this package's
// sentinels and never validate or invent values.
//
// A user is PPE's row and identity's user (A12-4b): each write changes both
// in one transaction, identity through its own methods, which hash the
// password, end the user's sign-ins when the password changes or the account
// is deactivated or deleted, and write the security log.
//
// guard is a role at least one active, live user must still hold after an
// Update or Delete (the Administrator); the write is rolled back with
// ErrLastAdministrator otherwise. uuid.Nil checks nothing.
type Repository interface {
	// Every write records its audit events in the same transaction.

	// Create writes the user with password, the roles they hold, and ev.
	Create(ctx context.Context, u User, password string, ev audit.Event) error
	// Get is the live user with their live roles, or ErrNotFound.
	Get(ctx context.Context, id uuid.UUID) (User, error)
	// ByEmail matches case-insensitively among live users, or ErrNotFound.
	ByEmail(ctx context.Context, email string) (User, error)
	// List is every live user by name, ignoring case.
	List(ctx context.Context) ([]User, error)
	// Update writes email, name, roles, is_active, updated_at and updated_by,
	// and evs (none for none); deactivating ends the user's sign-ins.
	Update(ctx context.Context, u User, guard uuid.UUID, evs []audit.Event) error
	// SetPassword sets a live user's password (by someone who manages
	// users), ending their sign-ins, and writes ev, or is ErrNotFound.
	SetPassword(ctx context.Context, id uuid.UUID, password string, at time.Time, by uuid.UUID, ev audit.Event) error
	// ResetSecondFactor clears a live user's authenticator app (identity's
	// ResetTOTPIn), ending their sign-ins, and writes ev, or is ErrNotFound;
	// by is uuid.Nil for the reset command, which marks nothing changed on
	// the user's row.
	ResetSecondFactor(ctx context.Context, id uuid.UUID, at time.Time, by uuid.UUID, ev audit.Event) error
	// ChangePassword changes self's own password after checking current
	// (a wrong one is ErrInvalid naming current_password), ending their other
	// sign-ins (keep, the one they changed it in, stays), and writes ev.
	ChangePassword(ctx context.Context, self, keep uuid.UUID, current, next string, at time.Time, ev audit.Event) error
	// SetLanguage sets a live user's interface language, or ErrNotFound.
	SetLanguage(ctx context.Context, id uuid.UUID, lang string, at time.Time, by uuid.UUID, ev audit.Event) error
	// Delete soft-deletes a live user, ending their sign-ins, and writes ev,
	// or is ErrNotFound; their grants in access stay.
	Delete(ctx context.Context, id uuid.UUID, at time.Time, by uuid.UUID, guard uuid.UUID, ev audit.Event) error
}

// Roles is what the user service asks about roles (the role service).
type Roles interface {
	// Permissions are those the live roles among ids grant.
	Permissions(ctx context.Context, ids []uuid.UUID) ([]role.Permission, error)
	// PermissionsOf are what user id's roles grant now.
	PermissionsOf(ctx context.Context, userID uuid.UUID) ([]role.Permission, error)
	// Missing returns the ids that name no live role.
	Missing(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error)
}
