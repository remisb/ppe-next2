package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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

// The test API's session cookie: its configuration is https.
var testSessionCookie = sessionCookie{secure: strings.HasPrefix(testConfig().PublicBaseURL, "https://")}

// cookieSession starts a sign-in of u's, as login does, and returns its
// session cookie's value.
func (a *testAPI) cookieSession(t *testing.T, u user.User) string {
	t.Helper()
	_, raw := a.startSession(t, u.ID)
	return raw
}

// call is one request: its session cookie, an Authorization: Bearer header
// (which signs nothing in since A12-4c) and the CSRF header, each optional.
type call struct {
	cookie, bearer string
	csrf           bool
	extra          []*http.Cookie
}

func (a *testAPI) sendAs(t *testing.T, method, path string, c call, body any) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, r)
	if c.cookie != "" {
		req.AddCookie(&http.Cookie{Name: testSessionCookie.name(), Value: c.cookie})
	}
	for _, ck := range c.extra {
		req.AddCookie(ck)
	}
	if c.bearer != "" {
		req.Header.Set("Authorization", "Bearer "+c.bearer)
	}
	if c.csrf {
		req.Header.Set(csrfHeader, "fetch")
	}
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return rec
}

// setCookie is the response's cookie name, or nil.
func setCookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// Every route, called by each built-in role's user signed in by the session
// cookie: exactly the access TestRoutePolicy pins.
func TestRoutePolicyWithSessions(t *testing.T) {
	api := newTestAPI(t)
	cookies := map[string]string{}
	for _, key := range role.BuiltinKeys() {
		u, _ := api.userWith(t, key)
		cookies[key] = api.cookieSession(t, u)
	}
	for pattern, rule := range policy {
		if rule.audience == "public" || rule.audience == "apps" {
			continue
		}
		method, path, _ := strings.Cut(pattern, " ")
		path = wildcard.ReplaceAllString(path, uuid.NewString())
		var body any
		if method == http.MethodPost || method == http.MethodPut {
			body = map[string]any{}
		}
		t.Run(pattern, func(t *testing.T) {
			if code := api.sendAs(t, method, path, call{csrf: true}, body).Code; code != http.StatusUnauthorized {
				t.Errorf("no sign-in: %d, want 401", code)
			}
			for _, key := range role.BuiltinKeys() {
				code := api.sendAs(t, method, path, call{cookie: cookies[key], csrf: true}, body).Code
				allowed := slices.Contains(allowedRoles[rule.audience], key)
				switch {
				case allowed && (code == http.StatusUnauthorized || code == http.StatusForbidden):
					t.Errorf("role %s: %d, want access", key, code)
				case !allowed && code != http.StatusForbidden:
					t.Errorf("role %s: %d, want 403", key, code)
				}
			}
		})
	}
}

// A request signed in by the session cookie needs the CSRF header for an
// unsafe method, an Authorization header or not; a public route never asks.
func TestSessionCookieCSRF(t *testing.T) {
	api := newTestAPI(t)
	u, _ := api.userWith(t, role.KeyEmployee)
	cookie := api.cookieSession(t, u)
	lang := map[string]string{"language": "lt"}

	rec := api.sendAs(t, "PUT", "/api/v1/users/me/language", call{cookie: cookie}, lang)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "auth.csrf_header_missing") {
		t.Errorf("cookie without the header = %d %s", rec.Code, rec.Body)
	}
	if rec := api.sendAs(t, "PUT", "/api/v1/users/me/language", call{cookie: cookie, csrf: true}, lang); rec.Code >= 400 {
		t.Errorf("cookie with the header = %d %s", rec.Code, rec.Body)
	}
	if rec := api.sendAs(t, "PUT", "/api/v1/users/me/language", call{cookie: cookie, bearer: cookie}, lang); rec.Code != http.StatusForbidden {
		t.Errorf("cookie and a Bearer header, no CSRF header = %d %s, want 403", rec.Code, rec.Body)
	}
	if rec := api.sendAs(t, "GET", "/api/v1/auth/session", call{cookie: cookie}, nil); rec.Code != http.StatusOK {
		t.Errorf("a read needs no header = %d %s", rec.Code, rec.Body)
	}
	if rec := api.sendAs(t, "POST", "/api/v1/auth/logout", call{cookie: api.cookieSession(t, u)}, nil); rec.Code != http.StatusNoContent {
		t.Errorf("a public route with a cookie = %d %s", rec.Code, rec.Body)
	}
}

// An Authorization header signs nothing in since the JWT went (A12-4c), not
// even one carrying a live session's token: alone it is 401, and beside a
// session cookie the cookie alone decides.
func TestAuthorizationHeaderIsNoSignIn(t *testing.T) {
	api := newTestAPI(t)
	u, live := api.userWith(t, role.KeyEmployee)
	for _, path := range []string{"/api/v1/auth/session", "/api/v1/users/me"} {
		if rec := api.sendAs(t, "GET", path, call{bearer: live}, nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s with a Bearer header alone = %d, want 401", path, rec.Code)
		}
	}
	rec := api.sendAs(t, "GET", "/api/v1/auth/session", call{cookie: live, bearer: "not-a-token"}, nil)
	if got := decode[sessionResponse](t, rec.Body.Bytes()); rec.Code != http.StatusOK || got.User.ID != u.ID {
		t.Errorf("a cookie beside a Bearer header = %d %s", rec.Code, rec.Body)
	}
}

// A session cookie's permissions are the user's roles' now: a role change
// through the API reaches it at once, and an ended sign-in stops it at once.
func TestSessionLivePermissions(t *testing.T) {
	api := newTestAPI(t)
	ctx := context.Background()
	u, _ := api.userWith(t, role.KeyEmployee)
	cookie := api.cookieSession(t, u)
	if code := api.sendAs(t, "GET", "/api/v1/users", call{cookie: cookie}, nil).Code; code != http.StatusForbidden {
		t.Fatalf("before = %d, want 403", code)
	}
	_, admin := api.userWith(t, role.KeyAdmin)
	employee, err := api.svc.roles.Get(ctx, role.EmployeeID)
	if err != nil {
		t.Fatal(err)
	}
	perms := append(role.Strings(employee.Permissions), string(role.UsersRead))
	body := map[string]any{"name": employee.Name, "description": employee.Description, "permissions": perms}
	if rec := api.sendAs(t, "PUT", "/api/v1/roles/"+role.EmployeeID.String(), call{cookie: admin, csrf: true}, body); rec.Code != http.StatusOK {
		t.Fatalf("role change = %d %s", rec.Code, rec.Body)
	}
	if rec := api.sendAs(t, "GET", "/api/v1/users", call{cookie: cookie}, nil); rec.Code != http.StatusOK {
		t.Errorf("after the role change = %d %s", rec.Code, rec.Body)
	}
	if err := api.svc.identity.EndUserSessions(ctx, actingSystem(api.admin.ID), u.ID, uuid.NullUUID{}); err != nil {
		t.Fatal(err)
	}
	if code := api.sendAs(t, "GET", "/api/v1/auth/session", call{cookie: cookie}, nil).Code; code != http.StatusUnauthorized {
		t.Errorf("after the sign-in ended = %d, want 401", code)
	}
}

// Login sets the session cookie and clears a refresh cookie from before
// A11-3a; GET /auth/session answers the sign-in; the exchange is gone (A12-4b:
// 401, the refresh cookie cleared); Confirm your password rotates the session
// cookie; logout ends it and clears both.
func TestSessionRoutes(t *testing.T) {
	api := newTestAPI(t)
	u, _ := api.userWith(t, role.KeyEmployee)

	login := api.sendAs(t, "POST", "/api/v1/auth/login", call{}, map[string]any{"email": u.Email, "password": "password123", "keep_signed_in": true})
	if login.Code != http.StatusOK {
		t.Fatalf("login = %d %s", login.Code, login.Body)
	}
	ck := setCookie(login, testSessionCookie.name())
	if ck == nil || ck.Value == "" || ck.Path != "/" || !ck.HttpOnly || !ck.Secure || ck.SameSite != http.SameSiteStrictMode || ck.MaxAge <= 0 || ck.Domain != "" {
		t.Fatalf("session cookie = %+v", ck)
	}
	if c := setCookie(login, refreshCookie); c == nil || c.MaxAge >= 0 || strings.Contains(login.Body.String(), "access_token") {
		t.Errorf("login leaves the refresh cookie (%+v) or gives an access token: %s", c, login.Body)
	}

	rec := api.sendAs(t, "GET", "/api/v1/auth/session", call{cookie: ck.Value}, nil)
	var got sessionResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != http.StatusOK || got.User.ID != u.ID || got.SessionID == "" || !slices.Contains(got.Permissions, string(role.EmployeeSizesRead)) || got.AuthTime.IsZero() {
		t.Fatalf("session = %d %+v", rec.Code, got)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("the session answer may be cached")
	}
	if code := api.sendAs(t, "GET", "/api/v1/auth/session", call{cookie: "nonsense"}, nil).Code; code != http.StatusUnauthorized {
		t.Errorf("a wrong cookie = %d", code)
	}

	// The exchange is gone: a refresh cookie from before A11-3a signs in again.
	ex := api.sendAs(t, "POST", "/api/v1/auth/session", call{extra: []*http.Cookie{{Name: refreshCookie, Value: "a.1.refresh"}}}, nil)
	if ex.Code != http.StatusUnauthorized {
		t.Errorf("exchange = %d %s, want 401", ex.Code, ex.Body)
	}
	if c := setCookie(ex, refreshCookie); c == nil || c.MaxAge >= 0 {
		t.Errorf("the exchange leaves the refresh cookie: %+v", c)
	}

	// Confirm your password with the cookie: auth_time moves, the token rotates.
	before := got.AuthTime
	time.Sleep(2 * time.Millisecond)
	re := api.sendAs(t, "POST", "/api/v1/auth/reauth", call{cookie: ck.Value, csrf: true}, map[string]string{"password": "password123"})
	reCk := setCookie(re, testSessionCookie.name())
	if re.Code != http.StatusOK || reCk == nil || reCk.Value == ck.Value {
		t.Fatalf("reauth = %d %s, cookie %+v", re.Code, re.Body, reCk)
	}
	if code := api.sendAs(t, "GET", "/api/v1/auth/session", call{cookie: ck.Value}, nil).Code; code != http.StatusUnauthorized {
		t.Errorf("the cookie before reauth = %d, want 401", code)
	}
	rec = api.sendAs(t, "GET", "/api/v1/auth/session", call{cookie: reCk.Value}, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if !got.AuthTime.After(before) {
		t.Errorf("auth_time %v, before %v", got.AuthTime, before)
	}

	// Logout by the session cookie alone: ended, both cookies cleared.
	out := api.sendAs(t, "POST", "/api/v1/auth/logout", call{cookie: reCk.Value}, nil)
	if out.Code != http.StatusNoContent {
		t.Fatalf("logout = %d %s", out.Code, out.Body)
	}
	for _, name := range []string{testSessionCookie.name(), refreshCookie} {
		if c := setCookie(out, name); c == nil || c.MaxAge >= 0 {
			t.Errorf("logout leaves %s: %+v", name, c)
		}
	}
	if code := api.sendAs(t, "GET", "/api/v1/auth/session", call{cookie: reCk.Value}, nil).Code; code != http.StatusUnauthorized {
		t.Errorf("after logout = %d", code)
	}
}

// Over http (development, e2e) the cookie is ppe_session without Secure;
// over https __Host-ppe_session, Secure: one rule sets, reads and clears it.
func TestSessionCookieNames(t *testing.T) {
	for _, c := range []struct {
		secure bool
		name   string
	}{{false, "ppe_session"}, {true, "__Host-ppe_session"}} {
		sc := sessionCookie{secure: c.secure}
		rec := httptest.NewRecorder()
		sc.set(rec, "tok", identity.Session{}, time.Now())
		sc.clear(rec)
		cks := rec.Result().Cookies()
		if len(cks) != 2 || cks[0].Name != c.name || cks[0].Secure != c.secure || cks[0].Path != "/" || cks[0].MaxAge != 0 ||
			cks[1].Name != c.name || cks[1].MaxAge >= 0 || cks[1].Path != "/" {
			t.Errorf("secure %v: %+v", c.secure, cks)
		}
		req := httptest.NewRequest("GET", "/", nil)
		req.AddCookie(&http.Cookie{Name: c.name, Value: "tok"})
		if sc.value(req) != "tok" {
			t.Errorf("secure %v: read %q", c.secure, sc.value(req))
		}
	}
}

// A request signed in by the session cookie names its sign-in for the audit
// trail and the security log.
func TestSessionCookieNamesTheSignIn(t *testing.T) {
	api := newTestAPI(t)
	u, _ := api.userWith(t, role.KeyEmployee)
	s, cookie := api.startSession(t, u.ID)
	rs := &resolver{sessions: api.svc.identity, access: api.svc.access, cookies: testSessionCookie}
	var got audit.Request
	var req kit.Request
	h := requestContext(rs, func(string) bool { return false })(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = audit.RequestFrom(r.Context())
		req, _ = kit.RequestFrom(r.Context())
	}))
	r := httptest.NewRequest("GET", "/api/v1/auth/session", nil)
	r.Header.Set("User-Agent", "Firefox"+strings.Repeat("x", 500))
	r.Header.Set(appHeader, "admin")
	r.AddCookie(&http.Cookie{Name: testSessionCookie.name(), Value: cookie})
	h.ServeHTTP(httptest.NewRecorder(), r)
	if got.SessionID != s.ID || got.UserID != u.ID {
		t.Errorf("audit request = %+v, want session %s of %s", got, s.ID, u.ID)
	}
	// identity records the same with its sign-ins and security events.
	// The browser's header cut to 400 bytes, as PPE's own sessions cut it.
	if req.ID != got.ID || req.IP != got.IP || req.IP == "" || len(req.UserAgent) != 400 || !strings.HasPrefix(req.UserAgent, "Firefox") || req.App != "admin" {
		t.Errorf("kit request = %+v, audit's %+v", req, got)
	}
}

// stuckSessions never answers until its context ends.
type stuckSessions struct{}

func (stuckSessions) Resolve(ctx context.Context, _ string) (kit.Principal, error) {
	<-ctx.Done()
	return kit.Principal{}, ctx.Err()
}

// The sign-in's lookup is bounded by the request timeout: resolve runs before
// the Timeout middleware, so a stuck database must not hold the request.
func TestResolveIsBoundedByTheTimeout(t *testing.T) {
	rs := &resolver{sessions: stuckSessions{}, cookies: testSessionCookie, timeout: 20 * time.Millisecond}
	req := httptest.NewRequest("GET", "/", nil)
	req.AddCookie(&http.Cookie{Name: testSessionCookie.name(), Value: "tok"})
	done := make(chan error, 1)
	go func() { _, err := rs.resolve(req); done <- err }()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("resolve = %v, want the deadline", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("resolve did not stop at the timeout")
	}
}
