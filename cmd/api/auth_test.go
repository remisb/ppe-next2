package main

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/remisb/foundation/identity"

	"github.com/remisb/ppe-next2/internal/domain/role"
	"github.com/remisb/ppe-next2/internal/domain/user"
	"github.com/remisb/ppe-next2/internal/sealbox"
)

const testSecret = "test-secret-test-secret-test-secret-0123"

// testCodesKey seals the tests' SIM codes (API_SIM_CODES_KEY).
const testCodesKey = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func testCodes(t *testing.T) *sealbox.Keyring {
	t.Helper()
	keys, err := simCodesKeyring(config{SIMCodesKey: testCodesKey, SIMCodesKeyID: 1})
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

func testTokens(now time.Time) *tokens {
	return &tokens{secret: []byte(testSecret), issuer: "ppe-next2", ttl: 15 * time.Minute, leeway: 30 * time.Second, now: func() time.Time { return now }}
}

func signClaims(t *testing.T, method jwt.SigningMethod, key any, c accessClaims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(method, c).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestTokenRoundTrip(t *testing.T) {
	now := time.Now()
	tok := testTokens(now)
	u := user.User{ID: uuid.New(), RoleIDs: []uuid.UUID{role.ManagerID, role.EmployeeID}}
	sid := uuid.New()
	granted := role.BuiltinPermissions([]string{role.KeyManager, role.KeyEmployee})
	raw, exp, err := tok.issue(u, granted, sid, now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	claims, err := tok.parse(raw)
	if err != nil || claims.sessionID() != sid || !claims.signedInAt().Equal(now.Add(-time.Hour).Truncate(time.Second)) {
		t.Errorf("sid %v, auth_time %v, %v", claims.sessionID(), claims.signedInAt(), err)
	}
	if !exp.Equal(now.Add(15 * time.Minute)) {
		t.Errorf("exp = %v", exp)
	}
	c, err := tok.parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	want := role.Strings(granted)
	if c.Subject != u.ID.String() || !slices.Equal(role.Strings(claimPermissions(c)), want) {
		t.Errorf("claims = %+v, want permissions %v", c, want)
	}
}

func TestTokenRejections(t *testing.T) {
	now := time.Now()
	tok := testTokens(now)
	valid := func() accessClaims {
		return accessClaims{
			Perms: []string{"order.order.delete"},
			RegisteredClaims: jwt.RegisteredClaims{
				Subject:   uuid.NewString(),
				Issuer:    "ppe-next2",
				ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
			},
		}
	}
	tests := []struct {
		name string
		raw  func() string
	}{
		{"garbage", func() string { return "not.a.jwt" }},
		{"wrong secret", func() string {
			return signClaims(t, jwt.SigningMethodHS256, []byte("another-secret-another-secret-0000"), valid())
		}},
		{"alg none", func() string {
			return signClaims(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, valid())
		}},
		{"HS512", func() string { return signClaims(t, jwt.SigningMethodHS512, []byte(testSecret), valid()) }},
		{"expired", func() string {
			c := valid()
			c.ExpiresAt = jwt.NewNumericDate(now.Add(-time.Minute))
			return signClaims(t, jwt.SigningMethodHS256, []byte(testSecret), c)
		}},
		{"no exp", func() string {
			c := valid()
			c.ExpiresAt = nil
			return signClaims(t, jwt.SigningMethodHS256, []byte(testSecret), c)
		}},
		{"wrong issuer", func() string {
			c := valid()
			c.Issuer = "someone-else"
			return signClaims(t, jwt.SigningMethodHS256, []byte(testSecret), c)
		}},
		{"subject not uuid", func() string {
			c := valid()
			c.Subject = "admin"
			return signClaims(t, jwt.SigningMethodHS256, []byte(testSecret), c)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tok.parse(tt.raw()); err != errInvalidToken {
				t.Fatalf("err = %v, want errInvalidToken", err)
			}
		})
	}
}

func TestTokenDropsUnknownPermissions(t *testing.T) {
	now := time.Now()
	tok := testTokens(now)
	raw := signClaims(t, jwt.SigningMethodHS256, []byte(testSecret), accessClaims{
		Perms: []string{"order.order.delete", "orders.delete", "everything", "IDENTITY.USER.READ"},
		RegisteredClaims: jwt.RegisteredClaims{
			Subject: uuid.NewString(), Issuer: "ppe-next2", ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
		},
	})
	c, err := tok.parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	// orders.delete is order.order.delete's key before A11-1, unknown since
	// A11-5a: a token issued before carries both and keeps its permission by
	// the new one.
	if !slices.Equal(role.Strings(claimPermissions(c)), []string{"order.order.delete"}) {
		t.Errorf("permissions = %v, want [order.order.delete]: unknown keys dropped, a key from before A11-1 among them", role.Strings(claimPermissions(c)))
	}
}

// A token carrying only role names (as before permissions existed) grants
// nothing: no such token has been issued since, and each lived at most a day.
func TestTokenWithOnlyRolesGrantsNothing(t *testing.T) {
	now := time.Now()
	raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"roles": []string{"admin"}, "sub": uuid.NewString(), "iss": "ppe-next2", "exp": now.Add(time.Minute).Unix(),
	}).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatal(err)
	}
	c, err := testTokens(now).parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(role.Strings(claimPermissions(c))) != 0 {
		t.Errorf("permissions = %v, want none", role.Strings(claimPermissions(c)))
	}
}

// fakeLive is a session store for liveTokens: the sessions it holds live, or
// err for every call; calls counts the lookups.
type fakeLive struct {
	live  map[uuid.UUID]uuid.UUID // session → user
	err   error
	calls int
}

func (f *fakeLive) LiveSession(_ context.Context, id uuid.UUID) (identity.Session, identity.User, error) {
	f.calls++
	if f.err != nil {
		return identity.Session{}, identity.User{}, f.err
	}
	u, ok := f.live[id]
	if !ok {
		return identity.Session{}, identity.User{}, identity.ErrSessionNotFound
	}
	return identity.Session{ID: id, UserID: u}, identity.User{ID: u}, nil
}

func TestLiveTokens(t *testing.T) {
	now := time.Now()
	u := user.User{ID: uuid.New()}
	other := uuid.New()
	live, ended, theirs := uuid.New(), uuid.New(), uuid.New()
	issue := func(tok *tokens, sid uuid.UUID) string {
		raw, _, err := tok.issue(u, []role.Permission{role.UsersRead}, sid, now)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	for _, tc := range []struct {
		name string
		sid  uuid.UUID
		err  error
		ok   bool
	}{
		{"live session", live, nil, true},
		{"ended, expired or unknown session", ended, nil, false},
		{"another user's session", theirs, nil, false},
		{"no session id", uuid.Nil, nil, false},
		{"database error lets a signed token through", live, errors.New("connection refused"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tok := testTokens(now)
			store := &fakeLive{live: map[uuid.UUID]uuid.UUID{live: u.ID, theirs: other}, err: tc.err}
			claims, err := newLiveTokens(tok, store).check(context.Background(), issue(tok, tc.sid))
			if tc.ok != (err == nil) {
				t.Fatalf("check = %v, want ok %v", err, tc.ok)
			}
			if err != nil && !errors.Is(err, errInvalidToken) {
				t.Errorf("error %v, want errInvalidToken (the 401 echoes it)", err)
			}
			if tc.ok && (claims.Subject != u.ID.String() || !slices.Contains(role.Strings(claimPermissions(claims)), string(role.UsersRead))) {
				t.Errorf("claims = %+v", claims)
			}
		})
	}

	t.Run("a live session is asked again only after liveCheckEvery", func(t *testing.T) {
		at := now
		tok := testTokens(now)
		tok.now = func() time.Time { return at }
		store := &fakeLive{live: map[uuid.UUID]uuid.UUID{live: u.ID}}
		l := newLiveTokens(tok, store)
		raw := issue(tok, live)
		for range 3 {
			if _, err := l.check(context.Background(), raw); err != nil {
				t.Fatal(err)
			}
		}
		if store.calls != 1 {
			t.Fatalf("lookups = %d within the window, want 1", store.calls)
		}
		delete(store.live, live) // signed out
		at = now.Add(liveCheckEvery)
		if _, err := l.check(context.Background(), raw); !errors.Is(err, errInvalidToken) {
			t.Fatalf("after the window, an ended session: %v, want errInvalidToken", err)
		}
		if store.calls != 2 {
			t.Errorf("lookups = %d, want 2", store.calls)
		}
	})

	t.Run("a bad signature is refused before any lookup", func(t *testing.T) {
		tok := testTokens(now)
		store := &fakeLive{live: map[uuid.UUID]uuid.UUID{live: u.ID}}
		raw := issue(tok, live)
		if _, err := newLiveTokens(tok, store).check(context.Background(), raw[:len(raw)-2]+"xx"); !errors.Is(err, errInvalidToken) || store.calls != 0 {
			t.Errorf("check = %v after %d lookups", err, store.calls)
		}
	})
}

// claimPermissions is the token's perms claim as the catalogue knows it: the
// claim is information only since A12-2b (a request's permissions are its
// user's grants), so only these tests read it, to check what login issues.
func claimPermissions(c accessClaims) []role.Permission { return role.Known(c.Perms) }
