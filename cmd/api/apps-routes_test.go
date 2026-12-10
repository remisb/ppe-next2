package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/remisb/foundation/kit"

	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/domain/role"
)

const testAppsURL = "https://apps.example.com"

func appsTestAPI(t *testing.T) *testAPI {
	t.Helper()
	cfg := testConfig()
	cfg.AppsURL = testAppsURL
	return newTestAPIWith(t, cfg)
}

// testVerifier is a PKCE verifier and its S256 challenge.
const testVerifier = "the-apps-verifier-of-forty-three-characters-or-more"

func testChallenge() string {
	sum := sha256.Sum256([]byte(testVerifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// authorizeApp is the hand-over's answer to the session's cookie: the
// redirect and, when it hands one over, the code in its fragment.
func authorizeApp(t *testing.T, a *testAPI, session, slug, returnTo string) (*httptest.ResponseRecorder, string) {
	t.Helper()
	q := url.Values{"app": {slug}, "challenge": {testChallenge()}, "state": {"st8"}, "return": {returnTo}}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/apps/authorize?"+q.Encode(), nil)
	if session != "" {
		req.AddCookie(&http.Cookie{Name: testSessionCookie.name(), Value: session})
	}
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	loc, _ := url.Parse(rec.Header().Get("Location"))
	frag, _ := url.ParseQuery(loc.Fragment)
	return rec, frag.Get("code")
}

// fromApps sends a request as a published app does: from the apps origin,
// with its token (if any) as Bearer, no cookie and no CSRF header.
func fromApps(t *testing.T, a *testAPI, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r = strings.NewReader(string(b))
	}
	req := httptest.NewRequest(method, path, r)
	req.Header.Set("Origin", testAppsURL)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return rec
}

// appToken runs the hand-over for the session's user and slug and returns
// the app token.
func appToken(t *testing.T, a *testAPI, session, slug string) string {
	t.Helper()
	rec, code := authorizeApp(t, a, session, slug, testAppsURL+"/"+slug+"/")
	if rec.Code != http.StatusSeeOther || code == "" {
		t.Fatalf("authorize %s: %d %s %s", slug, rec.Code, rec.Header().Get("Location"), rec.Body)
	}
	rec = fromApps(t, a, http.MethodPost, "/api/v1/apps/token", "", map[string]string{"app": slug, "code": code, "verifier": testVerifier})
	var out appTokenResponse
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil || out.Token == "" || out.App != slug {
		t.Fatalf("token %s: %d %s", slug, rec.Code, rec.Body)
	}
	return out.Token
}

// A published app on the apps origin is handed a token by its user's
// session, capped to the app's actions as its user holds them; it signs in
// by it from that origin alone, never by the cookie, and refreshes and
// revokes it (A15-2).
func TestAppHandOver(t *testing.T) {
	a := appsTestAPI(t)
	// Scan SIMs' audience, and Users, which the app may not use.
	session := a.tokenWith(t, role.SIMCardsManage, role.SIMCardsRead, role.UsersRead)

	rec, code := authorizeApp(t, a, session, "sim-scan", testAppsURL+"/sim-scan/~beta/")
	loc := rec.Header().Get("Location")
	if rec.Code != http.StatusSeeOther || code == "" || !strings.HasPrefix(loc, testAppsURL+"/sim-scan/~beta/#") || !strings.Contains(loc, "state=st8") ||
		rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("authorize: %d %q %v", rec.Code, loc, rec.Header())
	}
	if rec := fromApps(t, a, http.MethodPost, "/api/v1/apps/token", "", map[string]string{"app": "sim-scan", "code": code, "verifier": strings.Repeat("x", 43)}); rec.Code != http.StatusUnauthorized {
		t.Errorf("a wrong verifier: %d %s", rec.Code, rec.Body)
	}
	if rec := fromApps(t, a, http.MethodPost, "/api/v1/apps/token", "", map[string]string{"app": "sim-scan", "code": code, "verifier": testVerifier}); rec.Code != http.StatusUnauthorized {
		t.Errorf("a code spent by a wrong verifier, used again: %d %s", rec.Code, rec.Body)
	}

	token := appToken(t, a, session, "sim-scan")
	rec = fromApps(t, a, http.MethodGet, "/api/v1/apps/me", token, nil)
	var me appMeResponse
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &me) != nil || me.App != "sim-scan" || len(me.Actions) != 2 || me.User.ID == uuid.Nil {
		t.Fatalf("me: %d %s", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != testAppsURL || rec.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Errorf("CORS for the apps origin: %v", rec.Header())
	}

	// Within the cap, and without a CSRF header: past the gate. Outside it,
	// though the user holds it: 403.
	if rec := fromApps(t, a, http.MethodPost, "/api/v1/assets/sim-cards/batch/check", token, map[string]any{}); rec.Code == http.StatusUnauthorized || rec.Code == http.StatusForbidden {
		t.Errorf("a route within the cap: %d %s", rec.Code, rec.Body)
	}
	if rec := fromApps(t, a, http.MethodGet, "/api/v1/users", token, nil); rec.Code != http.StatusForbidden {
		t.Errorf("a route outside the cap: %d %s", rec.Code, rec.Body)
	}
	// A route any signed-in user may call is not an app's.
	if rec := fromApps(t, a, http.MethodGet, "/api/v1/auth/session", token, nil); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "auth.app_not_allowed") {
		t.Errorf("the session's own route: %d %s", rec.Code, rec.Body)
	}

	// The cookie never signs in a request from the apps origin; the token
	// signs in no request from anywhere else.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/session", nil)
	req.Header.Set("Origin", testAppsURL)
	withSession(req, session)
	if rec := httptest.NewRecorder(); func() int { a.handler.ServeHTTP(rec, req); return rec.Code }() != http.StatusUnauthorized {
		t.Errorf("the cookie from the apps origin: %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/apps/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	if rec := httptest.NewRecorder(); func() int { a.handler.ServeHTTP(rec, req); return rec.Code }() != http.StatusUnauthorized {
		t.Errorf("the token from another origin: %d", rec.Code)
	}
	// A session's own request is the staff app's as before: no app token.
	if rec := a.do(t, http.MethodGet, "/api/v1/apps/me", session, nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("me by the session: %d %s", rec.Code, rec.Body)
	}

	// Refresh: a new token, the old one ended. Revoke: signed out.
	rec = fromApps(t, a, http.MethodPost, "/api/v1/apps/token/refresh", token, nil)
	var fresh appTokenResponse
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &fresh) != nil || fresh.Token == "" || fresh.Token == token {
		t.Fatalf("refresh: %d %s", rec.Code, rec.Body)
	}
	if rec := fromApps(t, a, http.MethodGet, "/api/v1/apps/me", token, nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("the refreshed token: %d", rec.Code)
	}
	if rec := fromApps(t, a, http.MethodDelete, "/api/v1/apps/token", fresh.Token, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d %s", rec.Code, rec.Body)
	}
	if rec := fromApps(t, a, http.MethodGet, "/api/v1/apps/me", fresh.Token, nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("a revoked token: %d", rec.Code)
	}
}

// The hand-over refuses what is not the session's app to open.
func TestAppHandOverRefuses(t *testing.T) {
	a := appsTestAPI(t)
	session := a.tokenWith(t, role.SIMCardsManage)
	for name, tc := range map[string]struct {
		session, slug, returnTo string
		want                    int
	}{
		"not signed in: App Launcher":                {"", "sim-scan", testAppsURL + "/sim-scan/", http.StatusSeeOther},
		"a tile the user does not see: App Launcher": {session, "docs-scan", testAppsURL + "/docs-scan/", http.StatusSeeOther},
		"an app here, not published":                 {session, "workwear", testAppsURL + "/workwear/", http.StatusSeeOther},
		"a return outside the app":                   {session, "sim-scan", testAppsURL + "/docs-scan/", http.StatusBadRequest},
		"a return on the API's own site":             {session, "sim-scan", "https://work.example.com/apps/sim-scan/", http.StatusBadRequest},
	} {
		rec, code := authorizeApp(t, a, tc.session, tc.slug, tc.returnTo)
		if rec.Code != tc.want || code != "" {
			t.Errorf("%s: %d %s %s", name, rec.Code, rec.Header().Get("Location"), rec.Body)
		}
		if tc.want == http.StatusSeeOther && rec.Header().Get("Location") != "https://work.example.com/apps/" {
			t.Errorf("%s: to %s", name, rec.Header().Get("Location"))
		}
	}
	// Without API_APPS_URL no app is handed a token.
	off := newTestAPI(t)
	if rec, _ := authorizeApp(t, off, off.tokenWith(t, role.SIMCardsManage), "sim-scan", testAppsURL+"/sim-scan/"); rec.Code != http.StatusNotFound {
		t.Errorf("apps off: %d %s", rec.Code, rec.Body)
	}
}

// TestAppTokensReachOnlyTheirRoutes: an app token gets past the gate of no
// route any signed-in user may call (the session's own screens); the routes
// for apps (TestAppHandOver calls each) and a route's permission decide the
// rest.
func TestAppTokensReachOnlyTheirRoutes(t *testing.T) {
	a := appsTestAPI(t)
	token := appToken(t, a, a.tokenWith(t, role.SIMCardsManage), "sim-scan")
	cfg := testConfig()
	cfg.AppsURL = testAppsURL
	n := 0
	for _, r := range buildRouter(cfg, a.svc, kit.SystemClock()).routes {
		if r.access.public || r.access.apps || r.access.perm != "" || len(r.access.anyOf) > 0 {
			continue
		}
		n++
		method, path, _ := strings.Cut(r.pattern, " ")
		path = wildcard.ReplaceAllString(path, uuid.NewString())
		var body any
		if method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch {
			body = map[string]any{}
		}
		rec := fromApps(t, a, method, path, token, body)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "auth.app_not_allowed") {
			t.Errorf("%s: %d %s", r.pattern, rec.Code, rec.Body)
		}
	}
	if n < 20 {
		t.Errorf("only %d routes any signed-in user may call", n)
	}
	if rec := fromApps(t, a, http.MethodGet, "/api/v1/apps/me", token, nil); rec.Code != http.StatusOK {
		t.Errorf("the token after: %d", rec.Code)
	}
	// The reads the apps need with no permission of their own admit it (A15-3b).
	for pattern := range appsToo {
		method, path, _ := strings.Cut(pattern, " ")
		path = wildcard.ReplaceAllString(path, uuid.NewString())
		var body any
		if method == http.MethodPost {
			body = map[string]any{"path": "/sim-scan/", "message": "x"}
		}
		rec := fromApps(t, a, method, path, token, body)
		if rec.Code == http.StatusUnauthorized || rec.Code == http.StatusForbidden {
			t.Errorf("%s by the token: %d %s", pattern, rec.Code, rec.Body)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != testAppsURL {
			t.Errorf("%s: Access-Control-Allow-Origin %q", pattern, got)
		}
	}
}

// Scan Documents' token holds personnel.document.read, which lists identity
// documents in the vault (ADR 0010), yet reaches no vault route: the apps keep
// to Personnel files' routes.
func TestAppTokensReachNoVaultRoute(t *testing.T) {
	a := appsTestAPI(t)
	token := appToken(t, a, a.tokenWith(t, role.PersonnelDocumentsRead, role.PersonnelDocumentsManage, role.AppsPreview), "docs-scan")
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/vault/types"},
		{http.MethodPost, "/api/v1/vault/search"},
	} {
		var body any
		if c.method == http.MethodPost {
			body = map[string]any{"query": "a"}
		}
		rec := fromApps(t, a, c.method, c.path, token, body)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "auth.app_not_allowed") {
			t.Errorf("%s %s by the token: %d %s", c.method, c.path, rec.Code, rec.Body)
		}
	}
}

// The hand-over against the database, as ppe_app: the code kept in schema
// links and purged, the token in identity's, its sign-in and sign-out in the
// security log; the token's request reaches the SIM cards' repository.
func TestPostgresAppHandOver(t *testing.T) {
	a, owner := newPostgresAPI(t)
	ctx := t.Context()
	token := appToken(t, a, a.tokenWith(t, role.SIMCardsManage, role.SIMCardsRead), "sim-scan")
	rec := fromApps(t, a, http.MethodPost, "/api/v1/assets/sim-cards/batch/check", token, map[string]any{"provider": "Telia", "cards": []map[string]string{{"iccid": "8937001234567890123"}}})
	if rec.Code == http.StatusUnauthorized || rec.Code == http.StatusForbidden || rec.Code >= 500 {
		t.Errorf("a SIM check by the token: %d %s", rec.Code, rec.Body)
	}
	if rec := fromApps(t, a, http.MethodGet, "/api/v1/users", token, nil); rec.Code != http.StatusForbidden {
		t.Errorf("Users by the token: %d", rec.Code)
	}
	if rec := fromApps(t, a, http.MethodDelete, "/api/v1/apps/token", token, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d %s", rec.Code, rec.Body)
	}
	var kinds []string
	rows, err := owner.Query(ctx, `SELECT kind FROM identity.auth_events WHERE kind LIKE 'app_%' ORDER BY at, kind`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		kinds = append(kinds, k)
	}
	if rows.Close(); strings.Join(kinds, ",") != "app_signed_in,app_signed_out" {
		t.Errorf("the security log's app events: %v", kinds)
	}
	// Security shows them, the app as the reason.
	rec = a.do(t, http.MethodGet, "/api/v1/security/events?kind=app_signed_in", a.signIn(t, a.admin), nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"kind":"app_signed_in"`) || !strings.Contains(rec.Body.String(), `"reason":"sim-scan"`) {
		t.Errorf("Security's events: %d %s", rec.Code, rec.Body)
	}
	var codes int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM links.tokens WHERE kind = 'identity.app_code' AND uses_left = 0`).Scan(&codes); err != nil || codes != 1 {
		t.Errorf("the spent code: %d %v", codes, err)
	}
	if _, err := owner.Exec(ctx, `UPDATE links.tokens SET expires_at = now() - interval '2 days'`); err != nil {
		t.Fatal(err)
	}
	if n, err := a.svc.appCodes.Purge(ctx, 24*time.Hour); err != nil || n != 1 {
		t.Errorf("the upkeep's purge as ppe_app: %d %v", n, err)
	}
}

// An app token never passes a recent sign-in, though its session's password
// was entered a moment ago: Show PIN and PUK, a user's changes, … are the
// staff apps' (A15-2).
func TestAppTokensNeverStepUp(t *testing.T) {
	now := time.Now()
	recent := requireRecentSignIn(kit.SystemClock(), time.Hour)
	for name, a := range map[string]authn{
		"the session":  {UserID: uuid.New(), AuthTime: now},
		"an app token": {UserID: uuid.New(), AuthTime: now, app: kit.Principal{Kind: kit.PrincipalAppToken, App: "sim-scan"}},
	} {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req = req.WithContext(withAuthn(req.Context(), authnResult{a: a}))
		rec := httptest.NewRecorder()
		recent(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })(rec, req)
		if want := map[bool]int{false: http.StatusNoContent, true: http.StatusForbidden}[a.byApp()]; rec.Code != want {
			t.Errorf("%s: %d, want %d", name, rec.Code, want)
		}
	}
}

// With API_ALLOWED_ORIGINS set too, the apps origin is still answered by its
// own CORS, which lists it, and not refused by the other's (A15-2).
func TestAppsOriginBesideAllowedOrigins(t *testing.T) {
	cfg := testConfig()
	cfg.AppsURL, cfg.AllowedOrigins = testAppsURL, []string{"https://other.example.com"}
	a := newTestAPIWith(t, cfg)
	token := appToken(t, a, a.tokenWith(t, role.SIMCardsManage), "sim-scan")
	// A download's name and an error's reference are readable there (the browser hides other headers).
	if rec := fromApps(t, a, http.MethodGet, "/api/v1/apps/me", token, nil); rec.Code != http.StatusOK || rec.Header().Get("Access-Control-Allow-Origin") != testAppsURL ||
		rec.Header().Get("Access-Control-Expose-Headers") != "Content-Disposition, X-Request-ID" {
		t.Errorf("the apps origin: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	req.Header.Set("Origin", "https://evil.example.com")
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("an origin neither lists: %d", rec.Code)
	}
}

// An app token's request is audited as its app's, whatever app the header
// names, with the build's version only when the header names no app or the
// token's own (A15-2).
func TestAppTokenRequestsAreTheirApps(t *testing.T) {
	a := appsTestAPI(t)
	token := appToken(t, a, a.tokenWith(t, role.SIMCardsManage), "sim-scan")
	rs := &resolver{sessions: a.svc.identity, access: a.svc.access, apps: a.svc.identity, appsOrigin: testAppsURL, cookies: testSessionCookie}
	var got audit.Request
	h := requestContext(rs, func(string) bool { return true })(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = audit.RequestFrom(r.Context())
	}))
	for name, tc := range map[string]struct{ app, version string }{
		"no app named":          {"", "2026.12.08-aa1"},
		"its own app":           {"sim-scan", "2026.12.08-aa1"},
		"another app named":     {"docs-scan", ""},
		"the staff app's words": {"workwear", ""},
	} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/apps/me", nil)
		req.Header.Set("Origin", testAppsURL)
		req.Header.Set("Authorization", "Bearer "+token)
		if tc.app != "" {
			req.Header.Set(appHeader, tc.app)
		}
		req.Header.Set(appVersionHeader, "2026.12.08-aa1")
		h.ServeHTTP(httptest.NewRecorder(), req)
		if got.Source != "sim-scan" || got.AppVersion != tc.version || got.UserID == uuid.Nil {
			t.Errorf("%s: source %q, version %q, user %v", name, got.Source, got.AppVersion, got.UserID)
		}
	}
}
