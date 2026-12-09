package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/remisb/foundation/kit"
	"github.com/remisb/foundation/launcher"
	"github.com/remisb/foundation/launcher/launchertest"

	"github.com/remisb/ppe-next2/internal/domain/role"
)

// TestLauncherTilesAreValid: the launcher takes every tile the code declares
// with this site's configuration (NewService checks each), the published
// ones declaring their actions.
func TestLauncherTilesAreValid(t *testing.T) {
	a := newTestAPI(t)
	if _, err := newLauncher(launchertest.New(), a.svc.access, &memAuditor{}, a.svc.users, nil, testAppsURL, kit.SystemClock()); err != nil {
		t.Fatal(err)
	}
	for _, s := range launcherSpecs {
		if published := s.Tier == launcher.TierPublished; published != (len(s.Actions) > 0) {
			t.Errorf("%s: tier %s with actions %v", s.Slug, s.Tier, s.Actions)
		}
	}
	// Administration's tile follows every permission that opens one of its screens.
	for _, p := range []role.Permission{role.UsersManage, role.AuditRead, role.AppsManage} {
		if !slices.Contains(administration, p) {
			t.Errorf("Administration's tile misses %s", p)
		}
	}
}

// TestWebClientListsTheIcons: the web draws each picture the API accepts.
func TestWebClientListsTheIcons(t *testing.T) {
	src, err := os.ReadFile("../../web/packages/api-client/src/app-icons.ts")
	if err != nil {
		t.Fatal(err)
	}
	list := regexp.MustCompile(`(?s)APP_ICONS = \[(.*?)\] as const`).FindSubmatch(src)
	if list == nil {
		t.Fatal("no APP_ICONS list in app-icons.ts")
	}
	var web []string
	for _, m := range regexp.MustCompile(`'([^']+)'`).FindAllSubmatch(list[1], -1) {
		web = append(web, string(m[1]))
	}
	if icons := launcherConfig("").Icons; !slices.Equal(web, icons) {
		t.Errorf("app-icons.ts lists %v, the API %v", web, icons)
	}
}

// Manage apps and make new-app check a slug as the API does
// (@ppe/api-client's app-slugs.ts: kit.AppSlug and launcher.ReservedSlugs).
func TestWebClientKeepsTheSlugRule(t *testing.T) {
	src, err := os.ReadFile("../../web/packages/api-client/src/app-slugs.ts")
	if err != nil {
		t.Fatal(err)
	}
	pattern := regexp.MustCompile(`APP_SLUG_PATTERN = /(.+)/\n`).FindSubmatch(src)
	if pattern == nil || string(pattern[1]) != kit.AppSlug.String() {
		t.Errorf("app-slugs.ts's APP_SLUG_PATTERN is %q, the API's %q", pattern, kit.AppSlug.String())
	}
	list := regexp.MustCompile(`RESERVED_APP_SLUGS: readonly string\[\] = \[(.*?)\]`).FindSubmatch(src)
	if list == nil {
		t.Fatal("no RESERVED_APP_SLUGS list in app-slugs.ts")
	}
	var web []string
	for _, m := range regexp.MustCompile(`'([^']+)'`).FindAllSubmatch(list[1], -1) {
		web = append(web, string(m[1]))
	}
	if !slices.Equal(web, launcher.ReservedSlugs) {
		t.Errorf("app-slugs.ts reserves %v, the API %v", web, launcher.ReservedSlugs)
	}
}

// keysBeforeA11 is each permission's key before A11-1, as migration 0071's
// pairs name them: the code dropped them at A11-5a (0075), so the tests that
// show they are refused read them here.
func keysBeforeA11(t *testing.T) map[role.Permission]string {
	t.Helper()
	keysBeforeA11Once.Do(func() {
		src, err := os.ReadFile("../../internal/db/migrations/0071_action_keys.up.sql")
		if err != nil {
			keysBeforeA11Err = err
			return
		}
		keysBeforeA11Map = map[role.Permission]string{}
		for _, m := range regexp.MustCompile(`\('([^']+)', '([^']+)'\)`).FindAllSubmatch(src, -1) {
			keysBeforeA11Map[role.Permission(m[2])] = string(m[1])
		}
	})
	if keysBeforeA11Err != nil {
		t.Fatal(keysBeforeA11Err)
	}
	if len(keysBeforeA11Map) != 42 {
		t.Fatalf("0071 names %d pairs, want 42", len(keysBeforeA11Map))
	}
	return keysBeforeA11Map
}

var (
	keysBeforeA11Once sync.Once
	keysBeforeA11Map  map[role.Permission]string
	keysBeforeA11Err  error
)

// TestAdministrationIsTheWebsList: the Administration tile's audience is the
// permissions that open a screen of Administration, as the web lists them
// (ADMINISTRATION_PERMISSIONS in web/packages/app-shell/src/session.ts).
func TestAdministrationIsTheWebsList(t *testing.T) {
	src, err := os.ReadFile("../../web/packages/app-shell/src/session.ts")
	if err != nil {
		t.Fatal(err)
	}
	list := regexp.MustCompile(`(?s)ADMINISTRATION_PERMISSIONS: readonly Permission\[\] = \[(.*?)\]`).FindSubmatch(src)
	if list == nil {
		t.Fatal("no ADMINISTRATION_PERMISSIONS in session.ts")
	}
	var web []string
	for _, m := range regexp.MustCompile(`'([^']+)'`).FindAllSubmatch(list[1], -1) {
		web = append(web, string(m[1]))
	}
	if got := role.Strings(administration); !slices.Equal(got, web) {
		t.Errorf("the Administration tile's audience %v, the web's %v", got, web)
	}
}

// TestPublishedAppsDeclareTheirActions: each published app's build
// (web/apps/<slug>/public/app.json) is for its slug and asks for exactly
// the actions its tile's spec declares, and every published app the code
// declares has one; Publish refuses a build asking for more.
func TestPublishedAppsDeclareTheirActions(t *testing.T) {
	files, err := filepath.Glob("../../web/apps/*/public/app.json")
	if err != nil {
		t.Fatal(err)
	}
	built := map[string]launcher.Manifest{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var m launcher.Manifest
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&m); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if dir := filepath.Base(filepath.Dir(filepath.Dir(f))); m.Slug != dir {
			t.Errorf("%s names %s", f, m.Slug)
		}
		built[m.Slug] = m
	}
	for _, s := range launcherSpecs {
		m, ok := built[s.Slug]
		if s.Tier != launcher.TierPublished {
			if ok {
				t.Errorf("%s has an app.json but its tile is %s", s.Slug, s.Tier)
			}
			continue
		}
		if !ok {
			t.Errorf("published app %s has no web/apps/%s/public/app.json", s.Slug, s.Slug)
			continue
		}
		if !slices.Equal(m.Actions, s.Actions) {
			t.Errorf("%s's app.json asks for %v, its spec declares %v", s.Slug, m.Actions, s.Actions)
		}
		delete(built, s.Slug)
	}
	for slug := range built {
		t.Errorf("web/apps/%s/public/app.json but no published tile declares %s", slug, slug)
	}
}

// TestAppsPoliciesAllowTheTheme: the apps origin's policies are the
// foundation's with the theme script's hash, which is the hash of the
// script every published app's index.html has; and each index.html links
// no file of the staff origin's root (Publish refuses a build that does:
// the apps origin mounts it under /<slug>/).
func TestAppsPoliciesAllowTheTheme(t *testing.T) {
	ps := appsPolicies("https://work.example.com")
	for _, p := range launcher.Profiles {
		pol, ok := ps[p]
		if !ok || !strings.Contains(pol.CSP, "script-src 'self' "+themeScript) || !strings.Contains(pol.CSP, "connect-src 'self' https://work.example.com") ||
			!strings.Contains(pol.CSP, "frame-ancestors 'none'") {
			t.Errorf("profile %s: %q", p, pol.CSP)
		}
	}
	if !strings.Contains(ps[launcher.ProfileDevice].Permissions, "camera=(self)") || strings.Contains(ps[launcher.ProfileStandard].Permissions, "camera=(self)") {
		t.Errorf("camera: device %q, standard %q", ps[launcher.ProfileDevice].Permissions, ps[launcher.ProfileStandard].Permissions)
	}
	for _, s := range launcherSpecs {
		if s.Tier != launcher.TierPublished {
			continue
		}
		page, err := os.ReadFile("../../web/apps/" + s.Slug + "/index.html")
		if err != nil {
			t.Fatal(err)
		}
		script := regexp.MustCompile(`(?s)<script>(.*?)</script>`).FindSubmatch(page)
		if script == nil {
			t.Errorf("%s's index.html has no inline theme script", s.Slug)
			continue
		}
		sum := sha256.Sum256(script[1])
		if got := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"; got != themeScript {
			t.Errorf("%s's theme script hashes to %s, the policy allows %s", s.Slug, got, themeScript)
		}
		// Vite rewrites a link to a file of the app's public/ and its
		// /src/ entry; anything else would stay a link to the root.
		for _, m := range regexp.MustCompile(`(?:src|href)="/([^"]+)"`).FindAllSubmatch(page, -1) {
			name := string(m[1])
			if _, err := os.Stat("../../web/apps/" + s.Slug + "/public/" + name); err != nil && !strings.HasPrefix(name, "src/") {
				t.Errorf("%s's index.html links /%s, not one of its own files", s.Slug, name)
			}
		}
	}
}

// Without an apps origin (development), a published app's tile opens it
// under /apps/ on this site, where Vite's dev servers are.
func TestPublishedTilesOpenHereWithoutAnAppsOrigin(t *testing.T) {
	a := newTestAPI(t)
	rec := a.do(t, "GET", "/api/v1/launcher", a.tokenWith(t, role.SIMCardsManage, role.SIMCardsRead), nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"url":"https://work.example.com/apps/sim-scan/"`) {
		t.Errorf("launcher = %d %s", rec.Code, rec.Body)
	}
}

// App Launcher's routes on this API (launcherhttp under /api/v1): a tile
// is seen by its audience (one in testing by testers), Manage apps is the
// administrators', pins and feedback are the user's, a published app's
// tile opens on the apps origin, and an app token reads its own app's view
// but not the launcher.
func TestLauncherRoutes(t *testing.T) {
	a := appsTestAPI(t)
	_, admin := a.userWith(t, role.KeyAdmin)
	_, manager := a.userWith(t, role.KeyManager)
	_, tester := a.userWith(t, role.KeyManager, role.KeyTesters)
	_, staff := a.userWith(t, role.KeyEmployee)

	type tile struct {
		Slug string `json:"slug"`
		Tier string `json:"tier"`
		URL  string `json:"url"`
	}
	tilesOf := func(tok string) map[string]tile {
		t.Helper()
		rec := a.do(t, "GET", "/api/v1/launcher", tok, nil)
		var l struct {
			Tiles []tile `json:"tiles"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &l) != nil {
			t.Fatalf("launcher = %d %s", rec.Code, rec.Body)
		}
		out := map[string]tile{}
		for _, x := range l.Tiles {
			out[x.Slug] = x
		}
		return out
	}
	if got := tilesOf(staff); got["admin"].Slug != "" || got["sim-scan"].Slug != "" || got["workwear"].URL != "/" {
		t.Errorf("the employee role sees %v", got)
	}
	simsTok := a.tokenWith(t, role.SIMCardsManage, role.SIMCardsRead)
	if got := tilesOf(simsTok)["sim-scan"]; got.Tier != "published" || got.URL != testAppsURL+"/sim-scan/" {
		t.Errorf("Scan SIMs' tile = %+v", got)
	}

	poc := map[string]any{"slug": "size-helper", "kind": "app", "group": "workwear", "icon": "flask", "color": "#a33a7c",
		"href": "https://size.example.org/", "tier": "linked", "stage": "poc",
		"names":  map[string]string{"en": "Size Helper", "lt": "Dydžių pagalbininkas", "ru": "Помощник по размерам"},
		"any_of": []string{"assets.manage"}}
	// An audience by a key from before A11-1 names no action the registry
	// knows: refused, as a problem.
	if rec := a.do(t, "POST", "/api/v1/launcher/apps", admin, poc); rec.Code != http.StatusUnprocessableEntity ||
		!strings.HasPrefix(rec.Header().Get("Content-Type"), "application/problem+json") || !strings.Contains(rec.Body.String(), `"code":"launcher.invalid"`) {
		t.Errorf("register by a key from before A11-1 = %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	poc["any_of"] = []string{"asset.equipment.write"}
	if rec := a.do(t, "POST", "/api/v1/launcher/apps", manager, poc); rec.Code != http.StatusForbidden {
		t.Errorf("register without launcher.app.admin = %d", rec.Code)
	}
	if rec := a.do(t, "POST", "/api/v1/launcher/apps", admin, poc); rec.Code != http.StatusCreated {
		t.Fatalf("register = %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(t, "POST", "/api/v1/launcher/apps", admin, poc); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "launcher.slug_taken") {
		t.Errorf("register again = %d %s", rec.Code, rec.Body)
	}
	// A POC: testers with its audience only.
	if _, ok := tilesOf(manager)["size-helper"]; ok {
		t.Error("a manager sees a POC")
	}
	if _, ok := tilesOf(tester)["size-helper"]; !ok {
		t.Error("a tester does not see a POC")
	}
	poc["stage"] = "pilot"
	delete(poc, "slug")
	delete(poc, "kind")
	if rec := a.do(t, "PUT", "/api/v1/launcher/apps/size-helper", admin, poc); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"customized":true`) {
		t.Fatalf("update = %d %s", rec.Code, rec.Body)
	}
	if _, ok := tilesOf(manager)["size-helper"]; !ok {
		t.Error("a pilot is not seen by its audience")
	}
	if rec := a.do(t, "POST", "/api/v1/launcher/apps/size-helper/move", admin, map[string]any{"before": "workwear"}); rec.Code != http.StatusOK {
		t.Errorf("move = %d %s", rec.Code, rec.Body)
	}

	// Pins and feedback, on tiles the user sees.
	if rec := a.do(t, "PUT", "/api/v1/launcher/pins", manager, map[string]any{"slugs": []string{"size-helper", "orders"}}); rec.Code != http.StatusOK {
		t.Fatalf("pins = %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(t, "PUT", "/api/v1/launcher/pins", staff, map[string]any{"slugs": []string{"size-helper"}}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("pinning a tile not seen = %d", rec.Code)
	}
	if rec := a.do(t, "GET", "/api/v1/launcher", manager, nil); !strings.Contains(rec.Body.String(), `"pins":["size-helper","orders"]`) || !strings.Contains(rec.Body.String(), `"preview":false`) {
		t.Errorf("launcher = %s", rec.Body)
	}
	fb := map[string]any{"app": "size-helper", "rating": "confusing", "text": "Which size is mine?", "device": "phone", "language": "lt"}
	if rec := a.do(t, "POST", "/api/v1/launcher/feedback", manager, fb); rec.Code != http.StatusCreated {
		t.Fatalf("feedback = %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(t, "POST", "/api/v1/launcher/feedback", staff, fb); rec.Code != http.StatusNotFound {
		t.Errorf("feedback on an app not seen = %d", rec.Code)
	}
	if rec := a.do(t, "GET", "/api/v1/launcher/apps/size-helper/feedback", admin, nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Which size is mine?") {
		t.Errorf("feedback list = %d %s", rec.Code, rec.Body)
	}
	// Without the CSRF header a cookie's change is refused before the launcher.
	req := httptest.NewRequest("PUT", "/api/v1/launcher/pins", strings.NewReader(`{"slugs":[]}`))
	withSession(req, manager)
	req.Header.Del(csrfHeader)
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("pins without the CSRF header = %d", rec.Code)
	}

	// Scan SIMs' token reads its app's view, not the launcher, and manages
	// nothing even when its user may.
	adminSession := a.tokenWith(t, role.SIMCardsManage, role.SIMCardsRead, role.AppsManage)
	token := appToken(t, a, adminSession, "sim-scan")
	if rec := fromApps(t, a, "GET", "/api/v1/launcher/app", token, nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"channels":[]`) {
		t.Errorf("the app's view = %d %s", rec.Code, rec.Body)
	}
	if rec := fromApps(t, a, "GET", "/api/v1/launcher", token, nil); rec.Code != http.StatusForbidden {
		t.Errorf("the launcher by an app token = %d %s", rec.Code, rec.Body)
	}
	if rec := fromApps(t, a, "GET", "/api/v1/launcher/apps", token, nil); rec.Code != http.StatusForbidden {
		t.Errorf("Manage apps by an app token = %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(t, "GET", "/api/v1/launcher/app", manager, nil); rec.Code != http.StatusNotFound {
		t.Errorf("the app's view by a session = %d %s", rec.Code, rec.Body)
	}
}

// The apps origin (API_APPS_URL's host) serves published apps' pages and
// files, each with its profile's policy, and nothing of the API; the staff
// origin sends an app's old address there.
func TestAppsOrigin(t *testing.T) {
	a := appsTestAPI(t)
	ctx := context.Background()
	cfg := testConfig()
	cfg.AppsURL = testAppsURL
	publish := func(version, channel string, files map[string]string) error {
		c := cfg
		c.PublishApp, c.PublishVersion, c.PublishChannel, c.PublishCommit = "sim-scan", version, channel, "abc1234"
		var out bytes.Buffer
		return publishApp(ctx, a.svc, c, buildTar(t, files), &out)
	}
	scanSIMs := map[string]string{
		"index.html":      `<html><head><script type="module" crossorigin src="./assets/index.js"></script></head><body></body></html>`,
		"app.json":        `{"slug":"sim-scan","profile":"device","actions":["asset.sim.read","asset.sim.write"]}`,
		"assets/index.js": "console.log(1)",
	}
	if err := publish("2027.11.04-aaa", "preview", scanSIMs); err != nil {
		t.Fatal(err)
	}
	// Without an apps origin (development), it says no address serves the build.
	dev := cfg
	dev.AppsURL, dev.PublishApp, dev.PublishVersion = "", "sim-scan", "2027.11.04-aaa"
	var said bytes.Buffer
	if err := publishApp(ctx, a.svc, dev, buildTar(t, scanSIMs), &said); err != nil || !strings.Contains(said.String(), "served nowhere until API_APPS_URL is set") {
		t.Errorf("publish without an apps origin = %q, %v", said.String(), err)
	}
	// More actions than the code declares, and a link from the root, are refused.
	greedy := map[string]string{"index.html": "<head></head>", "app.json": `{"slug":"sim-scan","profile":"device","actions":["identity.user.write"]}`}
	if err := publish("2027.11.05-bad", "", greedy); err == nil {
		t.Error("a build asking for more than its spec was published")
	}
	rooted := map[string]string{"index.html": `<head><link rel="icon" href="/favicon.svg"></head>`, "app.json": `{"slug":"sim-scan","profile":"device"}`}
	if err := publish("2027.11.05-root", "", rooted); err == nil {
		t.Error("a build linking the root was published")
	}

	get := func(host, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", path, nil)
		req.Host = host
		rec := httptest.NewRecorder()
		a.handler.ServeHTTP(rec, req)
		return rec
	}
	page := get("apps.example.com", "/sim-scan/review")
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `src="/files/sim-scan/2027.11.04-aaa/assets/index.js"`) ||
		!strings.Contains(page.Body.String(), `<meta name="app-api" content="https://work.example.com/api/v1">`) {
		t.Fatalf("a page = %d %s", page.Code, page.Body)
	}
	if csp := page.Header().Get("Content-Security-Policy"); csp != appsPolicies("https://work.example.com")[launcher.ProfileDevice].CSP ||
		page.Header().Get("Permissions-Policy") == "" {
		t.Errorf("a page's policy %v", page.Header())
	}
	if rec := get("apps.example.com", "/files/sim-scan/2027.11.04-aaa/assets/index.js"); rec.Code != http.StatusOK || rec.Body.String() != "console.log(1)" {
		t.Errorf("a file = %d %s", rec.Code, rec.Body)
	}
	// Preview and a version by name; no API, no app the code does not publish.
	if rec := get("apps.example.com", "/sim-scan/~preview/"); rec.Code != http.StatusOK {
		t.Errorf("Preview = %d", rec.Code)
	}
	// No redirect off the origin by an encoded slash or backslash in a slug.
	for _, path := range []string{"/%2Fevil.com", "/%5Cevil.com", "/%2F%2Fevil.com/x"} {
		if rec := get("apps.example.com", path); rec.Code != http.StatusNotFound || rec.Header().Get("Location") != "" {
			t.Errorf("apps origin %s = %d to %q", path, rec.Code, rec.Header().Get("Location"))
		}
	}
	if rec := get("apps.example.com", "/sim-scan"); rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/sim-scan/" {
		t.Errorf("an app's address without its slash = %d %q", rec.Code, rec.Header().Get("Location"))
	}
	for _, path := range []string{"/api/v1/launcher", "/api/v1/users/me", "/health", "/health/", "/ready/", "/workwear/", "/sim-scan/~beta/"} {
		if rec := get("apps.example.com", path); rec.Code != http.StatusNotFound {
			t.Errorf("apps origin %s = %d %s", path, rec.Code, rec.Body)
		}
	}
	// The staff origin answers no app's page, but sends its old address on.
	rec := get("work.example.com", "/apps/sim-scan/review?x=1")
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != testAppsURL+"/sim-scan/review?x=1" {
		t.Errorf("the old address = %d %s", rec.Code, rec.Header().Get("Location"))
	}
	for _, path := range []string{"/apps/workwear/", "/apps/nothing/", "/apps/crew/"} {
		if rec := get("work.example.com", path); rec.Code != http.StatusNotFound {
			t.Errorf("staff origin %s = %d", path, rec.Code)
		}
	}
}

// deadlineWriter records the write deadline a handler sets through
// http.NewResponseController.
type deadlineWriter struct {
	*httptest.ResponseRecorder
	deadline *time.Time
}

func (w deadlineWriter) SetWriteDeadline(t time.Time) error {
	*w.deadline = t
	return nil
}

// A file on the apps origin lifts the server's write deadline, reaching the
// connection through every writer the middleware wraps; a page keeps it.
func TestAppsOriginFilesHaveNoWriteDeadline(t *testing.T) {
	a := appsTestAPI(t)
	for path, lifted := range map[string]bool{"/files/sim-scan/2027.11.04-aaa/x.js": true, "/sim-scan/": false} {
		set := time.Unix(1, 0)
		req := httptest.NewRequest("GET", path, nil)
		req.Host = "apps.example.com"
		a.handler.ServeHTTP(deadlineWriter{httptest.NewRecorder(), &set}, req)
		if got := set.IsZero(); got != lifted {
			t.Errorf("%s: deadline lifted = %v, want %v", path, got, lifted)
		}
	}
}
