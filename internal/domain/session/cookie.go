package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/security"
)

// A sign-in may be held by a session token too (A11-3, foundation step P6):
// an opaque value the browser keeps as an HttpOnly cookie, of which only the
// SHA-256 is stored (Session.TokenHash). A request carrying it is the
// sign-in's, its permissions read live, with no access token at all.

// touchEvery is how often a session used by its token is marked used again:
// last_used_at and the idle limit slide forward at most this often.
const touchEvery = time.Minute

// newSessionToken is a new session token, 32 random bytes as base64url, and
// its hash.
func newSessionToken() (string, []byte, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	raw := base64.RawURLEncoding.EncodeToString(b)
	return raw, hashSessionToken(raw), nil
}

// hashSessionToken is what is stored for session token raw.
func hashSessionToken(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

// NewToken gives userID's live session id a new session token, replacing the
// one it had, and returns the session with it: at sign-in and when the
// password is entered again.
func (s *Service) NewToken(ctx context.Context, userID, id uuid.UUID) (Session, string, error) {
	raw, hash, err := newSessionToken()
	if err != nil {
		return Session{}, "", err
	}
	now := s.now()
	cur, err := s.repo.Update(ctx, id, func(cur Session) (Session, *security.Event, error) {
		if cur.UserID != userID || !cur.Live(now) {
			return cur, nil, ErrNotFound
		}
		cur.TokenHash = hash
		return cur, nil, nil
	})
	if err != nil {
		return Session{}, "", err
	}
	return cur, raw, nil
}

// ByToken returns the live session raw is the session token of, else
// ErrNotFound. A session used again a minute or more after it was last used
// slides: last_used_at moves to now and so does its idle limit, as a refresh
// did for the access token.
func (s *Service) ByToken(ctx context.Context, raw string) (Session, error) {
	if raw == "" {
		return Session{}, ErrNotFound
	}
	cur, err := s.repo.ByTokenHash(ctx, hashSessionToken(raw))
	if err != nil {
		return Session{}, err
	}
	now := s.now()
	if !cur.Live(now) {
		return Session{}, ErrNotFound
	}
	if now.Sub(cur.LastUsedAt) < touchEvery {
		return cur, nil
	}
	return s.repo.Update(ctx, cur.ID, func(c Session) (Session, *security.Event, error) {
		if !c.Live(now) {
			return c, nil, ErrNotFound
		}
		c.LastUsedAt = now
		c.IdleExpiresAt = s.idleUntil(c, now)
		return c, nil, nil
	})
}

// Exchange trades the browser's refresh token for a session token on the
// same sign-in, so no one signs in again when the apps move to the cookie.
// It is a refresh: the refresh token rotates (returned to keep), and a later
// use of the one it replaced is reuse, which ends the sign-in, session token
// included. Every refusal is ErrInvalidToken.
func (s *Service) Exchange(ctx context.Context, refresh string, seen Seen) (Session, string, string, error) {
	raw, hash, err := newSessionToken()
	if err != nil {
		return Session{}, "", "", err
	}
	cur, next, err := s.refresh(ctx, refresh, seen, hash)
	if err != nil {
		return Session{}, "", "", err
	}
	return cur, next, raw, nil
}

// SignOutToken ends the session raw is the session token of. One not live is
// ErrInvalidToken, and nothing changes.
func (s *Service) SignOutToken(ctx context.Context, raw string) error {
	if raw == "" {
		return ErrInvalidToken
	}
	cur, err := s.repo.ByTokenHash(ctx, hashSessionToken(raw))
	if errors.Is(err, ErrNotFound) {
		return ErrInvalidToken
	}
	if err != nil {
		return err
	}
	now := s.now()
	_, err = s.repo.Update(ctx, cur.ID, func(c Session) (Session, *security.Event, error) {
		if c.EndedAt != nil {
			return c, nil, ErrInvalidToken
		}
		c.EndedAt, c.EndReason = &now, ReasonSignedOut
		ev := s.event(security.KindSignedOut, c, "", now)
		return c, &ev, nil
	})
	return err
}
