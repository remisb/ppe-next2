package main

import (
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/remisb/foundation/kit"
	"github.com/remisb/foundation/launcher"
	"github.com/remisb/foundation/launcher/launcherhttp"
	"github.com/remisb/muxstack/middleware"
)

// The apps origin (API_APPS_URL, A15-3c): published apps' pages and files,
// served by launcherhttp.AppsOrigin from the versions the launcher
// recorded and the files store, each with its profile's policy. Caddy
// proxies the whole site to the API and sets no policy of its own there.
// A page is public: the app signs in itself, by an app token handed over
// by the staff origin's session (apps-routes.go), and its data stay the
// API's, on the staff origin.

// themeScript is the hash of the one inline script every app's index.html
// has, the theme (as the staff origin's policy in deploy/Caddyfile allows
// it; each app's csp.test.ts and TestAppsPoliciesAllowTheTheme keep them
// equal).
const themeScript = "'sha256-AKRvWbdPuFGkTUGtgLGUciQLScPr+u526xsQQFr2xgU='"

// appsPolicies are the foundation's policies (launcherhttp.DefaultPolicies:
// the app's own files, the API's origin to call and load pictures from, no
// framing) with the theme script allowed by its hash.
func appsPolicies(apiOrigin string) map[string]launcherhttp.Policy {
	out := launcherhttp.DefaultPolicies(apiOrigin)
	for profile, p := range out {
		p.CSP = strings.Replace(p.CSP, "script-src 'self'", "script-src 'self' "+themeScript, 1)
		out[profile] = p
	}
	return out
}

// hostOf is the host[:port] of an address; "" for none.
func hostOf(addr string) string {
	u, err := url.Parse(addr)
	if err != nil {
		return ""
	}
	return u.Host
}

// originOf is the scheme and host of an address; "" for none.
func originOf(addr string) string {
	u, err := url.Parse(addr)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// appsOrigin serves a request for the apps origin's host with apps (a
// published app's address, or its files; anything else 404), and any
// other with next. It sits inside Recoverer and observe, before CORS and
// the sign-in: a page is public and needs neither. A page has the request
// timeout; a file (a reader's WebAssembly, many megabytes) has none, nor the
// server's write deadline: Caddy streams it from here, so a phone on a slow
// link would otherwise be cut off mid-file (the staff origin's files are
// Caddy's own).
func appsOrigin(appsURL string, apps http.Handler, timeout time.Duration) middleware.Middleware {
	host := hostOf(appsURL)
	pages := middleware.Timeout(timeout)(apps)
	return func(next http.Handler) http.Handler {
		if host == "" {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.EqualFold(r.Host, host) {
				next.ServeHTTP(w, r)
				return
			}
			if strings.HasPrefix(r.URL.Path, "/files/") {
				stateFrom(r.Context()).set(func(st *requestState) { st.route = "APPS /files/" })
				if err := http.NewResponseController(w).SetWriteDeadline(time.Time{}); err != nil {
					slog.WarnContext(r.Context(), "a published app's file keeps the server's write deadline", slog.Any("error", err))
				}
				apps.ServeHTTP(w, r)
				return
			}
			stateFrom(r.Context()).set(func(st *requestState) { st.route = "APPS /{slug}/" })
			// Only a published app's own address: launcherhttp redirects
			// /{slug} to /{slug}/ from the decoded path, so /%2Fevil.com would
			// answer Location //evil.com/ (an open redirect on the company's
			// domain).
			first, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
			if !isPublishedApp(first) {
				http.NotFound(w, r)
				return
			}
			pages.ServeHTTP(w, r)
		})
	}
}

// newAppsOrigin is the apps origin's handler over svc, its pages naming the
// API at PublicBaseURL.
func newAppsOrigin(cfg config, svc launcherhttp.AppsService) http.Handler {
	api := strings.TrimSuffix(cfg.PublicBaseURL, "/") + "/api/v1"
	return launcherhttp.AppsOrigin(svc, launcherhttp.AppsOptions{API: api, Policies: appsPolicies(originOf(api))})
}

// isPublishedApp tells a published app the code declares.
func isPublishedApp(slug string) bool {
	return slices.ContainsFunc(launcherSpecs, func(s kit.AppSpec) bool {
		return s.Slug == slug && s.Kind == launcher.KindApp && s.Tier == launcher.TierPublished
	})
}

// registerPublishedAppRedirect sends an address of a published app on the
// staff origin (/apps/<slug>/…, before A15-3c: a bookmark, the installed
// app's start) to the same on the apps origin. 302, not 301: a browser
// keeps a 301 for good, and a rollback serves the apps here again. Caddy
// sends the staff origin's /apps/* but App Launcher's own files here.
func registerPublishedAppRedirect(rt *router, appsURL string) {
	rt.public("GET /apps/{slug}/{rest...}", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slug := r.PathValue("slug")
		if appsURL == "" || !isPublishedApp(slug) {
			http.NotFound(w, r)
			return
		}
		target := strings.TrimSuffix(appsURL, "/") + strings.TrimPrefix(r.URL.EscapedPath(), "/apps")
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, target, http.StatusFound)
	}))
}
