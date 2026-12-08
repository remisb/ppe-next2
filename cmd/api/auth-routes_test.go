package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/remisb/foundation/identity"
	"github.com/remisb/foundation/kit"

	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/domain/role"
	"github.com/remisb/ppe-next2/internal/domain/user"
)

// browserRequest is a request as the web app sends it: an Origin, the
// session cookie (with the CSRF header the apps send), a Bearer token for a
// client that is not a browser, and the refresh cookie of a browser signed in
// before A11-3a.
type browserRequest struct {
	cookie, refresh, origin string
	// bearer is an Authorization: Bearer header, which signs nothing in
	// since A12-4c (TestAuthorizationHeaderIsNoSignIn).
	bearer string
	body   any
}

func (a *testAPI) send(t *testing.T, method, path string, br browserRequest) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if br.body != nil {
		b, _ := json.Marshal(br.body)
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, r)
	if br.bearer != "" {
		req.Header.Set("Authorization", "Bearer "+br.bearer)
	}
	if br.cookie != "" {
		req.AddCookie(&http.Cookie{Name: testSessionCookie.name(), Value: br.cookie})
		req.Header.Set(csrfHeader, "fetch")
	}
	if br.refresh != "" {
		req.AddCookie(&http.Cookie{Name: refreshCookie, Value: br.refresh})
	}
	if br.origin != "" {
		req.Header.Set("Origin", br.origin)
	}
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return rec
}

const appOrigin = "https://work.example.com"

// sessionCookieOf is the session cookie a response sets, or nil.
func sessionCookieOf(rec *httptest.ResponseRecorder) *http.Cookie {
	return setCookie(rec, testSessionCookie.name())
}

// loginJSON is login's and reauth's answer: the user alone since A12-4c.
type loginJSON struct {
	User user.User `json:"user"`
}

// signedInAs is a sign-in as GET /auth/session reads it.
type signedInAs struct {
	SessionID uuid.UUID
	Perms     []role.Permission
	AuthTime  time.Time
}

func (s signedInAs) sessionID() uuid.UUID { return s.SessionID }

// employee is a new user holding Employee alone, with password123: no
// second factor is asked of them.
func (a *testAPI) employee(t *testing.T, email string) user.User {
	t.Helper()
	u, err := a.svc.users.Create(context.Background(), user.CreateParams{Email: email, Name: "Emma", Password: "password123", RoleIDs: []uuid.UUID{role.EmployeeID}}, a.admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// login signs email in, with the second factor when asked (secondFactor),
// and returns its sign-in, its session token (which do sends as the cookie)
// and the session cookie.
func (a *testAPI) login(t *testing.T, email, password string, keep bool) (signedInAs, string, *http.Cookie) {
	t.Helper()
	rec := a.send(t, "POST", "/api/v1/auth/login", browserRequest{origin: appOrigin, body: map[string]any{"email": email, "password": password, "keep_signed_in": keep, "second_factor": true}})
	if rec.Code != http.StatusOK {
		t.Fatalf("login = %d %s", rec.Code, rec.Body)
	}
	c := sessionCookieOf(rec)
	if c == nil {
		t.Fatal("login set no session cookie")
	}
	// A role needing a second factor (an Administrator's): it is given.
	if next := decode[nextResponse](t, rec.Body.Bytes()).Next; next != "" {
		c = a.secondFactor(t, email, c.Value, next)
	}
	return a.signedInAs(t, c.Value), c.Value, c
}

// signedInAs is the sign-in session token raw holds.
func (a *testAPI) signedInAs(t *testing.T, raw string) signedInAs {
	t.Helper()
	rec := a.send(t, "GET", "/api/v1/auth/session", browserRequest{cookie: raw})
	if rec.Code != http.StatusOK {
		t.Fatalf("session = %d %s", rec.Code, rec.Body)
	}
	s := decode[sessionResponse](t, rec.Body.Bytes())
	return signedInAs{SessionID: uuid.MustParse(s.SessionID), Perms: role.Known(s.Permissions), AuthTime: s.AuthTime}
}

// signedIn reports whether the session cookie c still signs a request in.
func (a *testAPI) signedIn(t *testing.T, c *http.Cookie) bool {
	t.Helper()
	return a.send(t, "GET", "/api/v1/auth/session", browserRequest{cookie: c.Value}).Code == http.StatusOK
}

// sessionOf is the sign-in the session cookie c holds.
func (a *testAPI) sessionOf(t *testing.T, c *http.Cookie) uuid.UUID {
	t.Helper()
	rec := a.send(t, "GET", "/api/v1/auth/session", browserRequest{cookie: c.Value})
	if rec.Code != http.StatusOK {
		t.Fatalf("session = %d %s", rec.Code, rec.Body)
	}
	return uuid.MustParse(decode[sessionResponse](t, rec.Body.Bytes()).SessionID)
}

// Sign-in sets the session cookie: HttpOnly, Secure over https,
// SameSite=Strict, for the whole site; with Keep me signed in it lasts 30
// days, without it ends with the browser. The answer is the user, no token
// (A12-4c), and uncached. A refresh cookie from before A11-3a is cleared.
// identity records the sign-in with the request's address, browser and app.
func TestSignInSetsSessionCookie(t *testing.T) {
	api := newTestAPI(t)
	// An Employee, whom no second factor is asked of (second-factor_test.go).
	emma := api.employee(t, "emma@example.com")
	rec := api.send(t, "POST", "/api/v1/auth/login", browserRequest{origin: appOrigin, refresh: "old",
		body: map[string]any{"email": "emma@example.com", "password": "password123", "keep_signed_in": true}})
	c := sessionCookieOf(rec)
	if rec.Code != http.StatusOK || c == nil || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/" {
		t.Fatalf("login = %d, cookie %+v", rec.Code, c)
	}
	if month := int((30 * 24 * time.Hour).Seconds()); c.MaxAge < month-60 || c.MaxAge > month {
		t.Errorf("kept cookie Max-Age = %d, want 30 days", c.MaxAge)
	}
	if old := setCookie(rec, refreshCookie); old == nil || old.MaxAge >= 0 {
		t.Errorf("the refresh cookie is left: %+v", old)
	}
	var answer map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil || len(answer) != 1 || answer["user"] == nil || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("login's answer = %s (Cache-Control %q), want the user alone, no-store", rec.Body, rec.Header().Get("Cache-Control"))
	}
	if u := decode[loginJSON](t, rec.Body.Bytes()).User; u.ID != emma.ID {
		t.Errorf("login's user = %v, want Emma", u.ID)
	}
	sid := api.sessionOf(t, c)
	var signIn *identity.AuthEvent
	for _, e := range api.ids.Events() {
		if e.Kind == identity.EventSignIn && e.SessionID == sid {
			signIn = &e
		}
	}
	if signIn == nil || signIn.IP == "" || signIn.Source != string(audit.SourceAPI) || signIn.RequestID == "" || len(signIn.EmailIndex) == 0 {
		t.Errorf("the sign-in's event = %+v", signIn)
	}

	_, _, c = api.login(t, "emma@example.com", "password123", false)
	if c == nil || c.MaxAge != 0 || !c.Expires.IsZero() {
		t.Errorf("browser-session cookie = %+v, want no Max-Age or Expires", c)
	}

	// Over plain http (a development address) the cookie is ppe_session, not
	// Secure, so every browser keeps it.
	cfg := testConfig()
	cfg.PublicBaseURL = "http://localhost:5180"
	api.handler = routes(cfg, api.svc, kit.SystemClock(), testLogger)
	rec = api.send(t, "POST", "/api/v1/auth/login", browserRequest{body: map[string]any{"email": "emma@example.com", "password": "password123"}})
	if c := setCookie(rec, "ppe_session"); c == nil || c.Secure {
		t.Errorf("development cookie = %+v, want not Secure", c)
	}
}

// A refused sign-in answers PPE's invalid credentials whatever the reason,
// and is counted by reason; the per-email limit is identity's, a 429 with
// Retry-After.
func TestSignInRefusals(t *testing.T) {
	api := newTestAPI(t)
	for name, body := range map[string]map[string]any{
		"wrong password": {"email": "admin@example.com", "password": "wrong-password"},
		"unknown email":  {"email": "nobody@example.com", "password": "password123"},
	} {
		rec := api.send(t, "POST", "/api/v1/auth/login", browserRequest{origin: appOrigin, body: body})
		if rec.Code != http.StatusUnauthorized || rec.Body.String() != `{"error":"unauthenticated"}`+"\n" {
			t.Errorf("%s = %d %s", name, rec.Code, rec.Body)
		}
	}
	if k := api.kinds(t); !slices.Contains(k, "sign_in_failed:bad_password") || !slices.Contains(k, "sign_in_failed:unknown_email") {
		t.Errorf("security log %v", k)
	}
	for range 10 {
		api.send(t, "POST", "/api/v1/auth/login", browserRequest{origin: appOrigin, body: map[string]any{"email": "admin@example.com", "password": "wrong-password"}})
	}
	rec := api.send(t, "POST", "/api/v1/auth/login", browserRequest{origin: appOrigin, body: map[string]any{"email": "admin@example.com", "password": "password123"}})
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" || !strings.Contains(rec.Body.String(), "auth.too_many_attempts") {
		t.Errorf("blocked = %d %s, Retry-After %q", rec.Code, rec.Body, rec.Header().Get("Retry-After"))
	}
	if k := api.kinds(t); k[len(k)-1] != "sign_in_failed:too_many_attempts" {
		t.Errorf("the refusal by the limit is logged as %v", k[len(k)-1])
	}
}

// The refresh exchange of browsers signed in before A11-3a went with A12-4b:
// it answers 401 and clears the refresh cookie, whatever it is sent, leaving
// the session cookie (an old app build's race with another tab's reauth).
func TestExchangeIsGone(t *testing.T) {
	api := newTestAPI(t)
	_, _, c := api.login(t, "admin@example.com", "password123", true)
	for name, br := range map[string]browserRequest{
		"refresh cookie": {refresh: "a.1.mac", origin: appOrigin},
		"session cookie": {cookie: c.Value, origin: appOrigin},
		"nothing":        {},
	} {
		rec := api.send(t, "POST", "/api/v1/auth/session", br)
		if rec.Code != http.StatusUnauthorized || strings.Contains(rec.Body.String(), "access_token") {
			t.Errorf("%s = %d %s", name, rec.Code, rec.Body)
		}
		if cleared := setCookie(rec, refreshCookie); cleared == nil || cleared.MaxAge >= 0 {
			t.Errorf("%s leaves the refresh cookie: %+v", name, cleared)
		}
		if c := sessionCookieOf(rec); c != nil {
			t.Errorf("%s touches the session cookie: %+v", name, c)
		}
	}
	if !api.signedIn(t, c) {
		t.Error("the exchange signed the browser out")
	}
}

// The refresh route that traded a cookie for an access token is gone
// (A11-3c), as the access token is since A12-4c.
func TestNoRefreshRoute(t *testing.T) {
	api := newTestAPI(t)
	_, _, c := api.login(t, "admin@example.com", "password123", true)
	rec := api.send(t, "POST", "/api/v1/auth/refresh", browserRequest{cookie: c.Value, origin: appOrigin})
	if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "access_token") {
		t.Errorf("POST /auth/refresh = %d %s, want 404", rec.Code, rec.Body)
	}
}

// Login, the exchange and logout act on the cookie, so another site's page may not
// call them: an Origin that is neither the app's nor the request's own host is
// a 403.
func TestCookieRoutesRefuseOtherSites(t *testing.T) {
	api := newTestAPI(t)
	_, _, c := api.login(t, "admin@example.com", "password123", true)
	login := map[string]any{"email": "admin@example.com", "password": "password123"}
	for _, path := range []string{"/api/v1/auth/login", "/api/v1/auth/session", "/api/v1/auth/logout", "/api/v1/auth/totp", "/api/v1/auth/totp/enroll", "/api/v1/auth/totp/confirm"} {
		rec := api.send(t, "POST", path, browserRequest{cookie: c.Value, origin: "https://evil.example", body: login})
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s from another site = %d, want 403", path, rec.Code)
		}
	}
	if !api.signedIn(t, c) {
		t.Error("another site's sign-out ended the sign-in")
	}
	// The request's own host (the Vite dev server on another port) is the app too.
	req := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"email":"admin@example.com","password":"password123","second_factor":true}`))
	req.Host = "localhost:5182"
	req.Header.Set("Origin", "http://localhost:5182")
	rec := httptest.NewRecorder()
	api.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("login from the request's own host = %d, want 200", rec.Code)
	}
}

// Sign out ends the cookie's session and clears the cookies. Signing out
// again is harmless.
func TestLogout(t *testing.T) {
	api := newTestAPI(t)
	_, _, c := api.login(t, "admin@example.com", "password123", true)
	rec := api.send(t, "POST", "/api/v1/auth/logout", browserRequest{cookie: c.Value, origin: appOrigin})
	if cleared := sessionCookieOf(rec); rec.Code != http.StatusNoContent || cleared == nil || cleared.MaxAge >= 0 {
		t.Fatalf("logout = %d, cookie %+v", rec.Code, cleared)
	}
	if api.signedIn(t, c) {
		t.Error("still signed in after sign-out")
	}
	if k := api.kinds(t); k[len(k)-1] != "signed_out" {
		t.Errorf("the sign-out is logged as %v", k[len(k)-1])
	}
	for _, cookie := range []string{c.Value, ""} {
		if rec := api.send(t, "POST", "/api/v1/auth/logout", browserRequest{cookie: cookie}); rec.Code != http.StatusNoContent {
			t.Errorf("logout again = %d, want 204", rec.Code)
		}
	}
}

// Managing users needs the password entered within API_RECENT_SIGN_IN: an
// older sign-in gets a 403 until the password is confirmed (reauth, in the
// session cookie's sign-in, which rotates its token), which a wrong password
// does not do and does not sign out (400, not 401).
func TestRecentSignIn(t *testing.T) {
	api := newTestAPI(t)
	// The admin's sign-in, its password entered 13 hours ago.
	s, stale := api.startSessionAt(t, api.admin.ID, time.Now().Add(-13*time.Hour))
	newUser := map[string]any{"email": "new@example.com", "name": "New", "password": "password123", "role_ids": []uuid.UUID{role.EmployeeID}}

	rec := api.send(t, "POST", "/api/v1/users", browserRequest{cookie: stale, body: newUser})
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "recent sign-in required") {
		t.Fatalf("stale sign-in = %d %s, want 403 recent sign-in required", rec.Code, rec.Body)
	}
	// Everything else still works.
	if rec := api.send(t, "GET", "/api/v1/users", browserRequest{cookie: stale}); rec.Code != http.StatusOK {
		t.Errorf("list users with a stale sign-in = %d", rec.Code)
	}

	rec = api.send(t, "POST", "/api/v1/auth/reauth", browserRequest{cookie: stale, body: map[string]string{"password": "wrong-password"}})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "password is incorrect") {
		t.Fatalf("wrong password = %d %s, want 400", rec.Code, rec.Body)
	}
	rec = api.send(t, "POST", "/api/v1/auth/reauth", browserRequest{cookie: stale, body: map[string]string{"password": "password123"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("reauth = %d %s", rec.Code, rec.Body)
	}
	if u := decode[loginJSON](t, rec.Body.Bytes()).User; u.ID != api.admin.ID || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("reauth's answer = %s", rec.Body)
	}
	rotated := sessionCookieOf(rec)
	if rotated == nil || rotated.Value == stale || api.signedIn(t, &http.Cookie{Value: stale}) {
		t.Fatalf("reauth's cookie %+v; the old one still signs in", rotated)
	}
	if got := api.signedInAs(t, rotated.Value); got.SessionID != s.ID || time.Since(got.AuthTime) > time.Minute {
		t.Errorf("confirmed sign-in: %v, auth_time %v", got.SessionID, got.AuthTime)
	}
	if rec := api.send(t, "POST", "/api/v1/users", browserRequest{cookie: rotated.Value, body: newUser}); rec.Code != http.StatusCreated {
		t.Errorf("create after reauth = %d %s", rec.Code, rec.Body)
	}
	if k := api.kinds(t); !slices.Contains(k, "reauth_failed:bad_password") || !slices.Contains(k, "reauth") {
		t.Errorf("security log %v", k)
	}

	// Once the sign-in has ended, confirming the password does not bring it back.
	if err := api.svc.identity.EndUserSessions(context.Background(), actingSystem(api.admin.ID), api.admin.ID, uuid.NullUUID{}); err != nil {
		t.Fatal(err)
	}
	if rec := api.send(t, "POST", "/api/v1/auth/reauth", browserRequest{cookie: rotated.Value, body: map[string]string{"password": "password123"}}); rec.Code != http.StatusUnauthorized {
		t.Errorf("reauth in an ended sign-in = %d, want 401", rec.Code)
	}
}

// Account lists the user's signed-in devices, this one marked, and signs the
// others out, one or all; another user's device is a 404.
func TestSignedInDevices(t *testing.T) {
	api := newTestAPI(t)
	u, _ := api.userWith(t, role.KeyEmployee)
	here, tok, hereCookie := api.login(t, u.Email, "password123", true)
	_, _, phone := api.login(t, u.Email, "password123", false)
	_, _, laptop := api.login(t, u.Email, "password123", true)
	_, adminTok, _ := api.login(t, "admin@example.com", "password123", true)

	type device struct {
		ID      string `json:"id"`
		Current bool   `json:"current"`
	}
	list := func() []device {
		rec := api.send(t, "GET", "/api/v1/auth/sessions", browserRequest{cookie: tok})
		if rec.Code != http.StatusOK {
			t.Fatalf("list = %d %s", rec.Code, rec.Body)
		}
		return decode[[]device](t, rec.Body.Bytes())
	}
	// userWith's own sign-in, and the three logins.
	got := list()
	current := 0
	for _, d := range got {
		if d.Current {
			current++
			if d.ID != here.sessionID().String() {
				t.Errorf("current = %s, want %s", d.ID, here.sessionID())
			}
		}
	}
	if len(got) != 4 || current != 1 {
		t.Fatalf("devices = %+v", got)
	}

	phoneID := api.sessionOf(t, phone).String()
	if rec := api.send(t, "DELETE", "/api/v1/auth/sessions/"+phoneID, browserRequest{cookie: adminTok}); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "session.not_found") {
		t.Errorf("another user's device = %d %s, want 404", rec.Code, rec.Body)
	}
	if rec := api.send(t, "DELETE", "/api/v1/auth/sessions/"+phoneID, browserRequest{cookie: tok}); rec.Code != http.StatusNoContent {
		t.Fatalf("sign out the phone = %d %s", rec.Code, rec.Body)
	}
	if api.signedIn(t, phone) {
		t.Error("the phone is still signed in")
	}
	if rec := api.send(t, "DELETE", "/api/v1/auth/sessions", browserRequest{cookie: tok}); rec.Code != http.StatusNoContent {
		t.Fatalf("sign out the others = %d", rec.Code)
	}
	if got := list(); len(got) != 1 || !got[0].Current {
		t.Errorf("after signing out the others: %+v", got)
	}
	if api.signedIn(t, laptop) {
		t.Error("the laptop is still signed in")
	}
	if !api.signedIn(t, hereCookie) {
		t.Error("this device was signed out")
	}
}

// Wrong current passwords at Change password count against the email, as
// failed sign-ins do: past the limit it is refused as a sign-in is, a 429
// with Retry-After.
func TestPasswordChangeLimit(t *testing.T) {
	api := newTestAPI(t)
	u, _ := api.userWith(t, role.KeyEmployee)
	_, tok, _ := api.login(t, u.Email, "password123", true)
	for range 10 {
		api.send(t, "PUT", "/api/v1/users/me/password", browserRequest{cookie: tok, body: map[string]string{"current_password": "wrong-password", "new_password": "password456"}})
	}
	rec := api.send(t, "PUT", "/api/v1/users/me/password", browserRequest{cookie: tok, body: map[string]string{"current_password": "password123", "new_password": "password456"}})
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" || !strings.Contains(rec.Body.String(), "auth.too_many_attempts") {
		t.Errorf("blocked = %d %s, Retry-After %q", rec.Code, rec.Body, rec.Header().Get("Retry-After"))
	}
}

// Changing one's password signs out the other devices and keeps this one; an
// administrator's reset, or deleting the account, signs out all of them.
func TestPasswordChangesEndSessions(t *testing.T) {
	api := newTestAPI(t)
	u, _ := api.userWith(t, role.KeyEmployee)
	_, tok, here := api.login(t, u.Email, "password123", true)
	_, _, elsewhere := api.login(t, u.Email, "password123", true)

	rec := api.send(t, "PUT", "/api/v1/users/me/password", browserRequest{cookie: tok, body: map[string]string{"current_password": "wrong-password", "new_password": "password456"}})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "current_password") {
		t.Fatalf("a wrong current password = %d %s", rec.Code, rec.Body)
	}
	rec = api.send(t, "PUT", "/api/v1/users/me/password", browserRequest{cookie: tok, body: map[string]string{"current_password": "password123", "new_password": "password456"}})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("change password = %d %s", rec.Code, rec.Body)
	}
	if api.signedIn(t, elsewhere) {
		t.Error("another device still signed in after a password change")
	}
	if !api.signedIn(t, here) {
		t.Fatal("this device was signed out by its own password change")
	}

	_, adminTok, _ := api.login(t, "admin@example.com", "password123", true)
	if rec := api.send(t, "PUT", "/api/v1/users/"+u.ID.String()+"/password", browserRequest{cookie: adminTok, body: map[string]string{"password": "password789"}}); rec.Code != http.StatusNoContent {
		t.Fatalf("reset = %d %s", rec.Code, rec.Body)
	}
	if api.signedIn(t, here) {
		t.Error("still signed in after an administrator's reset")
	}
	if k := api.kinds(t); !slices.Contains(k, "password_failed:bad_password") || !slices.Contains(k, "password_set:changed") || !slices.Contains(k, "password_set:set_by_administrator") {
		t.Errorf("security log %v", k)
	}

	_, _, again := api.login(t, u.Email, "password789", true)
	if rec := api.send(t, "DELETE", "/api/v1/users/"+u.ID.String(), browserRequest{cookie: adminTok}); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d", rec.Code)
	}
	if api.signedIn(t, again) {
		t.Error("still signed in after the account was deleted")
	}
}

// A sign-in's cookie works only while it is live: after Sign out, or after
// that device is signed out from another sign-in, it is refused at once.
func TestEndedSignInSignsNothingIn(t *testing.T) {
	for _, tc := range []struct {
		name string
		end  func(t *testing.T, api *testAPI, u user.User, sid uuid.UUID, cookie *http.Cookie)
	}{
		{"sign out", func(t *testing.T, api *testAPI, _ user.User, _ uuid.UUID, cookie *http.Cookie) {
			if rec := api.send(t, "POST", "/api/v1/auth/logout", browserRequest{cookie: cookie.Value, origin: appOrigin}); rec.Code != http.StatusNoContent {
				t.Fatalf("logout = %d %s", rec.Code, rec.Body)
			}
		}},
		{"signed out from another device", func(t *testing.T, api *testAPI, u user.User, sid uuid.UUID, _ *http.Cookie) {
			_, other, _ := api.login(t, u.Email, "password123", false)
			if rec := api.do(t, "DELETE", "/api/v1/auth/sessions/"+sid.String(), other, nil); rec.Code != http.StatusNoContent {
				t.Fatalf("end the first device = %d %s", rec.Code, rec.Body)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := newTestAPI(t)
			u, _ := api.userWith(t, role.KeyEmployee)
			claims, access, cookie := api.login(t, u.Email, "password123", true)
			if rec := api.do(t, "GET", "/api/v1/auth/sessions", access, nil); rec.Code != http.StatusOK {
				t.Fatalf("sessions = %d %s", rec.Code, rec.Body)
			}
			tc.end(t, api, u, claims.sessionID(), cookie)
			if rec := api.do(t, "GET", "/api/v1/auth/sessions", access, nil); rec.Code != http.StatusUnauthorized {
				t.Errorf("after the sign-in ended = %d, want 401", rec.Code)
			}
		})
	}
}
