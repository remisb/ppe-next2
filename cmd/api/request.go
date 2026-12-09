package main

import (
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/remisb/muxstack/middleware"

	"github.com/remisb/foundation/kit"
	"github.com/remisb/foundation/launcher"

	"github.com/remisb/ppe-next2/internal/audit"
)

// maxUserAgent bounds the User-Agent identity stores with a sign-in and its
// security events, which the client controls.
const maxUserAgent = 400

// appHeader names the app a request comes from; @ppe/api-client sends it.
const appHeader = "X-PPE-App"

// appVersionHeader names the build of a published app (on the apps origin) that sent the request.
const appVersionHeader = "X-PPE-App-Version"

// requestContext gives every request an ID, returned as X-Request-ID, and puts
// the audit.Request on its context: that ID, the sign-in its session cookie
// holds, and where it comes from. audit.Insert records them with every
// change the request makes; the domain services never read them. The user,
// address and browser are there for the security log (internal/security).
//
// The ID is always made here: one sent by the client could be chosen to
// collide with another request's.
//
// isApp tells a registered app's slug (App Launcher's registry) from anything
// else a client might send as X-PPE-App.
func requestContext(rs *resolver, isApp func(slug string) bool) middleware.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			req := audit.Request{
				ID: uuid.NewString(), Source: requestSource(r, isApp),
				IP: middleware.ClientAddr(r), UserAgent: r.UserAgent(),
			}
			// A published app's build, when the header is a version's name.
			if v := r.Header.Get(appVersionHeader); req.Source != audit.SourceAPI && launcher.ValidVersion(v) {
				req.AppVersion = v
			}
			// The foundation's modules read the same, as kit.Request: identity
			// records it with every sign-in and security event (A12-4b).
			ua := req.UserAgent
			if len(ua) > maxUserAgent {
				ua = ua[:maxUserAgent] // the client's header, cut as PPE's own sessions cut it
			}
			r = r.WithContext(kit.WithRequest(r.Context(), kit.Request{
				ID: req.ID, IP: req.IP, UserAgent: ua, App: string(req.Source),
			}))
			// The sign-in, by its session cookie, resolved once
			// for the whole request (authn.go). One that does not resolve
			// names no sign-in; the router refuses its request before it
			// could change anything.
			a, err := rs.resolve(r)
			if err == nil {
				req.SessionID, req.UserID = a.SessionID, a.UserID
			}
			// An app token names its app itself (A15-2): the header it may also
			// send is the client's word. Its build's version counts when the
			// header names no app or the token's own.
			if err == nil && a.byApp() {
				req.Source, req.AppVersion = audit.Source(a.app.App), ""
				if h, v := r.Header.Get(appHeader), r.Header.Get(appVersionHeader); (h == "" || h == a.app.App) && launcher.ValidVersion(v) {
					req.AppVersion = v
				}
				if k, ok := kit.RequestFrom(r.Context()); ok {
					k.App = a.app.App
					r = r.WithContext(kit.WithRequest(r.Context(), k))
				}
			}
			w.Header().Set("X-Request-ID", req.ID)
			ctx := withAuthn(audit.WithRequest(r.Context(), req), authnResult{a: a, err: err})
			if rs.access != nil {
				ctx = withAuthorizer(ctx, rs.access)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// requestSource is where a request comes from: a public confirmation link,
// an app by its slug (appHeader: the staff app, Administration, App Launcher
// or an app registered in App Launcher), or any other API client.
func requestSource(r *http.Request, isApp func(slug string) bool) audit.Source {
	if strings.HasPrefix(r.URL.Path, "/api/v1/confirmations/") {
		return audit.SourcePublicLink
	}
	switch app := r.Header.Get(appHeader); {
	case app == "workwear":
		return audit.SourceWorkwear
	case app == "admin":
		return audit.SourceAdmin
	case app == "launcher" || (app != "" && isApp(app)):
		return audit.Source(app)
	}
	return audit.SourceAPI
}
