// Empties the e2e database and lets the API's role ppe_app sign in with the
// test password. It runs as the first part of the API's command (see
// playwright.config.ts): Playwright starts its web servers before global
// setup, and the API seals and purges as soon as it starts, so the database
// must be empty before then. The database must already be migrated
// (`make db-test-create` locally; the CI workflow migrates it).
//
// It also empties the published apps' files (launcher/ in the run's files
// store), which start empty with the database: the versions the database
// named are gone with it.
//
// Both are shared by every session and worktree on the machine, so neither is
// emptied while another run holds the test database's lock (pnpm e2e and the
// make targets take it, cmd/testlock): a run started some other way, with
// `playwright test` itself, stops here instead of wrecking that one.
import { existsSync, rmSync } from 'node:fs'
import { join } from 'node:path'

import pg from 'pg'

import { dbDSN, filesDir, prepareDatabase, testLockKey } from './env.ts'

if (!new URL(dbDSN).pathname.endsWith('_test')) {
  throw new Error(`Refusing to empty ${dbDSN}: the e2e database name must end in _test`)
}

const client = new pg.Client({ connectionString: dbDSN })
await client.connect()
try {
  const { rows } = await client.query<{ application_name: string }>(
    `SELECT a.application_name FROM pg_locks l JOIN pg_stat_activity a USING (pid)
     WHERE l.locktype = 'advisory' AND l.granted AND l.database = (SELECT oid FROM pg_database WHERE datname = current_database())
     AND l.classid::bigint = 0 AND l.objid::bigint = $1 AND l.objsubid = 1`,
    [testLockKey],
  )
  const holder = rows[0]?.application_name
  const mine = process.env['PPE_TEST_LOCK']
  if (holder !== undefined && (mine === undefined || !holder.startsWith(`ppe-test-lock ${mine} `))) {
    throw new Error(`The test database is in use by another run (${holder.replace(/^ppe-test-lock \S+ /, '')}). Wait for it, or run through pnpm e2e or make, which wait for you.`)
  }
  if (holder === undefined) console.warn('prepare-db: no run holds the test database lock; run through pnpm e2e or make so the next run waits for this one')
  if (existsSync(join(filesDir, 'launcher'))) {
    rmSync(join(filesDir, 'launcher'), { recursive: true, force: true })
  }
  // The backup agent's tables reference no user; the guide's setup fills them.
  await prepareDatabase((sql) => client.query(sql), 'TRUNCATE dbbackup_runs, dbbackup_agents', 'TRUNCATE db_size_samples')
} finally {
  await client.end()
}
