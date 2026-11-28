import type { AttentionKey } from '@ppe/api-client'
import { plural } from '@ppe/i18n'

/** An attention item's words: what is wrong, the detail with its figure, and where it is put right. */
interface ItemText {
  title: string
  detail: (f: { count: number; percent: number; days: number }) => string
  action: string
}

/** The Overview: what needs attention, then figures. */
export const overview = {
  title: 'Overview',
  description: 'What needs your attention first, then the figures. Each item links to where it is put right.',
  attention: 'Needs attention',
  allClear: 'Nothing needs your attention.',
  allClearHint: 'Backups, sign-ins, errors and the access review are checked each time this page loads.',
  severity: { critical: 'Critical', warning: 'Warning', info: 'Note' },
  items: {
    audit_seal_mismatch: {
      title: 'The Audit log does not match its seals',
      detail: () => 'A sealed day’s changes were altered, added or removed behind the app. Keep the backups from before it.',
      action: 'Open the Audit log',
    },
    backups_not_running: {
      title: 'Backups are not running',
      detail: () => 'There is no recent backup, or the backup service has stopped reporting.',
      action: 'Open Backups',
    },
    last_backup_failed: {
      title: 'The last backup failed',
      detail: () => 'The backups before it are still recent. The run says why it failed.',
      action: 'Open Backups',
    },
    copied_sign_in: {
      title: 'A copied sign-in was used',
      detail: ({ count }) =>
        plural(count, {
          one: 'An old copy of a sign-in was used once in the last 7 days, so it was ended. Ask the user whether it was them; if not, have them change their password.',
          other: 'Old copies of sign-ins were used # times in the last 7 days, so they were ended. Ask the users whether it was them; if not, have them change their passwords.',
        }),
      action: 'Open Sign-ins',
    },
    failed_sign_ins: {
      title: 'Many failed sign-ins',
      detail: ({ count }) => plural(count, { one: '# failed sign-in in the last hour.', other: '# failed sign-ins in the last hour, or many at one account.' }),
      action: 'Open Sign-ins',
    },
    error_rate: {
      title: 'Requests are failing',
      detail: ({ count, percent }) => `${percent}% of the last hour’s requests failed (${count}).`,
      action: 'Open Errors',
    },
    new_errors: {
      title: 'New errors',
      detail: ({ count }) => plural(count, { one: 'A new kind of error in the last day.', other: '# new kinds of error in the last day.' }),
      action: 'Open Errors',
    },
    review_overdue: {
      title: 'Access review is due',
      detail: ({ days }) => (days > 0 ? `Access was last reviewed ${days} days ago. Review it every 90 days.` : 'Access has not been reviewed yet. Review it every 90 days.'),
      action: 'Open Access review',
    },
    database_owner_rights: {
      title: 'The API connects as the database owner',
      detail: () => 'It could switch off what keeps the Audit log append-only. Give it the ppe_app role: set API_DB_USER and API_DB_PASSWORD on the server.',
      action: 'Open System',
    },
    audit_not_timestamped: {
      title: 'Seals are not being timestamped',
      detail: ({ count }) =>
        plural(count, {
          one: 'A seal has waited over a day for its timestamp. Check that the server can reach the timestamp service.',
          other: '# seals have waited over a day for their timestamp. Check that the server can reach the timestamp service.',
        }),
      action: 'Open the Audit log',
    },
    worker_silent: {
      title: 'The worker is not running',
      detail: () => 'Jobs have waited over 5 minutes and no worker has been seen, so documents\' text is not being read. Start the docworker service on the server.',
      action: 'Open System',
    },
    upkeep_stale: {
      title: 'The cleanup has not run',
      detail: () =>
        'No hourly cleanup has finished for over 2 hours, so old records are not purged, the Audit log is not sealed and documents past their retention are not shredded. Check the process API_UPKEEP names on the server: the API, or the docworker service.',
      action: 'Open System',
    },
    jobs_failed: {
      title: 'Jobs failed',
      detail: ({ count }) =>
        plural(count, {
          one: 'A job failed in the last 7 days after all its attempts. System lists it with its reason.',
          other: '# jobs failed in the last 7 days after all their attempts. System lists them with their reasons.',
        }),
      action: 'Open System',
    },
    database_growth: {
      title: 'The database is growing fast',
      detail: ({ percent, days }) => `It grew ${percent}% in ${days} days. Check that the disk has room.`,
      action: 'Open System',
    },
    stable_behind: {
      title: 'Stable is behind Preview',
      detail: ({ count, days }) =>
        plural(count, {
          one: `An app's Preview has had a newer version than its Stable for ${days} days. Make it Stable when it is ready, or turn on Stable follows deploys.`,
          other: `# apps' Previews have had newer versions than their Stable, the oldest for ${days} days. Make them Stable when they are ready, or turn on Stable follows deploys.`,
        }),
      action: 'Open Manage apps',
    },
  } satisfies Record<AttentionKey, ItemText>,
  figures: 'Figures',
  activeUsers: 'Active users',
  inactiveUsers: (n: number) => plural(n, { one: '# inactive', other: '# inactive' }),
  signedIn: 'Signed in now',
  signedInDetail: (devices: number) => plural(devices, { one: 'on # device', other: 'on # devices' }),
  signInsToday: 'Sign-ins today',
  failedToday: (n: number) => plural(n, { one: '# failed', other: '# failed' }),
  requests: 'Requests, 24 hours',
  requestErrors: (n: number) => plural(n, { one: '# failed', other: '# failed' }),
  database: 'Database',
  databaseDetail: 'its size on disk',
  lastBackup: 'Last backup',
  noBackup: 'None yet',
  // Each figure: what it counts (its tooltip) and where it opens.
  figureHelp: {
    users: 'Accounts that can sign in. Inactive ones cannot, and their past changes stay.',
    signedIn: 'People whose sign-in has not ended, and on how many devices.',
    signIns: 'Sign-ins since midnight in the organisation’s time zone, with the failed attempts among them.',
    requests: 'What the API answered in the last 24 hours. Failed are the answers the server could not give.',
    database: 'The database’s size on disk. Backups are kept apart.',
    backup: 'When the last backup finished well. Backups lists every run, a failed one too.',
  },
  openFigure: {
    users: 'Open Users',
    signedIn: 'Open signed-in devices',
    signIns: 'Open today’s sign-ins',
    requests: 'Open the error list',
    database: 'Open System',
    backup: 'Open Backups',
  },
}

export type OverviewText = typeof overview
