package user

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/remisb/foundation/identity"
	"github.com/remisb/foundation/kit"
	"github.com/remisb/foundation/kit/apperr"
)

// Identity is the foundation's identity module (A12-4b), which holds each
// user's email, password and whether they may sign in, ends their sign-ins
// and writes the security log. The repository changes it in the user's
// transaction: *identity.Service.
type Identity interface {
	CreateUserIn(ctx context.Context, tx pgx.Tx, p kit.Principal, in identity.CreateUserParams) (identity.User, error)
	UpdateUserIn(ctx context.Context, tx pgx.Tx, p kit.Principal, id uuid.UUID, in identity.UpdateUserParams) (identity.User, error)
	SetPasswordIn(ctx context.Context, tx pgx.Tx, p kit.Principal, id uuid.UUID, pw string) error
	ChangePasswordIn(ctx context.Context, tx pgx.Tx, p kit.Principal, current, next string) error
	DeleteUserIn(ctx context.Context, tx pgx.Tx, p kit.Principal, id uuid.UUID) error
	ResetTOTPIn(ctx context.Context, tx pgx.Tx, p kit.Principal, id uuid.UUID) error
}

var _ Identity = (*identity.Service)(nil)

// systemFor is the principal the repository passes identity for a change
// actor makes: the system, which identity lets through, because this
// service has checked the actor's permissions and its own rules already;
// actor is who identity's security log names (a password set, a session
// ended by an administrator).
func systemFor(actor uuid.UUID) kit.Principal {
	return kit.Principal{Kind: kit.PrincipalSystem, UserID: actor, Tenant: kit.DefaultTenant}
}

// identityError maps identity's refusals onto this package's, as the apps
// know them: a wrong current password names current_password, a password
// identity refuses names passwordField, and the role package's refusals
// (identity's access checks go through role.Grants) are roleError's.
func identityError(err error, passwordField string) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, identity.ErrEmailTaken):
		return ErrEmailTaken
	case errors.Is(err, identity.ErrUserNotFound):
		return ErrNotFound
	case errors.Is(err, identity.ErrWrongPassword):
		return fieldError("current_password", "is incorrect")
	case errors.Is(err, identity.ErrWeakPassword):
		if passwordField == "" {
			passwordField = "password"
		}
		return fieldError(passwordField, "must be 8 to 72 bytes, and not your email")
	case errors.Is(err, identity.ErrNotYourself):
		return fieldError("id", "cannot be your own account")
	}
	if mapped := roleError(err); mapped != err {
		return mapped
	}
	if e, ok := apperr.As(err); ok && e.Kind == apperr.Invalid {
		field := e.Field
		if field == "" {
			field = "user"
		}
		return fieldError(field, e.Detail)
	}
	return err
}
