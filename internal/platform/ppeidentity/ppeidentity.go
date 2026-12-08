// Package ppeidentity builds the foundation's identity module as PPE runs
// it (A12-4b): over identity's store and links, with the foundation's
// access as its Access and Authorizer (the guard on Administrator through
// a Guard, role.Grants, so its refusal is the role package's), PPE's keys
// (identitykeys: emails indexed by PPE's email hash, the authenticator's
// secret sealed under API_MFA_KEY), and PPE's audit trail. The API and the
// Postgres tests that change users build it here alike.
package ppeidentity

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/remisb/foundation/access"
	"github.com/remisb/foundation/identity"
	"github.com/remisb/foundation/kit"
	"github.com/remisb/foundation/links"

	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/platform/identitykeys"
)

// Guard refuses a change that would leave no active Administrator:
// role.Grants.
type Guard interface {
	KeepsGuard(ctx context.Context, tx pgx.Tx, user uuid.UUID) error
}

// SecondFactor reports whether the actions a user holds need a second
// factor: role.HeldNeedsSecondFactor, passed in, as this package knows no
// domain.
type SecondFactor func(held []kit.Action) bool

// New is identity over repo and ls (identitypg's and NoLinks in production,
// identitytest's in the tests that run without a database), with acc, its
// guard, the second factor's rule, ring's keys, at clock's time, tuned by
// cfg.
func New(repo identity.Repository, ls identity.Links, acc *access.Service, guard Guard, needs SecondFactor, ring identitykeys.Ring, clock kit.Clock, cfg identity.Config) (*identity.Service, error) {
	return identity.NewService(identity.Deps{
		Repository: repo,
		Access:     Access{acc: acc, guard: guard, needs: needs},
		Links:      ls,
		Keys:       ring,
		Authorizer: acc,
		Auditor:    audit.Auditor{Now: clock.Now},
		Clock:      clock,
	}, cfg)
}

// Access is identity's Access: whether a user's roles need a second factor
// (A12-5b), and the guard on Administrator.
type Access struct {
	acc   *access.Service
	guard Guard
	needs SecondFactor
}

var _ identity.Access = Access{}

// RequiresMFA is whether a role user holds is flagged in access (the
// built-ins holding a permission of role.SecondFactorPermissions), or
// whether the actions they hold now need one (needs): a custom role, or a
// built-in edited since, which access keeps at the code's flag.
func (a Access) RequiresMFA(ctx context.Context, user uuid.UUID) (bool, error) {
	if need, err := a.acc.RequiresMFA(ctx, user); err != nil || need || a.needs == nil {
		return need, err
	}
	held, err := a.acc.Held(ctx, kit.Principal{
		Kind: kit.PrincipalUser, ID: user, UserID: user, Tenant: kit.DefaultTenant, Caps: kit.CapsFull,
	})
	if err != nil {
		return false, err
	}
	return a.needs(held), nil
}

// KeepsGuardians is the Guard's KeepsGuard: role.ErrLastGuardian when user
// is the last active Administrator.
func (a Access) KeepsGuardians(ctx context.Context, tx pgx.Tx, user uuid.UUID) error {
	return a.guard.KeepsGuard(ctx, tx, user)
}

// NoLinks is identity's Links in PPE, which sends no invitation or reset
// link: users are made with a password on Administration's Users screen.
// Nothing is issued or found; revoking finds nothing to revoke.
type NoLinks struct{}

var _ identity.Links = NoLinks{}

// ErrNoLinks: PPE issues no identity link.
var ErrNoLinks = errors.New("identity's links are not used in PPE")

// Issue is ErrNoLinks.
func (NoLinks) Issue(context.Context, pgx.Tx, links.IssueParams) (string, links.Link, error) {
	return "", links.Link{}, ErrNoLinks
}

// Peek finds nothing.
func (NoLinks) Peek(context.Context, string, string) (links.Link, error) {
	return links.Link{}, links.ErrNotFound
}

// Redeem finds nothing.
func (NoLinks) Redeem(context.Context, pgx.Tx, string, string) (links.Link, error) {
	return links.Link{}, links.ErrNotFound
}

// RevokeSubject revokes nothing.
func (NoLinks) RevokeSubject(context.Context, pgx.Tx, string, string) (int64, error) { return 0, nil }

// Config is identity's policy for PPE, but for the limits the API's
// configuration sets (sessions, the per-email limit, the timezone): its
// three languages, names up to 200 characters, and bcrypt kept
// (KeepBcrypt) until the move is final, so a rollback to A12-3 still reads
// every password.
func Config() identity.Config {
	return identity.Config{
		Issuer:     "PPE",
		Locales:    []string{"en", "lt", "ru"},
		NameMax:    200,
		KeepBcrypt: true,
	}
}
