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
		DBDSN: "postgres://x", DBMaxConns: 1, JWTSecret: strings.Repeat("s", 32), SIMCodesKey: strings.Repeat("ab", 32), JWTTTL: 15 * time.Minute, SessionMaxAge: 12 * time.Hour,
		SessionKeepMaxAge: 30 * 24 * time.Hour, SessionKeepIdle: 14 * 24 * time.Hour, RecentSignIn: 12 * time.Hour,
		LoginRateLimit: 5, LoginRateInterval: time.Minute, LoginEmailFailures: 10, LoginEmailInterval: 15 * time.Minute,
		AuthEventsRetention: 180 * 24 * time.Hour, AuditRetention: 3653 * 24 * time.Hour, RequestTimeout: time.Second, OrgTimezone: "Europe/Vilnius",
		PublicBaseURL: "http://localhost:5180", ConfirmTTL: time.Hour, SIMCodesKeyID: 1,
	}
	if err := ok.validate(); err != nil {
		t.Fatalf("valid config: %v", err)
	}
	// A key change: the new key current as key 2, the old one only opening as key 1.
	changing := ok
	changing.SIMCodesKey, changing.SIMCodesKeyID, changing.SIMCodesPreviousKeys = strings.Repeat("cd", 32), 2, "1:"+strings.Repeat("ab", 32)
	if err := changing.validate(); err != nil {
		t.Fatalf("a key change: %v", err)
	}
	withAuthKey := ok
	withAuthKey.AuthKey = strings.Repeat("a", 64)
	if err := withAuthKey.validate(); err != nil {
		t.Fatalf("with API_AUTH_KEY: %v", err)
	}
	for name, mutate := range map[string]func(*config){
		"no dsn":                        func(c *config) { c.DBDSN = "" },
		"short secret":                  func(c *config) { c.JWTSecret = "short" },
		"no SIM codes key":              func(c *config) { c.SIMCodesKey = "" },
		"SIM codes key not hex":         func(c *config) { c.SIMCodesKey = strings.Repeat("s", 64) },
		"SIM codes key is the secret":   func(c *config) { c.SIMCodesKey, c.JWTSecret = strings.Repeat("ab", 32), strings.Repeat("ab", 32) },
		"short auth key":                func(c *config) { c.AuthKey = "short" },
		"auth key is the secret":        func(c *config) { c.AuthKey = c.JWTSecret },
		"auth key is the SIM codes key": func(c *config) { c.AuthKey = c.SIMCodesKey },
		"ttl too long":                  func(c *config) { c.JWTTTL = 48 * time.Hour },
		"session shorter than a token":  func(c *config) { c.SessionMaxAge = 5 * time.Minute },
		"session too long":              func(c *config) { c.SessionMaxAge = 31 * 24 * time.Hour },
		"kept shorter than not":         func(c *config) { c.SessionKeepMaxAge = 6 * time.Hour },
		"kept too long":                 func(c *config) { c.SessionKeepMaxAge = 91 * 24 * time.Hour },
		"idle longer than kept":         func(c *config) { c.SessionKeepIdle = 31 * 24 * time.Hour },
		"idle shorter than a token":     func(c *config) { c.SessionKeepIdle = time.Minute },
		"recent sign-in too short":      func(c *config) { c.RecentSignIn = time.Minute },
		"no rate":                       func(c *config) { c.LoginRateLimit = 0 },
		"no email limit":                func(c *config) { c.LoginEmailFailures = 0 },
		"email interval too long":       func(c *config) { c.LoginEmailInterval = 25 * time.Hour },
		"auth events kept too short":    func(c *config) { c.AuthEventsRetention = 7 * 24 * time.Hour },
		"auth events kept too long":     func(c *config) { c.AuthEventsRetention = 4 * 365 * 24 * time.Hour },
		"metrics on the API's address":  func(c *config) { c.Addr, c.MetricsAddr = ":8090", ":8090" },
		"audit kept under a year":       func(c *config) { c.AuditRetention = 300 * 24 * time.Hour },
		"bad timezone":                  func(c *config) { c.OrgTimezone = "Mars/Olympus" },
		"relative url":                  func(c *config) { c.PublicBaseURL = "/confirm" },
		"tsa not a url":                 func(c *config) { c.AuditTSAURL = "timestamp.digicert.com" },
		"zero ttl":                      func(c *config) { c.ConfirmTTL = 0 },
		"worker without concurrency":    func(c *config) { c.Worker, c.WorkerJobTimeout, c.WorkerMaxPages = true, time.Minute, 50 },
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
	for _, k := range []string{"API_PUBLIC_BASE_URL", "API_CONFIRM_TTL", "API_ORG_TIMEZONE", "API_JWT_TTL", "API_SESSION_MAX_AGE", "API_SESSION_KEEP_MAX_AGE", "API_SESSION_KEEP_IDLE", "API_RECENT_SIGN_IN", "API_TRUSTED_PROXIES", "API_LOGIN_EMAIL_FAILURES", "API_LOGIN_EMAIL_INTERVAL", "API_AUTH_EVENTS_RETENTION", "API_METRICS_ADDR", "API_AUDIT_RETENTION", "API_APPS_DIR", "API_WORKER_CONCURRENCY", "API_WORKER_JOB_TIMEOUT", "API_WORKER_MAX_PAGES", "API_UPKEEP"} {
		t.Setenv(k, "")
	}
	t.Setenv("API_DB_DSN", "postgres://x")
	t.Setenv("API_JWT_SECRET", strings.Repeat("s", 32))
	t.Setenv("API_SIM_CODES_KEY", strings.Repeat("ab", 32))
	c, err := loadConfig(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.validate(); err != nil {
		t.Fatalf("defaults do not validate: %v", err)
	}
	if c.PublicBaseURL != "http://localhost:5180" || c.ConfirmTTL != 7*24*time.Hour || c.OrgTimezone != "Europe/Vilnius" ||
		c.JWTTTL != 15*time.Minute || c.SessionMaxAge != 12*time.Hour || c.LoginEmailFailures != 10 || c.LoginEmailInterval != 15*time.Minute ||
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

// Without API_AUTH_KEY the sign-in keys are exactly those derived from the JWT
// secret before it existed, so deploying it changes nothing; with it they are
// its own, and the old refresh key stays as a previous one so no one is
// signed out.
func TestAuthKeys(t *testing.T) {
	cfg := config{JWTSecret: testSecret}
	legacy := authKeys(cfg)
	if !bytes.Equal(legacy.refresh, sessionKey(testSecret)) || !bytes.Equal(legacy.email, derive(testSecret, "ppe-next2 sign-in emails v1")) || len(legacy.previous) != 0 {
		t.Fatalf("without API_AUTH_KEY: %+v", legacy)
	}
	// The values the API used before API_AUTH_KEY, pinned.
	if got := hex.EncodeToString(legacy.refresh); got != hmacHex(testSecret, "ppe-next2 refresh tokens v1") {
		t.Errorf("legacy refresh key %s", got)
	}
	cfg.AuthKey = strings.Repeat("a", 64)
	own := authKeys(cfg)
	if bytes.Equal(own.refresh, legacy.refresh) || bytes.Equal(own.email, legacy.email) || bytes.Equal(own.refresh, own.email) {
		t.Errorf("with API_AUTH_KEY the keys must be new and apart: %+v", own)
	}
	if len(own.previous) != 1 || !bytes.Equal(own.previous[0], legacy.refresh) {
		t.Errorf("previous refresh keys = %x, want the legacy one", own.previous)
	}
	// API_AUTH_LEGACY_REFRESH=off retires it: only API_AUTH_KEY's refresh
	// key, and the same new keys as before.
	cfg.AuthLegacyRefreshOff = true
	retired := authKeys(cfg)
	if len(retired.previous) != 0 || !bytes.Equal(retired.refresh, own.refresh) || !bytes.Equal(retired.email, own.email) {
		t.Errorf("with the legacy key retired: %+v", retired)
	}
}

// API_AUTH_LEGACY_REFRESH is on unless set off; off needs API_AUTH_KEY;
// any other word is refused.
func TestAuthLegacyRefreshSetting(t *testing.T) {
	t.Setenv("API_AUTH_LEGACY_REFRESH", "")
	if c, err := loadConfig(nil); err != nil || c.AuthLegacyRefreshOff {
		t.Errorf("default = off %v, %v; want on", c.AuthLegacyRefreshOff, err)
	}
	t.Setenv("API_AUTH_LEGACY_REFRESH", "off")
	if c, err := loadConfig(nil); err != nil || !c.AuthLegacyRefreshOff {
		t.Errorf("off = %v, %v", c.AuthLegacyRefreshOff, err)
	}
	t.Setenv("API_AUTH_LEGACY_REFRESH", "no")
	if _, err := loadConfig(nil); err == nil {
		t.Error("API_AUTH_LEGACY_REFRESH=no should be refused")
	}
	if errs := (config{AuthLegacyRefreshOff: true}).authKeyErrors(); len(errs) == 0 {
		t.Error("off without API_AUTH_KEY should be refused")
	}
	if errs := (config{AuthLegacyRefreshOff: true, AuthKey: strings.Repeat("a", 64)}).authKeyErrors(); len(errs) != 0 {
		t.Errorf("off with API_AUTH_KEY: %v", errs)
	}
}

func hmacHex(secret, label string) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(label))
	return hex.EncodeToString(h.Sum(nil))
}
