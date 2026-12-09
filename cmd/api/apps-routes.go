package main

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/remisb/applauncher/launcher"
	"github.com/remisb/muxstack/middleware"

	"github.com/remisb/foundation/identity"
	"github.com/remisb/foundation/kit"
	"github.com/remisb/foundation/kit/apperr"
)

// Published apps on their own origin (D-13, A15-2): API_APPS_URL. An app
// there holds no session cookie. It sends its user's browser to
// /api/v1/apps/authorize, where their session (this origin's cookie) hands
// it a one-time code in the address's fragment, which it exchanges, with
// its PKCE verifier, for an app token (/api/v1/apps/token): identity's,
// an hour at most, ending with the session, capped to the app's
// publishedAppActions. It sends the token as Authorization: Bearer from the
// apps origin alone (authn.go), and refreshes or revokes it here. Until
// A15-3 serves the apps there, nothing sends one.

// errNoApp: no published app the user may open by that slug.
var errNoApp = apperr.New(apperr.NotFound, "apps.not_found", "no such app")

// appTiles is what launcherApps reads of App Launcher: every tile.
type appTiles interface {
	List(ctx context.Context) ([]launcher.App, error)
}

// launcherApps is identity's Apps until the foundation's launcher replaces
// applauncher (A15-3): a published app (publishedAppActions) whose tile
// its user sees in App Launcher (applauncher's Visible: audience, stage,
// not retired), at <API_APPS_URL>/<slug>/, with its declared actions.
// tiles is set once App Launcher is built, before the server starts.
type launcherApps struct {
	appsURL string
	access  requestAccess
	tiles   appTiles
}

var _ identity.Apps = (*launcherApps)(nil)

// AppFor is slug's address and actions for p, errNoApp when p may not open it.
func (a *launcherApps) AppFor(ctx context.Context, p kit.Principal, slug string) (string, []kit.Action, error) {
	perms, ok := publishedAppActions[slug]
	if !ok || a.appsURL == "" || a.tiles == nil {
		return "", nil, errNoApp
	}
	held, err := a.access.Held(ctx, p)
	if err != nil {
		return "", nil, err
	}
	all, err := a.tiles.List(ctx)
	if err != nil {
		return "", nil, err
	}
	can := func(key string) bool { return slices.Contains(held, kit.Action(key)) }
	if !slices.ContainsFunc(launcher.Visible(all, can, launcherConfig.Preview), func(t launcher.App) bool {
		return t.Slug == slug && t.Kind == launcher.KindApp
	}) {
		return "", nil, errNoApp
	}
	actions := make([]kit.Action, len(perms))
	for i, perm := range perms {
		actions[i] = kit.Action(perm)
	}
	return a.appsURL + "/" + slug + "/", actions, nil
}

// appsCORS lets the apps origin call the API: its requests carry an app
// token, never a cookie (no credentials allowed), so CORS answers only that
// origin, and passes every other request on untouched, the API's own
// origin's included (muxstack's CORS would refuse an origin it does not
// list, which a same-origin POST sends). Empty origin: nothing to do.
func appsCORS(origin string) middleware.Middleware {
	return func(next http.Handler) http.Handler {
		if origin == "" {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Origin") != origin {
				next.ServeHTTP(w, r)
				return
			}
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Add("Vary", "Origin")
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE")
				h.Set("Access-Control-Allow-Headers", strings.Join([]string{"Authorization", "Content-Type", appHeader, appVersionHeader}, ", "))
				h.Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// exceptFrom is mw for every request but those from origin, which appsCORS
// has answered: API_ALLOWED_ORIGINS' CORS would refuse an origin it does not
// list. Empty origin: mw for all.
func exceptFrom(origin string, mw middleware.Middleware) middleware.Middleware {
	return func(next http.Handler) http.Handler {
		wrapped := mw(next)
		if origin == "" {
			return wrapped
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Origin") == origin {
				next.ServeHTTP(w, r)
				return
			}
			wrapped.ServeHTTP(w, r)
		})
	}
}

// appHandoff is what the app routes ask of identity (*identity.Service).
type appHandoff interface {
	AuthorizeApp(ctx context.Context, p kit.Principal, slug, challenge, state, returnTo string) (string, error)
	ExchangeAppCode(ctx context.Context, slug, code, verifier string) (identity.AppSignedIn, error)
	RefreshAppToken(ctx context.Context, p kit.Principal) (identity.AppSignedIn, error)
	RevokeAppToken(ctx context.Context, p kit.Principal) error
	AppUser(ctx context.Context, p kit.Principal) (identity.User, error)
	AppActions(ctx context.Context, p kit.Principal) []kit.Action
}

type appsHandler struct {
	ids appHandoff
	// signIn is where authorize sends someone not signed in: App Launcher,
	// which asks them to, and whose tile opens the app again.
	signIn string
}

// registerAppsRoutes adds the published apps' sign-in (A15-2).
func registerAppsRoutes(rt *router, ids appHandoff, cfg config) {
	h := &appsHandler{ids: ids, signIn: cfg.PublicBaseURL + "/apps/"}
	// Code exchanges per client: a few per app opened, twenty a minute as
	// the foundation's (identityhttp's AppTokensPerMinute).
	exchanges := middleware.RateLimiter(middleware.RateLimitConfig{
		RequestsPerInterval: 20, Interval: time.Minute, KeyFunc: middleware.ClientAddr,
	})
	rt.public("GET /api/v1/apps/authorize", http.HandlerFunc(h.authorize))
	rt.public("POST /api/v1/apps/token", exchanges(http.HandlerFunc(h.exchange)))
	rt.forApps("GET /api/v1/apps/me", h.me)
	rt.forApps("POST /api/v1/apps/token/refresh", h.refresh)
	rt.forApps("DELETE /api/v1/apps/token", h.revoke)
}

// authorize hands the signed-in session's app a one-time code: a 303 to the
// app's address with the code and state in its fragment. Not signed in by
// the session cookie, it is a 303 to App Launcher.
func (h *appsHandler) authorize(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	a, ok := authnFrom(r.Context())
	if !ok || a.byApp() {
		http.Redirect(w, r, h.signIn, http.StatusSeeOther)
		return
	}
	q := r.URL.Query()
	to, err := h.ids.AuthorizeApp(r.Context(), a.principal(), q.Get("app"), q.Get("challenge"), q.Get("state"), q.Get("return"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	// The code is in the fragment; no referrer carries this address on.
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(w, r, to, http.StatusSeeOther)
}

// appTokenResponse is an app token as the app receives it (identityhttp's
// AppTokenJSON, which the foundation's createAppClient reads).
type appTokenResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	App       string    `json:"app"`
}

func writeAppToken(w http.ResponseWriter, r *http.Request, in identity.AppSignedIn, err error) {
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, appTokenResponse{Token: in.Token, ExpiresAt: in.ExpiresAt.UTC(), App: in.App})
}

type appCodeRequest struct {
	App      string `json:"app"`
	Code     string `json:"code"`
	Verifier string `json:"verifier"`
}

// exchange is the app's code and verifier for its token.
func (h *appsHandler) exchange(w http.ResponseWriter, r *http.Request) {
	var in appCodeRequest
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	out, err := h.ids.ExchangeAppCode(r.Context(), in.App, in.Code, in.Verifier)
	writeAppToken(w, r, out, err)
}

func (h *appsHandler) refresh(w http.ResponseWriter, r *http.Request) {
	out, err := h.ids.RefreshAppToken(r.Context(), principalOf(r))
	writeAppToken(w, r, out, err)
}

func (h *appsHandler) revoke(w http.ResponseWriter, r *http.Request) {
	if err := h.ids.RevokeAppToken(r.Context(), principalOf(r)); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// appMeResponse is who an app acts for and what it may offer them
// (identityhttp's AppMeJSON, as createAppClient's me() reads it).
type appMeResponse struct {
	User    appUser      `json:"user"`
	App     string       `json:"app"`
	Actions []kit.Action `json:"actions"`
}

type appUser struct {
	ID     uuid.UUID `json:"id"`
	Email  string    `json:"email"`
	Name   string    `json:"name"`
	Locale string    `json:"locale"`
}

func (h *appsHandler) me(w http.ResponseWriter, r *http.Request) {
	p := principalOf(r)
	u, err := h.ids.AppUser(r.Context(), p)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, appMeResponse{
		User: appUser{ID: u.ID, Email: u.Email, Name: u.Name, Locale: u.Locale},
		App:  p.App, Actions: h.ids.AppActions(r.Context(), p),
	})
}
