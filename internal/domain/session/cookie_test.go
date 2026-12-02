package session

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

// A sign-in's session token: given at sign-in and rotated, found while the
// sign-in is live, gone once it ends, and only its hash stored.
func TestSessionToken(t *testing.T) {
	c := newClock()
	svc, repo := newTestService(c)
	ctx := context.Background()
	user := uuid.New()
	s, _, err := svc.Start(ctx, StartParams{UserID: user, KeepSignedIn: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ByToken(ctx, "anything"); !errors.Is(err, ErrNotFound) {
		t.Errorf("before a token: %v", err)
	}
	s, raw, err := svc.NewToken(ctx, user, s.ID)
	if err != nil || len(raw) != 43 {
		t.Fatalf("NewToken = %q, %v", raw, err)
	}
	stored := repo.rows[s.ID].TokenHash
	if len(stored) != 32 || bytes.Contains(stored, []byte(raw)) {
		t.Errorf("stored %x, want the token's hash alone", stored)
	}
	if got, err := svc.ByToken(ctx, raw); err != nil || got.ID != s.ID {
		t.Fatalf("ByToken = %v, %v", got.ID, err)
	}
	if _, _, err := svc.NewToken(ctx, uuid.New(), s.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("another user's sign-in: %v", err)
	}
	// Rotated: the old token finds nothing.
	_, next, err := svc.NewToken(ctx, user, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ByToken(ctx, raw); !errors.Is(err, ErrNotFound) {
		t.Errorf("the rotated token: %v", err)
	}
	// Signed out by the token: ended, recorded, and the token finds nothing.
	if err := svc.SignOutToken(ctx, next); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ByToken(ctx, next); !errors.Is(err, ErrNotFound) {
		t.Errorf("after sign-out: %v", err)
	}
	if repo.rows[s.ID].EndReason != ReasonSignedOut {
		t.Errorf("end reason %q", repo.rows[s.ID].EndReason)
	}
	if err := svc.SignOutToken(ctx, next); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("signing out twice: %v", err)
	}
}

// A session used by its token slides: used again a minute or more later, its
// last use and idle limit move to now, as a refresh moved them.
func TestSessionTokenSlides(t *testing.T) {
	c := newClock()
	svc, _ := newTestService(c)
	ctx := context.Background()
	user := uuid.New()
	s, _, _ := svc.Start(ctx, StartParams{UserID: user, KeepSignedIn: true})
	_, raw, _ := svc.NewToken(ctx, user, s.ID)
	start := c.now()

	c.advance(30 * time.Second)
	got, err := svc.ByToken(ctx, raw)
	if err != nil || !got.LastUsedAt.Equal(start) {
		t.Errorf("within a minute: last used %v, %v", got.LastUsedAt, err)
	}
	c.advance(2 * time.Minute)
	got, err = svc.ByToken(ctx, raw)
	if err != nil || !got.LastUsedAt.Equal(c.now()) || !got.IdleExpiresAt.Equal(c.now().Add(testLimits.KeepIdle)) {
		t.Errorf("after a minute: last used %v, idle %v, %v", got.LastUsedAt, got.IdleExpiresAt, err)
	}
	// Unused past the idle limit: gone.
	c.advance(testLimits.KeepIdle + time.Minute)
	if _, err := svc.ByToken(ctx, raw); !errors.Is(err, ErrNotFound) {
		t.Errorf("past the idle limit: %v", err)
	}
}

// The exchange is a refresh: the sign-in gets a session token beside its
// rotated refresh token; the refresh token from before it, used once the
// grace is over, is reuse and ends the sign-in, session token included.
func TestExchangeIsARefresh(t *testing.T) {
	c := newClock()
	svc, repo := newTestService(c)
	ctx := context.Background()
	user := uuid.New()
	s, before, err := svc.Start(ctx, StartParams{UserID: user})
	if err != nil {
		t.Fatal(err)
	}
	got, after, raw, err := svc.Exchange(ctx, before, Seen{})
	if err != nil || got.ID != s.ID || after == before || raw == "" {
		t.Fatalf("Exchange = %v, %q, %q, %v", got.ID, after, raw, err)
	}
	if repo.rows[s.ID].Generation != 2 {
		t.Errorf("generation %d, want 2", repo.rows[s.ID].Generation)
	}
	if found, err := svc.ByToken(ctx, raw); err != nil || found.ID != s.ID {
		t.Fatalf("the session token: %v", err)
	}
	// The browser's next refresh keeps working.
	if _, _, err := svc.Refresh(ctx, after, Seen{}); err != nil {
		t.Fatalf("refresh after the exchange: %v", err)
	}
	// The token from before the exchange, after the grace: reuse.
	c.advance(RotationGrace + time.Minute)
	if _, _, err := svc.Refresh(ctx, before, Seen{}); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("the pre-exchange token: %v", err)
	}
	if repo.rows[s.ID].EndReason != ReasonReused {
		t.Errorf("end reason %q, want reused", repo.rows[s.ID].EndReason)
	}
	if _, err := svc.ByToken(ctx, raw); !errors.Is(err, ErrNotFound) {
		t.Errorf("the session token after reuse: %v", err)
	}
	// A refresh token that is not one exchanges nothing.
	if _, _, _, err := svc.Exchange(ctx, "nonsense", Seen{}); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("a bad refresh token: %v", err)
	}
}

// An exchange takes the current refresh token only: the one it replaced,
// still within the grace for a refresh, is refused for an exchange, and the
// sign-in goes on.
func TestExchangeRefusesTheGraceToken(t *testing.T) {
	c := newClock()
	svc, repo := newTestService(c)
	ctx := context.Background()
	s, first, err := svc.Start(ctx, StartParams{UserID: uuid.New()})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Refresh(ctx, first, Seen{}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := svc.Exchange(ctx, first, Seen{}); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("exchange with the grace token: %v, want ErrInvalidToken", err)
	}
	if repo.rows[s.ID].EndedAt != nil || repo.rows[s.ID].TokenHash != nil {
		t.Errorf("the refused exchange changed the sign-in: %+v", repo.rows[s.ID])
	}
	// The grace still holds for a refresh.
	if _, _, err := svc.Refresh(ctx, first, Seen{}); err != nil {
		t.Errorf("refresh with the grace token: %v", err)
	}
}
