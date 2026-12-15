// Command api serves the PPE-next2 HTTP API.
package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/remisb/muxstack/middleware"

	accessmod "github.com/remisb/foundation/access"
	foundationfiles "github.com/remisb/foundation/files"
	"github.com/remisb/foundation/identity"
	"github.com/remisb/foundation/identity/identitypg"
	"github.com/remisb/foundation/jobs"
	"github.com/remisb/foundation/kit"
	"github.com/remisb/foundation/launcher"
	"github.com/remisb/foundation/launcher/launcherpg"
	"github.com/remisb/foundation/links"
	"github.com/remisb/foundation/links/linkspg"
	"github.com/remisb/ppe-next2/internal/aiusage"
	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/competence/qualification"
	"github.com/remisb/ppe-next2/internal/competence/topology"
	"github.com/remisb/ppe-next2/internal/db"
	"github.com/remisb/ppe-next2/internal/domain/asset"
	"github.com/remisb/ppe-next2/internal/domain/backup"
	"github.com/remisb/ppe-next2/internal/domain/catalogue"
	"github.com/remisb/ppe-next2/internal/domain/company"
	"github.com/remisb/ppe-next2/internal/domain/dashboard"
	"github.com/remisb/ppe-next2/internal/domain/employee"
	"github.com/remisb/ppe-next2/internal/domain/employeephoto"
	"github.com/remisb/ppe-next2/internal/domain/itemset"
	"github.com/remisb/ppe-next2/internal/domain/mailtemplate"
	"github.com/remisb/ppe-next2/internal/domain/order"
	"github.com/remisb/ppe-next2/internal/domain/role"
	"github.com/remisb/ppe-next2/internal/domain/settings"
	"github.com/remisb/ppe-next2/internal/domain/share"
	"github.com/remisb/ppe-next2/internal/domain/supplier"
	"github.com/remisb/ppe-next2/internal/domain/user"
	"github.com/remisb/ppe-next2/internal/files"
	"github.com/remisb/ppe-next2/internal/monitor"
	"github.com/remisb/ppe-next2/internal/outbox"
	"github.com/remisb/ppe-next2/internal/personnel/colour"
	"github.com/remisb/ppe-next2/internal/personnel/document"
	"github.com/remisb/ppe-next2/internal/personnel/scan"
	"github.com/remisb/ppe-next2/internal/platform/identitykeys"
	"github.com/remisb/ppe-next2/internal/platform/ppeidentity"
	"github.com/remisb/ppe-next2/internal/sealbox"
	"github.com/remisb/ppe-next2/internal/security"
	"github.com/remisb/ppe-next2/internal/system"
	"github.com/remisb/ppe-next2/internal/tsa"
	"github.com/remisb/ppe-next2/internal/usage"
	vaultdoc "github.com/remisb/ppe-next2/internal/vault/document"
	vaulttemplate "github.com/remisb/ppe-next2/internal/vault/template"
)

func main() {
	logger := slog.New(requestIDHandler{slog.NewJSONHandler(os.Stdout, nil)})
	slog.SetDefault(logger)
	if err := run(context.Background(), os.Args[1:], logger); err != nil {
		logger.Error("api stopped", slog.Any("error", err))
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, logger *slog.Logger) error {
	cfg, err := loadConfig(args)
	if err != nil {
		return err
	}
	if err := cfg.validate(); err != nil {
		return err
	}

	if cfg.Healthcheck {
		return probeReady(ctx, cfg.Addr, os.Stdout)
	}
	if cfg.HealthcheckWorker {
		return probeWorker(os.Stdout)
	}

	ctx, stop := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := openDB(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()

	loc, err := cfg.location()
	if err != nil {
		return err
	}
	if cfg.AuthKey == "" {
		logger.Warn("no API_AUTH_KEY: the sign-in email hash uses a key derived from API_JWT_SECRET (docs/monitoring.md)")
	}
	// Roles live in the foundation's access module (A12-2a).
	acc, err := role.NewAccess(pool, cfg.RecentSignIn, kit.SystemClock(), authorization())
	if err != nil {
		return err
	}
	roles := role.NewService(role.NewAccessRepository(acc, time.Now))
	// Users sign in through the foundation's identity module (A12-4b).
	sec := security.NewService(security.NewPostgresStore(pool), securityConfig(cfg), security.WithLocation(loc))
	grants := role.NewGrants(acc, time.Now)
	// Published apps on their own origin get app tokens (A15-2): their
	// one-time codes kept in schema links, the apps App Launcher's
	// (launcherApps, whose launcher is set below).
	var (
		idLinks  identity.Links = ppeidentity.NoLinks{}
		idApps   identity.Apps
		appsPort = &launcherApps{}
		appCodes *links.Service
	)
	if cfg.AppsURL != "" {
		appCodes = links.NewService(linkspg.New(pool), kit.SystemClock())
		idLinks, idApps = ppeidentity.AppCodeLinks{Links: appCodes}, appsPort
	}
	ids, err := newIdentity(identitypg.New(pool), idLinks, idApps, acc, grants, sec.EmailHash, cfg, loc, kit.SystemClock())
	if err != nil {
		return err
	}
	store, err := files.Open(cfg.FilesTarget, cfg.FilesAccessKey, cfg.FilesSecretKey)
	if err != nil {
		return err
	}
	if store == nil {
		logger.Warn("no file storage (API_FILES_TARGET): signed copies and employee photos cannot be uploaded")
	} else {
		logger.Info("file storage", slog.String("target", store.String()))
	}
	// The server always has the key (validate); a command that never touches
	// PIN or PUK (-publish-app, -seed-admin…) runs without one.
	var codes asset.Sealer
	if cfg.SIMCodesKey != "" {
		keys, err := simCodesKeyring(cfg)
		if err != nil {
			return err
		}
		codes = keys
	}
	// Published apps' builds go to the same files store, under launcher/,
	// through the foundation's files (its "not stored" is the launcher's).
	appFiles, err := foundationfiles.Open(cfg.FilesTarget, cfg.FilesAccessKey, cfg.FilesSecretKey)
	if err != nil {
		return err
	}
	svc := newServices(
		loc, cfg.ConfirmTTL, cfg.AuditRetention,
		ids, sec, roles, acc,
		user.NewService(user.NewPostgresRepository(pool, grants, ids), user.WithRoles(roles), user.WithGuardRole(role.AdminID)),
		employee.NewPostgresRepository(pool),
		employeephoto.NewPostgresRepository(pool),
		catalogue.NewPostgresRepository(pool),
		supplier.NewPostgresRepository(pool),
		company.NewPostgresRepository(pool),
		itemset.NewPostgresRepository(pool),
		order.NewPostgresRepository(pool),
		asset.NewPostgresRepository(pool),
		store, codes,
		dashboard.NewPostgresRepository(pool),
		settings.NewPostgresRepository(pool),
		mailtemplate.NewPostgresRepository(pool),
		backup.NewPostgresRepository(pool),
		audit.NewPostgresStore(pool),
		system.NewPostgresStore(pool),
		usage.NewPostgresStore(pool),
		pool,
	)
	svc.ready = dbReadiness{pool: pool, want: db.Migrations()}
	if svc.launcher, err = newLauncher(launcherpg.New(pool), acc, audit.Auditor{}, svc.users, appFiles, launcherAppsURL(cfg), kit.SystemClock()); err != nil {
		return fmt.Errorf("app launcher: %w", err)
	}
	appsPort.svc = svc.launcher
	svc.appCodes = appCodes
	personnel, err := personnelKeys(cfg)
	if err != nil {
		return err
	}
	if personnel.Master == nil {
		logger.Info("personnel files are off: API_PERSONNEL_KEY and API_PERSONNEL_INDEX_KEY are not set")
	}
	// AI usage and Settings → AI (ADR 0007): the OpenAI key sealed under API_SECRETS_KEY, when it is set.
	secrets, err := secretsKeyring(cfg)
	if err != nil {
		return err
	}
	var sealer aiusage.Sealer
	if secrets != nil {
		sealer = secrets
	}
	aiStore := aiusage.NewPostgresStore(pool)
	aiSettings := aiusage.NewSettingsService(aiStore, sealer)
	aiLedger := aiusage.NewService(aiStore, aiusage.WithLocation(loc))
	openAI := colour.NewOpenAI()
	if cfg.OpenAIBaseURL != "" {
		openAI.Base = cfg.OpenAIBaseURL
	}
	svc.ai = &aiHandler{settings: aiSettings, ledger: aiLedger, report: aiStore, checker: openAI, colour: colour.NewService(aiSettings, aiLedger, openAI)}
	svc.documents = document.NewService(document.NewPostgresRepository(pool), personnel, store, document.WithLocation(loc),
		document.WithPeople(peopleOf(svc)))
	svc.personnelRetentionMonths = cfg.PersonnelRetentionMonths
	svc.aiUsage = aiStore
	svc.scans = scan.NewService(scan.NewPostgresRepository(pool), personnel, store, scan.WithDays(cfg.PersonnelScanDays),
		scan.WithLocation(loc))
	vaultKeys, err := vaultKeyring(cfg)
	if err != nil {
		return err
	}
	svc.docTemplates = vaulttemplate.NewService(vaulttemplate.NewPostgresRepository(pool), vaulttemplate.WithFiles(store))
	svc.vault = newVault(svc, vaultdoc.NewPostgresRepository(pool), store, vaultKeys, loc)
	svc.shares = share.NewService(share.NewPostgresRepository(pool))
	svc.outbox = outbox.NewQueue(pool)
	svc.topology = newTopology(pool)
	svc.qualifications = newQualifications(pool, svc.topology)
	// The built-in roles, put back should the roles have been emptied, and
	// Administrator's permissions kept the code's.
	if err := role.EnsureBuiltins(ctx, acc); err != nil {
		return fmt.Errorf("built-in roles: %w", err)
	}
	// App Launcher's tiles as the code declares them, put back should the
	// launcher have been emptied (an administrator's edits are kept).
	if err := svc.launcher.EnsureDefaults(ctx); err != nil {
		return fmt.Errorf("app launcher defaults: %w", err)
	}
	// The qualifications topology's version 1 (migration 0092), put back
	// should the versions have been emptied (TRUNCATE users CASCADE).
	if err := svc.topology.EnsureSeeded(ctx); err != nil {
		return fmt.Errorf("qualifications topology: %w", err)
	}
	if cfg.AuditTSAURL != "" {
		// Anchor the seals outside the database (ADR 0003): an option applied
		// to the Audit log's service once it is built.
		audit.WithTimestamps(tsa.New(cfg.AuditTSAURL))(svc.audit)
	}

	if cfg.PublishApp != "" {
		return publishApp(ctx, svc, cfg, os.Stdin, os.Stdout)
	}
	if cfg.PruneApps {
		return pruneApps(ctx, svc, os.Stdout)
	}
	if cfg.Rewrap != "" {
		return rewrapKeys(ctx, cfg, pool, svc.assets, os.Stdout)
	}
	if cfg.ResetSecondFactor != "" {
		return resetSecondFactor(ctx, svc.users, cfg.ResetSecondFactor, os.Stdout)
	}
	if cfg.SeedAdmin {
		return seedAdmin(ctx, svc.users, cfg, logger)
	}
	if cfg.SeedDemo {
		return seedDemo(ctx, pool, svc.users, cfg, loc, logger)
	}
	if cfg.VerifyAudit {
		return verifyAudit(ctx, svc.audit, os.Stdout)
	}
	if cfg.ImportSIMs != "" {
		return importSIMs(ctx, svc, cfg, os.Stdout)
	}
	if cfg.VaultBackfill {
		err := vaultBackfill(ctx, pool, store, cfg.ImportCommit, os.Stdout)
		return errors.Join(err, archiveBackfill(ctx, svc, cfg.ImportCommit, os.Stdout))
	}
	if cfg.VaultReindex {
		return vaultReindex(ctx, svc, cfg.VaultReindexFailed, os.Stdout)
	}
	if cfg.Worker {
		return runWorker(ctx, svc, cfg, logger)
	}
	if cfg.Upkeep {
		var run JobRun
		ran := false
		// Another process may be running it (the API's start-up run): wait
		// for it, up to two minutes.
		for try := 0; !ran && try < 60; try++ {
			if try > 0 {
				time.Sleep(2 * time.Second)
			}
			if ran, err = jobs.Leader(ctx, pool, upkeepLock, func(ctx context.Context) { run = upkeep(ctx, svc, logger, "manual") }); err != nil {
				return err
			}
		}
		if !ran {
			return errors.New("the upkeep has been running in another process for over two minutes; try again when it has finished")
		}
		if run.Failed {
			return errors.New("the upkeep failed in part; the lines above say why")
		}
		logger.Info("upkeep done", slog.Int("days_sealed", run.DaysSealed), slog.Int("days_stamped", run.DaysStamped), slog.Int64("security_events_deleted", run.AuthEventsDeleted),
			slog.Int64("error_events_deleted", run.ErrorEventsDeleted), slog.Int64("audit_events_deleted", run.AuditEventsDeleted))
		return nil
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           routes(cfg, svc, kit.SystemClock(), logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      cfg.RequestTimeout + 5*time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// Bind before logging so "listening" is only reported once the port is ours.
	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	logger.Info("listening", slog.String("addr", ln.Addr().String()), slog.String("commit", buildCommit()))
	errc := make(chan error, 2)
	go func() { errc <- srv.Serve(ln) }()
	var metricsSrv *http.Server
	if cfg.MetricsAddr != "" {
		// Its own listener, which Caddy never proxies: the metrics are for the host only.
		metricsSrv = &http.Server{Addr: cfg.MetricsAddr, Handler: svc.metrics.Handler(), ReadHeaderTimeout: 5 * time.Second}
		mln, err := net.Listen("tcp", cfg.MetricsAddr)
		if err != nil {
			return err
		}
		logger.Info("metrics listening", slog.String("addr", mln.Addr().String()))
		go func() { errc <- metricsSrv.Serve(mln) }()
	}
	if cfg.UpkeepIn != "worker" {
		go runJobs(ctx, svc, logger, "api")
	}

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if metricsSrv != nil {
		_ = metricsSrv.Shutdown(shutdownCtx)
	}
	return srv.Shutdown(shutdownCtx)
}

// services are the domain services the API exposes.
type services struct {
	// identity keeps users' sign-ins, passwords and the security log
	// (A12-4b, identity.go).
	identity *identity.Service
	// access is the foundation's access (A12-2b): every request's
	// permissions (authn.go) and every access question (the Authorizer).
	access    *accessmod.Service
	security  *security.Service
	roles     *role.Service
	users     *user.Service
	employees *employee.Service
	photos    *employeephoto.Service
	catalogue *catalogue.Service
	suppliers *supplier.Service
	companies *company.Service
	itemSets  *itemset.Service
	orders    *order.Service
	assets    *asset.Service
	// documents are Personnel files' identity documents (ADR 0007); run sets
	// them, as their keys are optional.
	documents *document.Service
	// personnelRetentionMonths is API_PERSONNEL_RETENTION_MONTHS, for the upkeep.
	personnelRetentionMonths int
	// aiUsage forgets a shredded person in the AI usage ledger (the vault's
	// identity documents' shredding).
	aiUsage vaultdoc.EmployeeForgetter
	// scans are Import Documents' kept scans (ADR 0007 amendment); run sets them.
	scans *scan.Service
	// vault is the Document Vault's documents (ADR 0008); run sets it.
	vault *vaultdoc.Service
	// docTemplates are the Document Vault's document templates; run sets them
	// (templates are the mail templates).
	docTemplates *vaulttemplate.Service
	// topology is the qualifications topology and qualifications people's
	// qualifications chosen from it (ADR 0011); run sets them.
	topology       *topology.Service
	qualifications *qualification.Service
	// shares are shared links (WARE-51); run sets them.
	shares *share.Service
	// outbox is the queue of jobs the worker runs (ADR 0008 decision 9): System's Worker card, the upkeep's purge.
	outbox *outbox.Queue
	// ai is Settings → AI, AI Usage and Make Colour Photo (ADR 0007); run sets it.
	ai        *aiHandler
	dashboard *dashboard.Service
	settings  *settings.Service
	templates *mailtemplate.Service
	// launcher is App Launcher (the foundation's, A15-3c); run sets it.
	launcher *launcher.Service
	// appCodes are published apps' one-time codes (A15-2), purged by the
	// upkeep; nil without API_APPS_URL.
	appCodes *links.Service
	backups  *backup.Service
	audit    *audit.Service
	// system is the error list and the database's status; window and
	// metrics are the API's own request figures (internal/monitor).
	system  *system.Service
	window  *monitor.Window
	metrics *monitor.Metrics
	// pool is the database pool, for System's figures; nil in tests.
	pool    *pgxpool.Pool
	started time.Time
	usage   *usage.Service
	// ready answers GET /ready; run sets it, tests stub it.
	ready readiness
}

// newServices builds every service from its repository and wires the
// cross-domain adapters in checkers.go.
func newServices(loc *time.Location, confirmTTL, auditRetention time.Duration, ids *identity.Service, sec *security.Service, roles *role.Service, acc *accessmod.Service, users *user.Service, employees employee.Repository, photos employeephoto.Repository, items catalogue.Repository, suppliers supplier.Repository, companies company.Repository, sets itemset.Repository, orders order.Repository, assets asset.Repository, store files.Store, codes asset.Sealer, board dashboard.Repository, prefs settings.Repository, templates mailtemplate.Repository, backups backup.Repository, trail audit.Store, sys system.Store, use usage.Store, pool *pgxpool.Pool) services {
	metrics := monitor.NewMetrics(pool)
	s := services{
		identity:  ids,
		access:    acc,
		security:  sec,
		roles:     roles,
		users:     users,
		assets:    asset.NewService(assets, asset.WithLocation(loc), asset.WithSealer(codes), asset.WithAuthorizer(acc)),
		suppliers: supplier.NewService(suppliers),
		companies: company.NewService(companies),
		dashboard: dashboard.NewService(board, dashboard.WithLocation(loc)),
		settings:  settings.NewService(prefs),
		templates: mailtemplate.NewService(templates),
		backups:   backup.NewService(backups, backup.WithLocation(loc)),
		audit:     audit.NewService(trail, audit.WithLocation(loc), audit.WithRetention(auditRetention)),
		system:    system.NewService(sys, system.WithRecorded(func(k system.Kind) { metrics.ErrorRecorded(string(k)) })),
		window:    newWindow(),
		metrics:   metrics,
		pool:      pool,
		started:   time.Now().UTC(),
		usage:     usage.NewService(use, usage.WithLocation(loc)),
	}
	asset.WithMailer(assetMailer{templates: s.templates, settings: s.settings, companies: s.companies, users: s.users})(s.assets)
	s.employees = employee.NewService(employees, employee.WithHoldings(s.assets), employee.WithCompanies(employeeCompanies{s.companies}), employee.WithAuthorizer(acc))
	s.photos = employeephoto.NewService(photos, employeephoto.WithFiles(store))
	s.catalogue = catalogue.NewService(items, catalogue.WithSuppliers(catalogueSuppliers{s.suppliers}), catalogue.WithAuthorizer(acc))
	s.itemSets = itemset.NewService(sets, catalogueChecker{s.catalogue})
	s.orders = order.NewService(orders, order.Readers{
		Employees: orderEmployees{s.employees},
		Catalogue: orderCatalogue{s.catalogue},
		ItemSets:  orderItemSets{s.itemSets},
	}, order.WithLocation(loc), order.WithConfirmTTL(confirmTTL))
	return s
}

// buildRouter is the single composition point: every route is mounted here.
func buildRouter(cfg config, svc services, clock kit.Clock) *router {
	rt := newRouter()
	rt.public("GET /health", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}))
	rt.public("GET /ready", readyHandler(svc.ready))
	registerAuthRoutes(rt, svc, clock, cfg)
	registerAppsRoutes(rt, svc.identity, cfg)
	sensitive := requireSensitive(clock, cfg.RecentSignIn)
	registerSecurityRoutes(rt, svc, sensitive)
	registerUserRoutes(rt, svc.users, func(ctx context.Context, id uuid.UUID) error {
		return svc.launcher.ForgetUser(ctx, kit.Principal{Kind: kit.PrincipalSystem}, id)
	}, sensitive)
	registerRoleRoutes(rt, svc.roles, sensitive)
	registerEmployeeRoutes(rt, svc.employees)
	registerEmployeePhotoRoutes(rt, svc.photos)
	registerCatalogueRoutes(rt, svc.catalogue)
	registerSupplierRoutes(rt, svc.suppliers)
	registerCompanyRoutes(rt, svc.companies)
	registerItemSetRoutes(rt, svc.itemSets)
	registerOrderRoutes(rt, svc.orders)
	loc, err := cfg.location()
	if err != nil {
		loc = time.UTC // validate refused such a zone before any router is built
	}
	registerConfirmationRoutes(rt, svc.orders, cfg.PublicBaseURL, loc)
	registerShareRoutes(rt, svc.shares, svc.employees, cfg.PublicBaseURL)
	registerAssetRoutes(rt, svc.assets, svc.users)
	registerPersonnelRoutes(rt, svc.documents, sensitive)
	registerPersonnelScanRoutes(rt, svc.scans)
	registerVaultRoutes(rt, svc.vault, sensitive)
	registerDocumentTemplateRoutes(rt, svc.docTemplates, svc.vault)
	registerQualificationRoutes(rt, svc.topology, svc.qualifications)
	registerAIRoutes(rt, svc.ai, sensitive)
	registerDashboardRoutes(rt, svc.dashboard)
	registerSettingsRoutes(rt, svc.settings, cfg.OrgTimezone)
	registerMailTemplateRoutes(rt, svc.templates)
	registerLauncherRoutes(rt, svc.launcher, svc.access)
	registerPublishedAppRedirect(rt, cfg.AppsURL)
	registerBackupRoutes(rt, svc.backups)
	registerAuditRoutes(rt, svc)
	registerSystemRoutes(rt, svc, cfg)
	rt.restricted("GET /api/v1/usage", func(w http.ResponseWriter, r *http.Request) {
		report, err := svc.usage.Report(r.Context())
		if err != nil {
			writeError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, report)
	}, role.UsageRead)
	return rt
}

// routes wraps the router in the global middleware.
func routes(cfg config, svc services, clock kit.Clock, logger *slog.Logger) http.Handler {
	mux := buildRouter(cfg, svc, clock).mux

	global := []middleware.Middleware{
		middleware.Recoverer(logger),
		// Before Logger and the rate limiters, which read the client it resolves.
		middleware.ClientIP(middleware.ClientIPConfig{TrustedProxies: cfg.TrustedProxies}),
		requestContext(&resolver{
			sessions: svc.identity, access: svc.access,
			cookies: sessionCookie{secure: strings.HasPrefix(cfg.PublicBaseURL, "https://")}, timeout: cfg.RequestTimeout,
			apps: svc.identity, appsOrigin: cfg.AppsURL,
		}, isLauncherApp),
		middleware.Logger(logger),
		observe(svc, logger),
		// The apps origin's pages and files (A15-3c), before CORS and the
		// staff origin's timeout.
		appsOrigin(cfg.AppsURL, newAppsOrigin(cfg, svc.launcher), cfg.RequestTimeout),
		appsCORS(cfg.AppsURL),
	}
	if len(cfg.AllowedOrigins) > 0 {
		cors := middleware.DefaultCORSConfig()
		cors.AllowedOrigins = cfg.AllowedOrigins
		cors.AllowedHeaders = append(cors.AllowedHeaders, appHeader, appVersionHeader, csrfHeader)
		global = append(global, exceptFrom(cfg.AppsURL, middleware.CORS(cors)))
	}
	// capturePanics inside Timeout, on the goroutine that runs the handler: Timeout
	// re-raises a panic to Recoverer, but with its own stack and no JSON reference.
	global = append(global, middleware.Timeout(cfg.RequestTimeout), capturePanics(logger))
	return middleware.Chain(mux, global...)
}

// emailKey is the key of the email hash (security.Service.EmailHash), which
// is identity's email index since A12-4b: derived from API_AUTH_KEY, or
// from API_JWT_SECRET without it, as before 2026-11 (the JWT itself went at
// A12-4c; the secret is read for this alone). A new key forgets, once, the per-email failures of
// the last API_LOGIN_EMAIL_INTERVAL and the copied log's email references.
func emailKey(cfg config) []byte {
	if cfg.AuthKey == "" {
		return derive(cfg.JWTSecret, "ppe-next2 sign-in emails v1")
	}
	return derive(cfg.AuthKey, "ppe-next2 sign-in emails v2")
}

// derive is the HMAC-SHA256 of label under secret: a key of its own per label.
func derive(secret, label string) []byte {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(label))
	return h.Sum(nil)
}

// securityConfig is the security log's policy: the retention, and the key
// of the email hash (emailKey).
func securityConfig(cfg config) security.Config {
	return security.Config{Key: emailKey(cfg), Retention: cfg.AuthEventsRetention}
}

func openDB(ctx context.Context, cfg config) (*pgxpool.Pool, error) {
	pcfg, err := pgxpool.ParseConfig(cfg.DBDSN)
	if err != nil {
		return nil, fmt.Errorf("parse API_DB_DSN: %w", err)
	}
	pcfg.MaxConns = int32(cfg.DBMaxConns)
	pool, err := pgxpool.NewWithConfig(ctx, pcfg)
	if err != nil {
		return nil, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("database unreachable: %w", err)
	}
	return pool, nil
}

// seedAdmin creates the first admin, holding the built-in Administrator role
// (run puts the built-ins back first, should the roles have been emptied).
// Running it again once the email exists is a no-op, so it is safe in a
// deploy script.
func seedAdmin(ctx context.Context, users *user.Service, cfg config, logger *slog.Logger) error {
	u, err := users.Bootstrap(ctx, cfg.SeedUserEmail, cfg.SeedUserName, cfg.SeedUserPassword, []uuid.UUID{role.AdminID})
	if errors.Is(err, user.ErrEmailTaken) {
		logger.Info("seed admin already exists", slog.String("email", cfg.SeedUserEmail))
		return nil
	}
	if err != nil {
		return err
	}
	logger.Info("seed admin created", slog.String("id", u.ID.String()), slog.String("email", u.Email))
	return nil
}

// simCodesKeyring seals SIM cards' PIN and PUK under API_SIM_CODES_KEY, as
// key API_SIM_CODES_KEY_ID, and opens those sealed under any of
// API_SIM_CODES_PREVIOUS_KEYS too; validate has checked them.
func simCodesKeyring(cfg config) (*sealbox.Keyring, error) { return cfg.simCodesKey().keyring() }

// rewrapKeys is -rewrap <purpose>: every value the purpose's sealing key
// keeps under a previous key, sealed again under the current one (the
// second half of changing the key, docs/backups.md "Changing a sealing
// key"). It prints what it did per table as JSON and fails, naming the
// previous keys to give, when some did not open.
func rewrapKeys(ctx context.Context, cfg config, pool *pgxpool.Pool, assets *asset.Service, out io.Writer) error {
	type table struct {
		name    string
		rows    sealbox.Rewrapper
		context func(id string) []byte
	}
	var tables []table
	switch cfg.Rewrap {
	case "personnel":
		tables = []table{
			{"vault.person_keys", document.NewPostgresRepository(pool).SubjectKeys(), document.SubjectKeyContext},
			{"personnel.scans", scan.NewPostgresRepository(pool).ScanKeys(), scan.KeyContext},
		}
	case "vault":
		tables = []table{{"vault.document_keys", vaultdoc.NewPostgresRepository(pool).DocumentKeys(), vaultdoc.DocumentKeyContext}}
	case "secrets":
		tables = []table{{"ai_settings", aiusage.NewPostgresStore(pool).SecretKeys(), aiusage.SecretKeyContext}}
	case "mfa":
		for _, col := range identitykeys.TOTPColumns {
			rows, err := identitykeys.TOTPRewrapper(pool, col)
			if err != nil {
				return err
			}
			tables = append(tables, table{"identity.totp." + col, rows, identitykeys.TOTPRewrapContext})
		}
	}
	results := map[string]sealbox.RewrapResult{}
	notOpened := 0
	if cfg.Rewrap == "sim_codes" {
		res, err := assets.ResealSIMCodes(ctx)
		if err != nil {
			return err
		}
		results["asset_sim_codes"], notOpened = res, sum(res.NotOpened)
	} else {
		k, _ := cfg.rewrapKey()
		ring, err := k.keyring()
		if err != nil {
			return err
		}
		if ring == nil {
			return fmt.Errorf("-rewrap %s needs %s", cfg.Rewrap, k.name)
		}
		for _, t := range tables {
			res, err := sealbox.Rewrap(ctx, ring, t.rows, t.context)
			results[t.name] = res
			notOpened += sum(res.NotOpened)
			if err != nil {
				// What was done so far, then why it stopped: a run again
				// picks up where this one ended.
				_ = json.NewEncoder(out).Encode(results)
				return fmt.Errorf("%s: %w", t.name, err)
			}
		}
	}
	if err := json.NewEncoder(out).Encode(results); err != nil {
		return err
	}
	if notOpened > 0 {
		k, _ := cfg.rewrapKey()
		return fmt.Errorf("%d value(s) did not open: give the API their key in %s (by the ids in not_opened) and run it again", notOpened, k.previousName())
	}
	return nil
}

func sum(counts map[int16]int) int {
	n := 0
	for _, c := range counts {
		n += c
	}
	return n
}
