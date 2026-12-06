package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/remisb/foundation/kit"

	"github.com/remisb/ppe-next2/internal/domain/role"
	"github.com/remisb/ppe-next2/internal/domain/session"
	"github.com/remisb/ppe-next2/internal/domain/user"
)

// errInvalidToken is the only error the verifier returns. muxstack echoes it in
// the 401 body, so it must not say why a token was rejected.
var errInvalidToken = errors.New("invalid token")

// accessClaims is the JWT payload: sub is the user ID, perms the permissions
// the user's roles granted when the token was issued (a role change reaches a
// token's holder when it signs in or confirms its password again, or the token
// expires; sensitive routes read the roles now), sid the sign-in
// (session) it was issued for, and auth_time when the password was last
// entered in that sign-in, which sensitive actions check (requireRecentSignIn).
type accessClaims struct {
	Perms     []string         `json:"perms"`
	SessionID string           `json:"sid,omitempty"`
	AuthTime  *jwt.NumericDate `json:"auth_time,omitempty"`
	jwt.RegisteredClaims
}

// tokens issues and verifies HS256 access tokens: login and reauth return one,
// for clients that are not browsers (the Go tests, a future mobile app), sent
// as a Bearer header. The apps use the session cookie (authn.go); since A11-3c
// no cookie mints an access token, so a script in a page cannot carry one off.
type tokens struct {
	secret []byte
	issuer string
	ttl    time.Duration
	leeway time.Duration
	now    func() time.Time
}

func newTokens(cfg config) *tokens {
	return &tokens{
		secret: []byte(cfg.JWTSecret),
		issuer: cfg.JWTIssuer,
		ttl:    cfg.JWTTTL,
		leeway: 30 * time.Second,
		now:    time.Now,
	}
}

// issue signs a token granting perms to u in sign-in sid, whose password was
// entered at authTime. perms carries each permission's legacy key too
// (role.WithLegacy): a web bundle or published app built before A11-1 checks
// the old keys.
func (t *tokens) issue(u user.User, perms []role.Permission, sid uuid.UUID, authTime time.Time) (string, time.Time, error) {
	return t.sign(u, role.WithLegacy(perms), sid, authTime)
}

// sign signs a token carrying keys as its perms claim.
func (t *tokens) sign(u user.User, keys []string, sid uuid.UUID, authTime time.Time) (string, time.Time, error) {
	now := t.now()
	exp := now.Add(t.ttl)
	claims := accessClaims{
		Perms:     keys,
		SessionID: sid.String(),
		AuthTime:  jwt.NewNumericDate(authTime),
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   u.ID.String(),
			Issuer:    t.issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(t.secret)
	return signed, exp, err
}

// liveCheckEvery is how long a session found live is trusted without asking
// the database again: an ended sign-in stops its access tokens within this.
const liveCheckEvery = 5 * time.Second

// liveSessions is what liveTokens needs of the session service.
type liveSessions interface {
	Live(ctx context.Context, id uuid.UUID) (session.Session, error)
}

// liveTokens checks access tokens for the resolver (authn.go): the token's
// signature and expiry, and the sign-in it was issued for must still be live
// and the token's user's. So signing
// out, being signed out elsewhere or by an administrator, deactivation, a
// password reset or deletion stops the access token within liveCheckEvery,
// not when it expires. Permissions still come from the token: a role change
// takes effect with the next token (login or reauth) or at a sensitive route.
type liveTokens struct {
	tok      *tokens
	sessions liveSessions

	mu   sync.Mutex
	seen map[uuid.UUID]liveSeen
}

// liveSeen is a session found live for user at at.
type liveSeen struct {
	user uuid.UUID
	at   time.Time
}

func newLiveTokens(tok *tokens, sessions liveSessions) *liveTokens {
	return &liveTokens{tok: tok, sessions: sessions, seen: map[uuid.UUID]liveSeen{}}
}

// check is the access token's claims when it is signed, unexpired, and its
// sign-in live and its user's (the resolver's Bearer path, authn.go). A
// database error other than "no such live session" lets the token through,
// logged: its signature is proven, the handler needs the database anyway,
// and a 401 would sign its client out in a database blip.
func (l *liveTokens) check(ctx context.Context, raw string) (accessClaims, error) {
	claims, err := l.tok.parse(raw)
	if err != nil {
		return accessClaims{}, err
	}
	sid := claims.sessionID()
	if sid == uuid.Nil {
		return accessClaims{}, errInvalidToken
	}
	user, _ := uuid.Parse(claims.Subject) // parse has checked it
	if !l.recently(sid, user) {
		cur, err := l.sessions.Live(ctx, sid)
		switch {
		case errors.Is(err, session.ErrNotFound):
			l.forget(sid)
			return accessClaims{}, errInvalidToken
		case err != nil:
			if !errors.Is(err, context.Canceled) {
				slog.WarnContext(ctx, "access token accepted without its session checked", slog.Any("error", err))
			}
		case cur.UserID != user:
			return accessClaims{}, errInvalidToken
		default:
			l.remember(sid, user)
		}
	}
	return claims, nil
}

// recently reports whether sid was found live for user within liveCheckEvery.
func (l *liveTokens) recently(sid, user uuid.UUID) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	s, ok := l.seen[sid]
	return ok && s.user == user && l.tok.now().Sub(s.at) < liveCheckEvery
}

// remember notes sid live for user now, first dropping what is stale once the
// map has grown, so it holds about the sessions used in the last few seconds.
func (l *liveTokens) remember(sid, user uuid.UUID) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.tok.now()
	if len(l.seen) >= 1024 {
		for id, s := range l.seen {
			if now.Sub(s.at) >= liveCheckEvery {
				delete(l.seen, id)
			}
		}
	}
	l.seen[sid] = liveSeen{user: user, at: now}
}

func (l *liveTokens) forget(sid uuid.UUID) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.seen, sid)
}

// permissions are the token's known permissions.
func (c accessClaims) permissions() []role.Permission { return role.Known(c.Perms) }

// signedInAt is when the token's user last entered their password (auth_time);
// zero without it, which no recent-sign-in check accepts.
func (c accessClaims) signedInAt() time.Time {
	if c.AuthTime == nil {
		return time.Time{}
	}
	return c.AuthTime.Time
}

// parse checks raw and returns its claims. The algorithm is pinned to HS256 so
// a token cannot choose "none" or an asymmetric algorithm keyed by our secret.
func (t *tokens) parse(raw string) (accessClaims, error) {
	opts := []jwt.ParserOption{
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(t.leeway),
		jwt.WithTimeFunc(t.now),
	}
	if t.issuer != "" {
		opts = append(opts, jwt.WithIssuer(t.issuer))
	}
	var claims accessClaims
	if _, err := jwt.ParseWithClaims(raw, &claims, func(*jwt.Token) (any, error) {
		return t.secret, nil
	}, opts...); err != nil {
		return accessClaims{}, errInvalidToken
	}
	// A subject that is not a UUID cannot be an actor; reject it here as a 401
	// rather than letting a handler turn it into a 400.
	if _, err := uuid.Parse(claims.Subject); err != nil {
		return accessClaims{}, errInvalidToken
	}
	return claims, nil
}

// sessionID is the sign-in the token was issued for; uuid.Nil for a token
// issued before sign-ins were kept.
func (c accessClaims) sessionID() uuid.UUID {
	id, err := uuid.Parse(c.SessionID)
	if err != nil {
		return uuid.Nil
	}
	return id
}

// holds reports whether the request's token grants p, as the Authorizer
// answers it. Routes need one permission each (router); this is for what a
// route shows depending on more.
func holds(r *http.Request, p role.Permission) bool {
	return authorizer.Anywhere(r.Context(), principalOf(r), kit.Action(p))
}

// actorID returns the signed-in user's ID: the request's sign-in, by access
// token or session cookie, resolved by requestContext (authn.go).
func actorID(r *http.Request) (uuid.UUID, error) {
	a, ok := authnFrom(r.Context())
	if !ok || a.UserID == uuid.Nil {
		return uuid.Nil, errUnauthenticated
	}
	return a.UserID, nil
}
