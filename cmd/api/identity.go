package main

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	accessmod "github.com/remisb/foundation/access"
	"github.com/remisb/foundation/identity"
	"github.com/remisb/foundation/kit"
	"github.com/remisb/foundation/kit/apperr"

	"github.com/remisb/ppe-next2/internal/domain/role"
	"github.com/remisb/ppe-next2/internal/platform/identitykeys"
	"github.com/remisb/ppe-next2/internal/platform/ppeidentity"
)

// Users sign in through the foundation's identity module since A12-4b
// (migration 0079): it keeps their email, password and sign-ins, limits
// failed attempts per email and writes the security log. PPE keeps its own
// row of each user (name, language) and its rules on who manages whom
// (internal/domain/user), and passes identity the system principal, naming
// the actor, once it has checked them. PPE's routes, cookies and JSON stay
// (auth-routes.go): its handlers call identity in-process.

// newIdentity is identity over repo and links (identitypg and
// ppeidentity.NoLinks in production, identitytest's in the tests), with
// access as its Access and Authorizer, emails indexed by emailHash
// (security.Service.EmailHash), cfg's keys (identityKeys) and cfg's limits.
func newIdentity(repo identity.Repository, ls identity.Links, apps identity.Apps, acc *accessmod.Service, grants *role.Grants, emailHash func(string) []byte, cfg config, loc *time.Location, clock kit.Clock) (*identity.Service, error) {
	ring, err := identityKeys(cfg, emailHash)
	if err != nil {
		return nil, err
	}
	return ppeidentity.New(repo, ls, apps, acc, grants, role.HeldNeedsSecondFactor, ring, clock, identityConfig(cfg, loc))
}

// identityKeys are identity's keys (A12-5b): emails indexed by emailHash,
// recovery codes by recoveryKey, and the authenticator's secret sealed under
// API_MFA_KEY. A command run without API_MFA_KEY (-seed-admin, the reset)
// seals nothing; the server always has it (validate).
func identityKeys(cfg config, emailHash func(string) []byte) (identitykeys.Ring, error) {
	ring := identitykeys.Ring{EmailHash: emailHash, RecoveryKey: recoveryKey(cfg)}
	if cfg.MFAKey == "" {
		return ring, nil
	}
	k, err := cfg.mfaKey().keyring()
	ring.TOTP = k
	return ring, err
}

// recoveryKey keys the recovery codes' index: derived from API_AUTH_KEY, or
// from API_JWT_SECRET without it, as emailKey is, so the codes outlive a
// change of API_MFA_KEY. A new API_AUTH_KEY voids every recovery code (the
// authenticators still work).
func recoveryKey(cfg config) []byte {
	if cfg.AuthKey == "" {
		return derive(cfg.JWTSecret, "ppe-next2 recovery codes v1")
	}
	return derive(cfg.AuthKey, "ppe-next2 recovery codes v1")
}

// identityConfig is identity's policy from the API's: PPE's session limits
// and per-email limit, its three languages, names up to 200 characters, and
// bcrypt kept (KeepBcrypt) until the move is final, so a rollback to A12-3
// still reads every password.
func identityConfig(cfg config, loc *time.Location) identity.Config {
	c := ppeidentity.Config()
	c.SessionMaxAge, c.KeepMaxAge, c.KeepIdle = cfg.SessionMaxAge, cfg.SessionKeepMaxAge, cfg.SessionKeepIdle
	c.FailureLimit, c.FailureWindow = cfg.LoginEmailFailures, cfg.LoginEmailInterval
	c.Location = loc
	return c
}

// actingSystem is the principal PPE passes identity for a change actor makes
// once PPE has checked it (MayManage, the route's permission): the system,
// which identity lets through, naming actor, whom its security log records
// (a session ended by an administrator).
func actingSystem(actor uuid.UUID) kit.Principal {
	return kit.Principal{Kind: kit.PrincipalSystem, UserID: actor, Tenant: kit.DefaultTenant}
}

// errNoSuchSession is a device that is not, or no longer, one of the user's
// live sign-ins: 404 with the code PPE answered before A12-4b.
var errNoSuchSession = apperr.New(apperr.NotFound, "session.not_found", "session not found")

// sessionError answers a sign-in identity cannot find (ended, expired, or
// not the user's) as errNoSuchSession, not as a 401, which would sign the
// asking app out.
func sessionError(err error) error {
	if errors.Is(err, identity.ErrSessionNotFound) || errors.Is(err, identity.ErrNoSuchSession) {
		return errNoSuchSession
	}
	return err
}

// sessionOwner is the user of live session id, read among every live
// sign-in (identity's LiveSessions, as the system naming actor), which
// records no use of it: errNoSuchSession when it is not live.
func sessionOwner(ctx context.Context, ids *identity.Service, actor, id uuid.UUID) (uuid.UUID, error) {
	all, err := ids.LiveSessions(ctx, actingSystem(actor))
	if err != nil {
		return uuid.Nil, err
	}
	for _, s := range all {
		if s.ID == id {
			return s.UserID, nil
		}
	}
	return uuid.Nil, errNoSuchSession
}
