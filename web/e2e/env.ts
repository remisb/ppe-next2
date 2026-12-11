// Settings shared by the Playwright config and global setup. The suite owns
// its database: it is emptied before every run, so never point it at dev data.
import { type SpawnSyncReturns, execFileSync, spawnSync } from 'node:child_process'
import { closeSync, mkdtempSync, openSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

import { type PublishedApp, fixedApps, publishedApps as findPublishedApps } from '../packages/launcher/src/published-apps.ts'

export const repoRoot = fileURLToPath(new URL('../..', import.meta.url))

export const dbDSN = process.env['E2E_DB_DSN'] ?? process.env['API_TEST_DB_DSN'] ?? 'postgres://ppe2:ppe2@localhost:5442/ppe2_test?sslmode=disable'
/**
 * The test database's lock (internal/db/testlock): a run holds it for its
 * whole length (pnpm e2e runs through cmd/testlock), from a connection whose
 * application_name is "ppe-test-lock <token> <what>"; PPE_TEST_LOCK is this
 * run's token. The Go tests keep the key and the default DSN above equal.
 */
export const testLockKey = 0x50504554
export const apiPort = 18090
// Each app's e2e server takes the port after its dev server's (published-apps.ts' fixedApps).
export const webPort = fixedApps.workwear + 1
/** Administration's Vite server; the staff app's proxies /admin to it, so tests open it at webURL/admin/. */
export const adminPort = fixedApps.admin + 1
/** App Launcher's Vite server; the staff app's proxies /apps to it, so tests open it at webURL/apps/. */
export const launcherPort = fixedApps.launcher + 1
export const webURL = `http://localhost:${webPort}`
/** A fake OpenAI the API calls for the AI colour photo (API_OPENAI_BASE_URL), started by its step. */
export const openAIPort = 18095

/** E2E_WEB_SERVER=caddy: the production bundle behind deploy/Caddyfile, as CI runs it. */
export const caddyMode = process.env['E2E_WEB_SERVER'] === 'caddy'

/**
 * The files store of the run (API_FILES_TARGET): signed copies, and the
 * published apps' builds under launcher/, as a Spaces bucket keeps them.
 */
export const filesDir = join(tmpdir(), 'ppe-next2-e2e-files')

/**
 * The published apps' own origin (API_APPS_URL, A15-3c): localhost on a port
 * of its own, the same site as the staff app's (the session cookie is
 * SameSite=Strict; apps-proxy.ts says why not apps.localhost). With Vite,
 * apps-proxy.ts forwards it to the API; behind Caddy, it is Caddy's second
 * site, as deployed. Global setup publishes each app's build there in both
 * modes, as a deploy does.
 */
export const appsPort = 18096
export const appsURL = `http://localhost:${appsPort}`

/**
 * The published apps a run uses (every web/apps/<slug> with a
 * public/app.json, such as Scan SIMs): global setup publishes each one's
 * pnpm build to the apps origin (appsURL), as a deploy does, in both modes.
 *
 * E2E_APPS=<slug>,… publishes only those, and E2E_APPS= none, so a run that
 * needs no published app needs no build of one; the steps that need one are
 * skipped (needsApp). Unset: all of them.
 */
const allPublishedApps: PublishedApp[] = findPublishedApps(fileURLToPath(new URL('..', import.meta.url)))
const asked = process.env['E2E_APPS']
export const publishedApps: PublishedApp[] =
  asked === undefined ? allPublishedApps : allPublishedApps.filter((a) => asked.split(',').map((s) => s.trim()).includes(a.slug))
for (const slug of asked?.split(',').map((s) => s.trim()).filter(Boolean) ?? []) {
  if (!allPublishedApps.some((a) => a.slug === slug)) throw new Error(`E2E_APPS names ${slug}, which is no published app in web/apps`)
}

/** Whether this run publishes the published app slug (E2E_APPS). */
export const runsApp = (slug: string) => publishedApps.some((a) => a.slug === slug)

// A test-only account created by global setup; not a real credential.
export const admin = { email: 'e2e-admin@example.com', password: 'e2e-password-123', name: 'E2E Admin' }

/**
 * The API connects as the least-privilege role ppe_app (migration 0026), as
 * production does, so every step exercises its grants; setup (prepareDatabase)
 * gives it this test-only password. Setup itself connects as the owner. Roles
 * are shared by every database on the server, so it is the one the Go tests
 * (internal/db/dbtest) and local dev's .env use: any other would leave the dev
 * API unable to sign in after a run.
 */
const appPassword = 'ppe-app-test'

export function appDSN(): string {
  const u = new URL(dbDSN)
  u.username = 'ppe_app'
  u.password = appPassword
  return u.toString()
}

/**
 * Puts each catalogue picture's size group back to migration 0036's: the
 * pictures are fixed rows that TRUNCATE leaves, so a run stopped halfway
 * through changing one would otherwise leave it changed for the next.
 */
const resetPictures = `UPDATE catalogue_pictures SET size_group = CASE
  WHEN icon = 'shoes' THEN 'SHOES'
  WHEN icon IN ('jacket', 'insulated_jacket', 'trousers', 'vest') THEN 'CLOTHING'
  ELSE 'NONE' END`

/**
 * Gives the user with email ($1) the role ($2), straight in the access module's
 * tables (A12-2a), and bumps their access version as access.Service does.
 */
export const giveRoleSQL = `WITH u AS (SELECT id FROM identity.users WHERE email = $1 AND deleted_at IS NULL),
  g AS (INSERT INTO access.grants (id, principal_kind, principal_id, role_id, scope_type, scope_id, granted_at)
    SELECT gen_random_uuid(), 'user', u.id, $2::uuid, 'tenant', '00000000-0000-0000-0000-000000000001', now() FROM u
    ON CONFLICT DO NOTHING)
INSERT INTO access.versions (principal_kind, principal_id, version) SELECT 'user', id, 1 FROM u
ON CONFLICT (principal_kind, principal_id) DO UPDATE SET version = access.versions.version + 1`

/** Takes the role ($2) from the user with email ($1); $2 null takes every role. */
export const takeRoleSQL = `WITH u AS (SELECT id FROM identity.users WHERE email = $1 AND deleted_at IS NULL),
  g AS (DELETE FROM access.grants WHERE principal_kind = 'user' AND principal_id = (SELECT id FROM u)
    AND ($2::uuid IS NULL OR role_id = $2::uuid))
INSERT INTO access.versions (principal_kind, principal_id, version) SELECT 'user', id, 1 FROM u
ON CONFLICT (principal_kind, principal_id) DO UPDATE SET version = access.versions.version + 1`

/**
 * Empties the test database (the trails' TRUNCATE guard asks for the flag),
 * resets the catalogue pictures, and lets ppe_app sign in with the test password.
 * Roles and grants live in the access module's tables, which no key ties to
 * users: they are emptied too, and the API puts the built-in roles back at
 * start-up (-seed-admin included).
 */
export async function prepareDatabase(query: (sql: string) => Promise<unknown>, ...more: string[]): Promise<void> {
  await query(
    `BEGIN; SET LOCAL ppe.allow_truncate = on; SET LOCAL identity.allow_truncate = on; TRUNCATE identity.users, identity.auth_events, users, audit_seals, audit_purges, asset_number_counters, vault.document_number_counters, outbox.jobs, outbox.workers, access.grants, access.role_actions, access.roles, access.versions CASCADE; ${resetPictures}; ${more.join('; ')}${more.length ? ';' : ''} COMMIT`,
  )
  await allowAppRole(query)
}

/** Lets ppe_app sign in with the test password. */
export async function allowAppRole(query: (sql: string) => Promise<unknown>): Promise<void> {
  await query(`ALTER ROLE ppe_app WITH LOGIN PASSWORD '${appPassword}'`)
}

/** Environment for the API process under test. */
export function apiEnv(): Record<string, string> {
  return {
    ...(process.env as Record<string, string>),
    API_ADDR: `:${apiPort}`,
    API_DB_DSN: appDSN(),
    API_AUTH_KEY: 'e2e-auth-e2e-auth-e2e-auth-e2e-auth-e2e',
    // The e2e API runs on its own key alone, not a legacy secret from the developer's .env.
    API_JWT_SECRET: '',
    API_SIM_CODES_KEY: 'e2e0e2e0e2e0e2e0e2e0e2e0e2e0e2e0e2e0e2e0e2e0e2e0e2e0e2e0e2e0e2e0',
    // Personnel files (ADR 0007): on, for Import Documents' steps.
    API_PERSONNEL_KEY: 'e2e1e2e1e2e1e2e1e2e1e2e1e2e1e2e1e2e1e2e1e2e1e2e1e2e1e2e1e2e1e2e1',
    API_PERSONNEL_INDEX_KEY: 'e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2',
    // Settings → AI seals the OpenAI key with it; OpenAI is the step's fake.
    API_SECRETS_KEY: 'e2e3e2e3e2e3e2e3e2e3e2e3e2e3e2e3e2e3e2e3e2e3e2e3e2e3e2e3e2e3e2e3',
    // Document Vault's sealed documents (ADR 0008).
    API_VAULT_KEY: 'e2e4e2e4e2e4e2e4e2e4e2e4e2e4e2e4e2e4e2e4e2e4e2e4e2e4e2e4e2e4e2e4',
    // The authenticator app's secret (A12-5b): the Administrator signs in with a second factor.
    API_MFA_KEY: 'e2e5e2e5e2e5e2e5e2e5e2e5e2e5e2e5e2e5e2e5e2e5e2e5e2e5e2e5e2e5e2e5',
    API_OPENAI_BASE_URL: `http://127.0.0.1:${openAIPort}`,
    API_PUBLIC_BASE_URL: webURL,
    API_APPS_URL: appsURL,
    API_ORG_TIMEZONE: 'Europe/Vilnius',
    API_LOGIN_RATE_LIMIT: '100',
    // As deployed behind Caddy; harmless with the Vite proxy.
    API_TRUSTED_PROXIES: '127.0.0.1,::1',
    API_SEED_USER_EMAIL: admin.email,
    API_SEED_USER_PASSWORD: admin.password,
    API_SEED_USER_NAME: admin.name,
    // Signed copies and published builds go to a folder of the run's own, as a Spaces bucket would keep them.
    API_FILES_TARGET: `file://${filesDir}`,
  }
}

/**
 * Publishes a published app's build (pnpm build) as version, pointing channel
 * at it, as `make prod-up` does. The build goes to -publish-app's standard
 * input as a file, not a pipe Node writes to: a process that stops reading
 * early cannot fail the write (EPIPE) and hide its own error. The API logs
 * to stdout, so a failure throws with both of its outputs.
 */
export function publishBuild(slug: string, version: string, channel = ''): string {
  const dir = mkdtempSync(join(tmpdir(), `ppe-e2e-${slug}-`))
  try {
    const build = join(dir, 'build.tar')
    execFileSync('tar', ['-C', join(repoRoot, 'web/apps', slug, 'dist'), '-cf', build, '.'])
    const fd = openSync(build, 'r')
    let r: SpawnSyncReturns<Buffer>
    try {
      r = spawnSync('go', ['run', './cmd/api', '-publish-app', slug, '-version', version, '-channel', channel, '-from-commit', 'e2e'], {
        cwd: repoRoot,
        env: apiEnv(),
        stdio: [fd, 'pipe', 'pipe'],
        maxBuffer: 16 << 20,
      })
    } finally {
      closeSync(fd)
    }
    const out = r.stdout?.toString() ?? ''
    if (r.error || r.status !== 0) {
      const how = r.error ? String(r.error) : r.signal ? `killed by ${r.signal}` : `exit status ${r.status}`
      throw new Error(`publishing ${slug} ${version} failed (${how})\n--- stdout\n${out}--- stderr\n${r.stderr?.toString() ?? ''}`)
    }
    return out
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
}
