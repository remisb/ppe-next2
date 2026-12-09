import { execFileSync } from 'node:child_process'
import { existsSync } from 'node:fs'
import { join } from 'node:path'

import { apiEnv, publishBuild, publishedApps, repoRoot } from './env.ts'

/**
 * Seed the test admin. The database was emptied before the API started
 * (prepare-db.ts, the first part of the API's command). Every published app
 * (Scan SIMs…) is published to the apps origin as a deploy publishes it, from
 * its pnpm build: its first version is Stable and Preview.
 */
export default async function globalSetup() {
  execFileSync('go', ['run', './cmd/api', '-seed-admin'], { cwd: repoRoot, env: apiEnv(), stdio: 'inherit' })
  for (const app of publishedApps) {
    if (!existsSync(join(app.dir, 'dist', 'app.json'))) throw new Error(`${app.slug} has no build to publish: run pnpm build (or E2E_APPS= to skip the published apps)`)
    process.stdout.write(publishBuild(app.slug, '2027.01.01-e2e', 'preview'))
  }
}
