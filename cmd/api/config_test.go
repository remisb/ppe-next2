package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"
)

func TestConfigValidate(t *testing.T) {
	ok := config{
		DBDSN: "postgres://x", DBMaxConns: 1, AuthKey: strings.Repeat("s", 32), SIMCodesKey: strings.Repeat("ab", 32), SessionMaxAge: 12 * time.Hour,
		SessionKeepMaxAge: 30 * 24 * time.Hour, SessionKeepIdle: 14 * 24 * time.Hour, RecentSignIn: 12 * time.Hour,
		LoginRateLimit: 5, LoginRateInterval: time.Minute, LoginEmailFailures: 10, LoginEmailInterval: 15 * time.Minute,
		AuthEventsRetention: 180 * 24 * time.Hour, AuditRetention: 3653 * 24 * time.Hour, RequestTimeout: time.Second, OrgTimezone: "Europe/Vilnius",
		PublicBaseURL: "http://localhost:5180", ConfirmTTL: time.Hour, SIMCodesKeyID: 1, MFAKey: strings.Repeat("ef", 32), MFAKeyID: 1,
	}
	if err := ok.validate(); err != nil {
		t.Fatalf("valid config: %v", err)
	}
	// The published apps' origin (A15-2), another port included.
	for _, apps := range []string{"https://apps.example.com", "http://localhost:5192", "https://apps.example.com:8443/"} {
		withApps := ok
		withApps.AppsURL = strings.TrimRight(apps, "/")
		if err := withApps.validate(); err != nil {
			t.Errorf("API_APPS_URL %s: %v", apps, err)
		}
	}
	// The server needs API_MFA_KEY (A12-5b); the reset command does not.
	noMFA := ok
	noMFA.MFAKey = ""
	if err := noMFA.validate(); err == nil || !strings.Contains(err.Error(), "API_MFA_KEY") {
		t.Errorf("without API_MFA_KEY: %v", err)
	}
	if err := (config{DBDSN: "postgres://x", DBMaxConns: 1, ResetSecondFactor: "ann@example.com"}).validate(); err != nil {
		t.Errorf("-reset-second-factor: %v", err)
	}
	if _, err := loadConfig([]string{"-rewrap", "mfa", "-reset-second-factor", "ann@example.com"}); err == nil {
		t.Error("-rewrap with -reset-second-factor should fail")
	}
	for _, other := range []string{"-seed-admin", "-upkeep", "-worker", "-prune-apps", "-commit", "-failed"} {
		if _, err := loadConfig([]string{"-reset-second-factor", "ann@example.com", other}); err == nil || !strings.Contains(err.Error(), "runs alone") {
			t.Errorf("-reset-second-factor with %s: %v", other, err)
		}
	}
	// A key change: the new key current as key 2, the old one only opening as key 1.
	changing := ok
	changing.SIMCodesKey, changing.SIMCodesKeyID, changing.SIMCodesPreviousKeys = strings.Repeat("cd", 32), 2, "1:"+strings.Repeat("ab", 32)
	if err := changing.validate(); err != nil {
		t.Fatalf("a key change: %v", err)
	}
	// A deployment from before API_AUTH_KEY keeps API_JWT_SECRET in its place
	// (A12-4c), or both.
	legacy := ok
	legacy.AuthKey, legacy.JWTSecret = "", strings.Repeat("j", 32)
	if err := legacy.validate(); err != nil {
		t.Fatalf("with API_JWT_SECRET alone: %v", err)
	}
	both := legacy
	both.AuthKey = strings.Repeat("a", 64)
	if err := both.validate(); err != nil {
		t.Fatalf("with both: %v", err)
	}
	for name, mutate := range map[string]func(*config){
		"no dsn":                         func(c *config) { c.DBDSN = "" },
		"neither auth key nor secret":    func(c *config) { c.AuthKey = "" },
		"short secret":                   func(c *config) { c.JWTSecret = "short" },
		"no SIM codes key":               func(c *config) { c.SIMCodesKey = "" },
		"SIM codes key not hex":          func(c *config) { c.SIMCodesKey = strings.Repeat("s", 64) },
		"SIM codes key is the secret":    func(c *config) { c.SIMCodesKey, c.JWTSecret = strings.Repeat("ab", 32), strings.Repeat("ab", 32) },
		"SIM codes key is the auth key":  func(c *config) { c.AuthKey = c.SIMCodesKey },
		"short auth key":                 func(c *config) { c.AuthKey = "short" },
		"auth key is the secret":         func(c *config) { c.JWTSecret = c.AuthKey },
		"session under 15m":              func(c *config) { c.SessionMaxAge = 5 * time.Minute },
		"session too long":               func(c *config) { c.SessionMaxAge = 31 * 24 * time.Hour },
		"kept shorter than not":          func(c *config) { c.SessionKeepMaxAge = 6 * time.Hour },
		"kept too long":                  func(c *config) { c.SessionKeepMaxAge = 91 * 24 * time.Hour },
		"idle longer than kept":          func(c *config) { c.SessionKeepIdle = 31 * 24 * time.Hour },
		"idle under 15m":                 func(c *config) { c.SessionKeepIdle = time.Minute },
		"recent sign-in too short":       func(c *config) { c.RecentSignIn = time.Minute },
		"no rate":                        func(c *config) { c.LoginRateLimit = 0 },
		"no email limit":                 func(c *config) { c.LoginEmailFailures = 0 },
		"email interval too long":        func(c *config) { c.LoginEmailInterval = 25 * time.Hour },
		"auth events kept too short":     func(c *config) { c.AuthEventsRetention = 7 * 24 * time.Hour },
		"auth events kept too long":      func(c *config) { c.AuthEventsRetention = 4 * 365 * 24 * time.Hour },
		"metrics on the API's address":   func(c *config) { c.Addr, c.MetricsAddr = ":8090", ":8090" },
		"audit kept under a year":        func(c *config) { c.AuditRetention = 300 * 24 * time.Hour },
		"bad timezone":                   func(c *config) { c.OrgTimezone = "Mars/Olympus" },
		"relative url":                   func(c *config) { c.PublicBaseURL = "/confirm" },
		"apps url with a path":           func(c *config) { c.AppsURL = "https://apps.example.com/apps" },
		"apps url not a url":             func(c *config) { c.AppsURL = "apps.example.com" },
		"apps url the web app's origin":  func(c *config) { c.AppsURL = "http://localhost:5180" },
		"apps url with the default port": func(c *config) { c.AppsURL = "https://apps.example.com:443" },
		"apps url in capitals":           func(c *config) { c.AppsURL = "https://Apps.Example.com" },
		"apps url's scheme in capitals":  func(c *config) { c.AppsURL = "HTTPS://apps.example.com" },
		"apps url with an empty port":    func(c *config) { c.AppsURL = "https://apps.example.com:" },
		"apps url with a padded port":    func(c *config) { c.AppsURL = "https://apps.example.com:0443" },
		"tsa not a url":                  func(c *config) { c.AuditTSAURL = "timestamp.digicert.com" },
		"zero ttl":                       func(c *config) { c.ConfirmTTL = 0 },
		"worker without concurrency":     func(c *config) { c.Worker, c.WorkerJobTimeout, c.WorkerMaxPages = true, time.Minute, 50 },
		"job timeout too short": func(c *config) {
			c.Worker, c.WorkerConcurrency, c.WorkerJobTimeout, c.WorkerMaxPages = true, 1, time.Second, 50
		},
		"too many pages": func(c *config) {
			c.Worker, c.WorkerConcurrency, c.WorkerJobTimeout, c.WorkerMaxPages = true, 1, time.Minute, 1000
		},
		"failed without reindex":      func(c *config) { c.VaultReindexFailed = true },
		"apps dir missing":            func(c *config) { c.AppsDir = "/no/such/folder" },
		"version without publish-app": func(c *config) { c.PublishVersion = "2026.11.04-abc" },
		"no SIM codes key id":         func(c *config) { c.SIMCodesKeyID = 0 },
		"SIM codes key id too big":    func(c *config) { c.SIMCodesKeyID = 40000 },
		"previous keys not id:key":    func(c *config) { c.SIMCodesPreviousKeys = strings.Repeat("cd", 32) },
		"previous key not hex":        func(c *config) { c.SIMCodesPreviousKeys = "2:" + strings.Repeat("s", 64) },
		"previous key id twice": func(c *config) {
			c.SIMCodesPreviousKeys = "2:" + strings.Repeat("cd", 32) + ",2:" + strings.Repeat("ef", 32)
		},
		"previous key's id is current": func(c *config) { c.SIMCodesPreviousKeys = "1:" + strings.Repeat("cd", 32) },
		"previous key is the current":  func(c *config) { c.SIMCodesPreviousKeys = "2:" + strings.Repeat("ab", 32) },
	} {
		c := ok
		mutate(&c)
		if c.validate() == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	seed := config{DBDSN: "postgres://x", DBMaxConns: 1, SeedAdmin: true}
	if seed.validate() == nil {
		t.Error("seed without email/password should fail")
	}
	seed.SeedUserEmail, seed.SeedUserPassword = "a@example.com", "password123"
	if err := seed.validate(); err != nil {
		t.Errorf("seed mode needs no JWT secret: %v", err)
	}
	demo := config{DBDSN: "postgres://x", DBMaxConns: 1, SeedDemo: true}
	if demo.validate() == nil {
		t.Error("seed-demo without API_SEED_USER_EMAIL should fail")
	}
	demo.SeedUserEmail = "a@example.com"
	if err := demo.validate(); err != nil {
		t.Errorf("seed-demo needs no JWT secret or password: %v", err)
	}
	// -reseal-sim-codes needs the database and the keys, nothing of the server.
	reseal := config{DBDSN: "postgres://x", DBMaxConns: 1, ResealSIMCodes: true, SIMCodesKey: strings.Repeat("cd", 32), SIMCodesKeyID: 2, SIMCodesPreviousKeys: "1:" + strings.Repeat("ab", 32)}
	if err := reseal.validate(); err != nil {
		t.Errorf("-reseal-sim-codes: %v", err)
	}
	reseal.SIMCodesKey = ""
	if reseal.validate() == nil {
		t.Error("-reseal-sim-codes without API_SIM_CODES_KEY should fail")
	}
	// -rewrap <purpose> needs that purpose's key, even an optional one.
	for purpose, c := range map[string]config{
		"personnel": {PersonnelKey: strings.Repeat("01", 32), PersonnelKeyID: 2, PersonnelPreviousKeys: "1:" + strings.Repeat("02", 32), PersonnelIndexKey: strings.Repeat("03", 32), PersonnelRetentionMonths: 36, PersonnelScanDays: 3},
		"vault":     {VaultKey: strings.Repeat("04", 32), VaultKeyID: 2},
		"secrets":   {SecretsKey: strings.Repeat("05", 32), SecretsKeyID: 2},
		"mfa":       {MFAKey: strings.Repeat("06", 32), MFAKeyID: 2, MFAPreviousKeys: "1:" + strings.Repeat("07", 32)},
	} {
		c.DBDSN, c.DBMaxConns, c.Rewrap = "postgres://x", 1, purpose
		if err := c.validate(); err != nil {
			t.Errorf("-rewrap %s: %v", purpose, err)
		}
		if err := (config{DBDSN: "postgres://x", DBMaxConns: 1, Rewrap: purpose}).validate(); err == nil {
			t.Errorf("-rewrap %s without its key should fail", purpose)
		}
	}
	upkeepElsewhere := ok
	upkeepElsewhere.UpkeepIn = "cron"
	if err := upkeepElsewhere.validate(); err == nil || !strings.Contains(err.Error(), "API_UPKEEP") {
		t.Errorf("API_UPKEEP=cron: %v", err)
	}
	if err := (config{DBDSN: "postgres://x", DBMaxConns: 1, Rewrap: "everything"}).validate(); err == nil {
		t.Error("-rewrap of an unknown purpose should fail")
	}
	if c, err := loadConfig([]string{"-reseal-sim-codes"}); err != nil || c.Rewrap != "sim_codes" {
		t.Errorf("-reseal-sim-codes = %q, %v; want -rewrap sim_codes", c.Rewrap, err)
	}
	for _, args := range [][]string{
		{"-reseal-sim-codes", "-rewrap", "vault"},
		{"-rewrap", "vault", "-publish-app", "sim-scan"},
		{"-rewrap", "personnel", "-upkeep"},
	} {
		if _, err := loadConfig(args); err == nil {
			t.Errorf("%v: -rewrap with another command should fail", args)
		}
	}
	// -rewrap personnel checks the index key too, before it would fail later.
	noIndex := config{DBDSN: "postgres://x", DBMaxConns: 1, Rewrap: "personnel", PersonnelKey: strings.Repeat("01", 32), PersonnelKeyID: 1,
		PersonnelRetentionMonths: 36, PersonnelScanDays: 3}
	if noIndex.validate() == nil {
		t.Error("-rewrap personnel without API_PERSONNEL_INDEX_KEY should fail")
	}
	verify := config{DBDSN: "postgres://x", DBMaxConns: 1, VerifyAudit: true}
	if err := verify.validate(); err != nil {
		t.Errorf("-verify-audit needs only the database: %v", err)
	}
	if err := (config{DBDSN: "postgres://x", DBMaxConns: 1, Upkeep: true}).validate(); err != nil {
		t.Errorf("-upkeep needs only the database: %v", err)
	}
	imp := config{DBDSN: "postgres://x", DBMaxConns: 1, ImportSIMs: "sims.csv", ImportCommit: true}
	if imp.validate() == nil {
		t.Error("-import-sims without API_SEED_USER_EMAIL should fail")
	}
	imp.SeedUserEmail = "a@example.com"
	if err := imp.validate(); err != nil {
		t.Errorf("-import-sims needs only the database and the email: %v", err)
	}
	if (config{DBDSN: "postgres://x", DBMaxConns: 1, ImportCommit: true, SeedUserEmail: "a@example.com"}).validate() == nil {
		t.Error("-commit without -import-sims should fail")
	}
	if err := (config{DBDSN: "postgres://x", DBMaxConns: 1, VaultBackfill: true, ImportCommit: true}).validate(); err != nil {
		t.Errorf("-vault-backfill -commit needs only the database: %v", err)
	}
	if (config{DBMaxConns: 1, VerifyAudit: true}).validate() == nil {
		t.Error("-verify-audit without API_DB_DSN should fail")
	}
	pub := config{DBDSN: "postgres://x", DBMaxConns: 1, PublishApp: "sim-scan"}
	if pub.validate() == nil {
		t.Error("-publish-app without API_APPS_DIR and -version should fail")
	}
	pub.AppsDir, pub.PublishVersion = t.TempDir(), "2026.11.04-abc"
	if err := pub.validate(); err != nil {
		t.Errorf("-publish-app needs only the database, the folder and the version: %v", err)
	}
	prune := config{DBDSN: "postgres://x", DBMaxConns: 1, PruneApps: true}
	if prune.validate() == nil {
		t.Error("-prune-apps without API_APPS_DIR should fail")
	}
	prune.AppsDir = t.TempDir()
	if err := prune.validate(); err != nil {
		t.Errorf("-prune-apps needs only the database and the folder: %v", err)
	}
	withDir := ok
	withDir.AppsDir = t.TempDir()
	if err := withDir.validate(); err != nil {
		t.Errorf("an existing apps folder: %v", err)
	}
	// The container healthcheck runs with the API's environment, but needs none of it.
	if err := (config{Healthcheck: true}).validate(); err != nil {
		t.Errorf("-healthcheck needs no database or secret: %v", err)
	}
	worker := ok
	worker.Worker, worker.WorkerConcurrency, worker.WorkerJobTimeout, worker.WorkerMaxPages = true, 2, 5*time.Minute, 50
	if err := worker.validate(); err != nil {
		t.Errorf("a worker: %v", err)
	}
	if err := (config{HealthcheckWorker: true}).validate(); err != nil {
		t.Errorf("-healthcheck-worker needs nothing: %v", err)
	}
	if c, err := loadConfig([]string{"-healthcheck", "-addr", ":9000"}); err != nil || !c.Healthcheck || c.Addr != ":9000" {
		t.Errorf("-healthcheck flag = %+v, %v", c.Healthcheck, err)
	}
}

// TestLoadConfigDefaults loads the real defaults, so a setting added to the
// struct but not read in loadConfig fails here rather than at startup.
func TestLoadConfigDefaults(t *testing.T) {
	for _, k := range []string{"API_PUBLIC_BASE_URL", "API_CONFIRM_TTL", "API_ORG_TIMEZONE", "API_SESSION_MAX_AGE", "API_SESSION_KEEP_MAX_AGE", "API_SESSION_KEEP_IDLE", "API_RECENT_SIGN_IN", "API_TRUSTED_PROXIES", "API_LOGIN_EMAIL_FAILURES", "API_LOGIN_EMAIL_INTERVAL", "API_AUTH_EVENTS_RETENTION", "API_METRICS_ADDR", "API_AUDIT_RETENTION", "API_APPS_DIR", "API_WORKER_CONCURRENCY", "API_WORKER_JOB_TIMEOUT", "API_WORKER_MAX_PAGES", "API_UPKEEP"} {
		t.Setenv(k, "")
	}
	t.Setenv("API_DB_DSN", "postgres://x")
	t.Setenv("API_AUTH_KEY", strings.Repeat("s", 32))
	t.Setenv("API_JWT_SECRET", "")
	t.Setenv("API_SIM_CODES_KEY", strings.Repeat("ab", 32))
	t.Setenv("API_MFA_KEY", strings.Repeat("cd", 32))
	c, err := loadConfig(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.validate(); err != nil {
		t.Fatalf("defaults do not validate: %v", err)
	}
	if c.PublicBaseURL != "http://localhost:5180" || c.ConfirmTTL != 7*24*time.Hour || c.OrgTimezone != "Europe/Vilnius" ||
		c.SessionMaxAge != 12*time.Hour || c.LoginEmailFailures != 10 || c.LoginEmailInterval != 15*time.Minute ||
		c.SessionKeepMaxAge != 30*24*time.Hour || c.SessionKeepIdle != 14*24*time.Hour || c.RecentSignIn != 12*time.Hour ||
		c.AuthEventsRetention != 180*24*time.Hour || c.MetricsAddr != "" || c.AuditRetention != 3653*24*time.Hour || c.AuditTSAURL != "" || c.AppsDir != "" {
		t.Errorf("defaults = %+v", c)
	}
	if c.UpkeepIn != "api" {
		t.Errorf("API_UPKEEP default = %q, want api", c.UpkeepIn)
	}
	if c.WorkerConcurrency != 1 || c.WorkerJobTimeout != 5*time.Minute || c.WorkerMaxPages != 50 || c.Worker || c.VaultReindex {
		t.Errorf("worker defaults = %d %s %d", c.WorkerConcurrency, c.WorkerJobTimeout, c.WorkerMaxPages)
	}
	if len(c.TrustedProxies) != 0 {
		t.Errorf("trusted proxies default = %v, want none", c.TrustedProxies)
	}
	t.Setenv("API_TRUSTED_PROXIES", "127.0.0.1, ::1")
	if c, err = loadConfig(nil); err != nil || len(c.TrustedProxies) != 2 {
		t.Errorf("trusted proxies = %v, %v", c.TrustedProxies, err)
	}
	t.Setenv("API_TRUSTED_PROXIES", "caddy")
	if _, err = loadConfig(nil); err == nil {
		t.Error("a host name in API_TRUSTED_PROXIES should fail")
	}
	t.Setenv("API_TRUSTED_PROXIES", "")
	t.Setenv("API_PUBLIC_BASE_URL", "https://work.example.com/")
	t.Setenv("API_ORG_TIMEZONE", "Europe/Riga")
	c, _ = loadConfig(nil)
	if c.PublicBaseURL != "https://work.example.com" || c.OrgTimezone != "Europe/Riga" {
		t.Errorf("overrides = %q %q", c.PublicBaseURL, c.OrgTimezone)
	}
}

// Without API_AUTH_KEY the email-hash key is exactly the one derived from
// API_JWT_SECRET before it existed, so a deployment from before it keeps its
// key (its one use since A12-4c); with it, it is its own. Since A12-4b it is identity's email index too: a migrated log
// keeps naming emails as before.
func TestEmailKey(t *testing.T) {
	cfg := config{JWTSecret: testSecret}
	legacy := emailKey(cfg)
	if got := hex.EncodeToString(legacy); got != hmacHex(testSecret, "ppe-next2 sign-in emails v1") {
		t.Errorf("legacy email key %s", got)
	}
	cfg.AuthKey = strings.Repeat("k", 64)
	if own := emailKey(cfg); bytes.Equal(own, legacy) || hex.EncodeToString(own) != hmacHex(cfg.AuthKey, "ppe-next2 sign-in emails v2") {
		t.Errorf("with API_AUTH_KEY the key must be its own: %x", own)
	}
}

func hmacHex(secret, label string) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(label))
	return hex.EncodeToString(h.Sum(nil))
}
