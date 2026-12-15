package main

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"

	foundationfiles "github.com/remisb/foundation/files"
	"github.com/remisb/foundation/httpx"
	"github.com/remisb/foundation/identity"
	"github.com/remisb/foundation/kit"
	"github.com/remisb/foundation/kit/apperr"
	"github.com/remisb/foundation/launcher"
	"github.com/remisb/foundation/launcher/launcherhttp"
	"github.com/remisb/foundation/launcher/launcherpg"

	"github.com/remisb/ppe-next2/internal/domain/role"
	"github.com/remisb/ppe-next2/internal/domain/user"
)

// App Launcher is the foundation's launcher module (A15-3c): its tiles in
// schema launcher (launcherpg, migration 0083), its routes (launcherhttp)
// on this API under /api/v1, and published apps' builds in the files store,
// served on their own origin (API_APPS_URL, appsOrigin). This file is this
// site's part: the languages, groups and pictures, and the tiles the code
// declares.

// launcherConfig is this site's: English, Lithuanian and Russian, the
// launcher's four groups (Workwear & PPE, Company Assets, People & Crew,
// Administration), the pictures @ppe/launcher draws (app-icons.ts;
// TestWebClientListsTheIcons) and the apps origin.
func launcherConfig(appsURL string) launcher.Config {
	return launcher.Config{
		Languages: []string{"en", "lt", "ru"},
		Groups:    []string{"workwear", "assets", "people", "admin"},
		Icons: []string{
			"shirt", "order", "orders", "employees", "dashboard", "sim", "equipment", "scan", "crew", "admin", "help",
			"box", "flask", "pen", "check", "chart", "calendar", "truck", "wrench",
		},
		AppsURL: appsURL,
	}
}

// launcherAppsURL is where a published app's tile opens: the apps origin
// (API_APPS_URL), or without one (development) /apps/ on this site, where
// the staff app's Vite server proxies each app's dev server.
func launcherAppsURL(cfg config) string {
	if cfg.AppsURL != "" {
		return cfg.AppsURL
	}
	return strings.TrimSuffix(cfg.PublicBaseURL, "/") + "/apps"
}

// launcherTiles declares this site's tiles (launcherSpecs) in the registry.
type launcherTiles struct{}

// Name is "ppe-launcher".
func (launcherTiles) Name() string { return "ppe-launcher" }

// Register adds launcherSpecs.
func (launcherTiles) Register(r *kit.Registry) { r.Apps(launcherSpecs...) }

// launcherRegistry is the registry the launcher reads: PPE's actions (the
// audiences name them), schema launcher's migrations and this site's tiles.
// The launcher's own actions are PPE's catalogue's (launcher.app.admin,
// launcher.app.preview), so launcher.Module is not added: in PPE Admin does
// not imply Preview (Testers hold it).
func launcherRegistry() (*kit.Registry, error) {
	return role.Registry(launcherpg.Module{}, launcherTiles{})
}

// tileNames is a tile's name in English, Lithuanian and Russian.
func tileNames(en, lt, ru string) map[string]string {
	return map[string]string{"en": en, "lt": lt, "ru": ru}
}

// actions are permissions as the registry's actions.
func actions(ps ...role.Permission) []kit.Action {
	out := make([]kit.Action, len(ps))
	for i, p := range ps {
		out[i] = kit.Action(p)
	}
	return out
}

// administration opens a screen of Administration (the web's
// ADMINISTRATION_PERMISSIONS in @ppe/app-shell, the same list in the same
// order; TestAdministrationIsTheWebsList).
var administration = []role.Permission{
	role.UsersManage, role.RolesManage, role.SettingsManage, role.MailTemplatesManage, role.DocumentTemplatesManage, role.SuppliersManage, role.CompaniesManage, role.BackupsRead,
	role.AuditRead, role.SecurityRead, role.SystemRead, role.UsageRead, role.AppsManage, role.TopologyRead,
}

// launcherSpecs are the tiles every installation starts with. EnsureDefaults
// inserts the ones missing by slug and brings one no administrator has
// changed in line with its entry here; one Manage apps changed stays as it
// is. A published app's Actions are what its token may use at most (A15-2):
// what its screens call, as its user holds them; its build's app.json names
// the same (TestPublishedAppsDeclareTheirActions).
var launcherSpecs = []kit.AppSpec{
	{Slug: "workwear", Kind: launcher.KindApp, Group: "workwear", Icon: "shirt", Color: "#1c2060", Href: "/", Tier: launcher.TierHere, Stage: launcher.StageLive,
		Names: tileNames("Workwear & Equipment", "Darbo drabužiai ir įranga", "Спецодежда и снаряжение")},
	{Slug: "dashboard", Kind: launcher.KindShortcut, Parent: "workwear", Group: "workwear", Icon: "dashboard", Color: "#23703f", Href: "/", Tier: launcher.TierHere, Stage: launcher.StageLive,
		Names: tileNames("Dashboard", "Suvestinė", "Сводка"),
		AnyOf: actions(role.DashboardOverview, role.DashboardManager, role.DashboardEmployee)},
	{Slug: "create-order", Kind: launcher.KindShortcut, Parent: "workwear", Group: "workwear", Icon: "order", Color: "#3341a8", Href: "/orders/new", Tier: launcher.TierHere, Stage: launcher.StageLive,
		Names: tileNames("Create Order", "Kurti užsakymą", "Создать заказ")},
	{Slug: "orders", Kind: launcher.KindShortcut, Parent: "workwear", Group: "workwear", Icon: "orders", Color: "#2a5fb4", Href: "/orders", Tier: launcher.TierHere, Stage: launcher.StageLive,
		Names: tileNames("Orders", "Užsakymai", "Заказы")},
	{Slug: "employees", Kind: launcher.KindShortcut, Parent: "workwear", Group: "workwear", Icon: "employees", Color: "#5b4bb3", Href: "/employees", Tier: launcher.TierHere, Stage: launcher.StageLive,
		Names: tileNames("Employees", "Darbuotojai", "Сотрудники")},
	{Slug: "help", Kind: launcher.KindShortcut, Parent: "workwear", Group: "workwear", Icon: "help", Color: "#5b6475", Href: "/help", Tier: launcher.TierHere, Stage: launcher.StageLive,
		Names: tileNames("Help", "Pagalba", "Справка")},
	{Slug: "sim-cards", Kind: launcher.KindShortcut, Parent: "workwear", Group: "assets", Icon: "sim", Color: "#0e7068", Href: "/assets/sim-cards", Tier: launcher.TierHere, Stage: launcher.StageLive,
		Names: tileNames("SIM Cards", "SIM kortelės", "SIM-карты"), AnyOf: actions(role.SIMCardsRead)},
	{Slug: "equipment", Kind: launcher.KindShortcut, Parent: "workwear", Group: "assets", Icon: "equipment", Color: "#7a4e14", Href: "/assets/equipment", Tier: launcher.TierHere, Stage: launcher.StageLive,
		Names: tileNames("Equipment", "Įranga", "Оборудование"), AnyOf: actions(role.EquipmentRead)},
	// Scan, find, show and set a card's PIN and PUK.
	{Slug: "sim-scan", Kind: launcher.KindApp, Group: "assets", Icon: "scan", Color: "#0f5f8a", Tier: launcher.TierPublished, Stage: launcher.StagePilot,
		Names: tileNames("Scan SIMs", "Skenuoti SIM", "Сканировать SIM"), AnyOf: actions(role.SIMCardsManage),
		Actions: actions(role.SIMCardsRead, role.SIMCardsManage)},
	// Who plans crews: administrators and managers, by their dashboards.
	{Slug: "crew", Kind: launcher.KindApp, Group: "people", Icon: "crew", Color: "#9a4f0a", Href: "https://crew.167.71.68.195.sslip.io/", Tier: launcher.TierLinked, Stage: launcher.StagePilot,
		Names: tileNames("PPE Crew", "PPE Crew", "PPE Crew"), AnyOf: actions(role.DashboardOverview, role.DashboardManager)},
	{Slug: "admin", Kind: launcher.KindApp, Group: "admin", Icon: "admin", Color: "#3b4256", Href: "/admin/", Tier: launcher.TierHere, Stage: launcher.StageLive,
		Names: tileNames("Administration", "Administravimas", "Администрирование"), AnyOf: actions(administration...)},
	// Identity documents read from passports and ID cards (ADR 0007): Personnel Documents' alone.
	// Read a document, save it to a person (who may be new), their photo and
	// its colour version; the people found show what their user may see.
	{Slug: "docs-import", Kind: launcher.KindApp, Group: "people", Icon: "scan", Color: "#5b3f8c", Tier: launcher.TierPublished, Stage: launcher.StagePOC,
		Names: tileNames("Import Documents", "Dokumentų importas", "Импорт документов"), AnyOf: actions(role.PersonnelDocumentsManage),
		Actions: actions(role.PersonnelDocumentsRead, role.PersonnelDocumentsManage, role.PersonnelPortraitsColorize,
			role.EmployeeProfilesRead, role.EmployeeSizesRead)},
	// Read first, then find the person (docs/apps/docs-scan-plan.md): Import Documents' successor, Personnel Documents' alone.
	// Scan, then find the person and update or merge their records.
	{Slug: "docs-scan", Kind: launcher.KindApp, Group: "people", Icon: "scan", Color: "#2f6f8f", Tier: launcher.TierPublished, Stage: launcher.StagePOC,
		Names: tileNames("Scan Documents", "Dokumentų skenavimas", "Сканирование документов"), AnyOf: actions(role.PersonnelDocumentsManage),
		Actions: actions(role.PersonnelDocumentsRead, role.PersonnelDocumentsManage, role.EmployeesMerge,
			role.EmployeeProfilesRead, role.EmployeeProfilesManage, role.EmployeeSizesRead, role.EmployeeSizesManage)},
	// make new-app adds each new published app's tile above this line, in POC (Testers only).
}

// isLauncherApp tells an app the code declares (a tile of kind app) from
// anything else a client sends as X-PPE-App (requestSource).
func isLauncherApp(slug string) bool {
	return slices.ContainsFunc(launcherSpecs, func(s kit.AppSpec) bool { return s.Slug == slug && s.Kind == launcher.KindApp })
}

// newLauncher is App Launcher over repo: who sees a tile and who manages
// them is authz's, its changes go to auditor (the audit trail's
// audit.Auditor) at clock's time, feedback's senders are named by users,
// and published apps' files are in store (nil: publishing is off).
func newLauncher(repo launcher.Repository, authz kit.Authorizer, auditor kit.Auditor, users *user.Service, store foundationfiles.Store, appsURL string, clock kit.Clock) (*launcher.Service, error) {
	reg, err := launcherRegistry()
	if err != nil {
		return nil, err
	}
	return launcher.NewService(launcher.Deps{
		Repo: repo, Registry: reg, Authorizer: authz, Auditor: auditor, Clock: clock,
		Names: launcherUserNames(users), Store: store,
	}, launcherConfig(appsURL))
}

// launcherUserNames names feedback's senders by their accounts; a removed
// account has no name.
func launcherUserNames(users *user.Service) func(context.Context, []uuid.UUID) (map[uuid.UUID]string, error) {
	return func(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
		out := make(map[uuid.UUID]string, len(ids))
		for _, id := range ids {
			u, err := users.Get(ctx, id)
			if errors.Is(err, user.ErrNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
			out[id] = u.Name
		}
		return out, nil
	}
}

// launcherApps is identity's Apps (A15-2): the launcher's AppFor, a
// published app whose tile its user sees, at <API_APPS_URL>/<slug>/, with
// the actions its spec declares. svc is set once the launcher is built
// (it needs the users service, which needs identity), before the server
// starts.
type launcherApps struct {
	svc *launcher.Service
}

var _ identity.Apps = (*launcherApps)(nil)

// errNoApp: no published app the user may open by that slug.
var errNoApp = apperr.New(apperr.NotFound, "apps.not_found", "no such app")

// AppFor is slug's address and actions for p, errNoApp when p may not open it.
func (a *launcherApps) AppFor(ctx context.Context, p kit.Principal, slug string) (string, []kit.Action, error) {
	if a.svc == nil {
		return "", nil, errNoApp
	}
	addr, acts, err := a.svc.AppFor(ctx, p, slug)
	if apperr.Is(err, apperr.NotFound) {
		return "", nil, errNoApp
	}
	return addr, acts, err
}

// registerLauncherRoutes mounts launcherhttp's routes under /api/v1, each
// by its policy on this API's router, so this API's gate (the sign-in, the
// CSRF header, the permission) runs first and TestRoutePolicy pins them:
// an action is a permission (rt.restricted), Apps a route for published
// apps' tokens (rt.forApps), none any signed-in user (rt.authenticated).
// Their errors are problem+json (httpx), a 500's error on the error list.
func registerLauncherRoutes(rt *router, svc *launcher.Service, authz kit.Authorizer) {
	hx := httpx.NewRouter(authz)
	launcherhttp.Register(hx, svc, launcherhttp.Options{})
	stripped := http.StripPrefix("/api/v1", hx)
	h := func(w http.ResponseWriter, r *http.Request) {
		ctx, obs := httpx.WithObservation(r.Context())
		stripped.ServeHTTP(w, r.WithContext(ctx))
		if err := obs.Err(); err != nil {
			failed(r, err)
		}
	}
	for _, route := range hx.Routes() {
		method, path, _ := strings.Cut(route.Pattern, " ")
		pattern := method + " /api/v1" + path
		switch p := route.Policy; {
		case p.Public:
			panic("launcherhttp registered a public route: " + route.Pattern)
		case p.Action != "":
			rt.restricted(pattern, h, role.Permission(p.Action))
		case p.Apps:
			rt.forApps(pattern, h)
		default:
			rt.authenticated(pattern, h)
		}
	}
}
