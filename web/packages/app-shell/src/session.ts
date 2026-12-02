import { ApiError, type Client, type Permission, type SessionResponse, permissionOf } from '@ppe/api-client'
import type { Lang } from '@ppe/i18n'

/*
 * A sign-in is held by two HttpOnly cookies the server sets and no script can
 * read (A11-3): the session cookie, sent with every request, and the refresh
 * cookie, which only trades for a new session cookie. The app keeps no token:
 * it asks the server who is signed in (GET /api/v1/auth/session) when it opens,
 * now and then while it is open, and when a request is refused (lib/api.tsx).
 */

export interface Session {
  userId: string
  name: string
  /** The user's interface language, from their account. */
  language: Lang
  /** The sign-in's id: Account and Security mark this device by it. */
  sessionId: string
  /** When the password was last entered in this sign-in. */
  authTime: string
  /** What the user's roles allow, as the server read them. The server checks every request; this only picks the controls shown. */
  permissions: ReadonlySet<Permission>
  /** Whether the user's roles allow p. */
  can: (p: Permission) => boolean
}

/**
 * The session the server's answer describes, in language. A key from before
 * A11-1 counts as the permission it was renamed to; one the client does not
 * know is left out.
 */
export function sessionFrom(res: SessionResponse, language: Lang = 'en'): Session {
  const permissions: ReadonlySet<Permission> = new Set(res.permissions.map(permissionOf).filter((p): p is Permission => p !== undefined))
  return {
    userId: res.user.id,
    name: res.user.name,
    language,
    sessionId: res.session_id,
    authTime: res.auth_time,
    permissions,
    can: (p) => permissions.has(p),
  }
}

/** Whether a and b say the same: a session read again unchanged is kept as it is, so nothing that depends on it reloads. */
export function sameSession(a: Session, b: Session): boolean {
  return (
    a.userId === b.userId &&
    a.name === b.name &&
    a.language === b.language &&
    a.sessionId === b.sessionId &&
    a.authTime === b.authTime &&
    a.permissions.size === b.permissions.size &&
    [...a.permissions].every((p) => b.permissions.has(p))
  )
}

const unauthenticated = (err: unknown) => err instanceof ApiError && err.status === 401

/**
 * Who this browser is signed in as, or null when no one is.
 *
 * The session cookie answers first. When it does not (a sign-in made before
 * login set it, or a session token rotated by another tab's Confirm your
 * password), the refresh cookie is traded for one (exchangeSession), with the
 * tabs taking turns (withRefreshLock): each asks again first, since the tab
 * before it may have got the cookie for all, and only then trades, so no two
 * tabs spend the same refresh cookie. A network or server error is thrown.
 */
export async function readSession(client: Pick<Client, 'session' | 'exchangeSession'>): Promise<SessionResponse | null> {
  try {
    return await client.session()
  } catch (err) {
    if (!unauthenticated(err)) throw err
  }
  return withRefreshLock(async () => {
    try {
      return await client.session()
    } catch (err) {
      if (!unauthenticated(err)) throw err
    }
    try {
      return await client.exchangeSession()
    } catch (err) {
      if (unauthenticated(err)) return null
      throw err
    }
  })
}

/** The permissions that open a screen in Administration (the admin app). */
export const ADMINISTRATION_PERMISSIONS: readonly Permission[] = [
  'identity.user.write',
  'access.role.write',
  'settings.setting.write',
  'template.email.write',
  'vault.template.write',
  'catalogue.supplier.write',
  'workwear.company.write',
  'workwear.backup.read',
  'audit.event.read',
  'workwear.security_log.read',
  'ops.system.read',
  'workwear.usage.read',
  'launcher.app.admin',
]

/** Whether the user may open any of Administration's screens, so the staff app links there. */
export function canAdminister(s: Pick<Session, 'can'>): boolean {
  return ADMINISTRATION_PERMISSIONS.some((p) => s.can(p))
}

/** Where the app kept the token before sign-ins moved to a cookie; cleared at start-up. */
const LEGACY_TOKEN_KEY = 'workwear.token'

export function clearLegacyToken(): void {
  try {
    globalThis.sessionStorage?.removeItem(LEGACY_TOKEN_KEY)
  } catch {
    // Nothing to clear.
  }
}

const KEEP_KEY = 'workwear.keepSignedIn'

/**
 * Whether Keep me signed in starts ticked on this device: yes, unless it was
 * unticked at the last sign-in here (a shared device stays unticked).
 */
export function keepSignedInChoice(): boolean {
  try {
    return globalThis.localStorage?.getItem(KEEP_KEY) !== 'false'
  } catch {
    return true
  }
}

export function rememberKeepSignedIn(keep: boolean): void {
  try {
    globalThis.localStorage?.setItem(KEEP_KEY, String(keep))
  } catch {
    // The box starts ticked next time.
  }
}

/**
 * Runs fn with the browser's lock on it where there is one (Web Locks), so
 * tabs trading the refresh cookie at the same moment take turns: each sends
 * the cookie the one before it received. The lock's name is the one builds
 * before A11-3b took for their refresh, so they and these take turns too.
 */
export function withRefreshLock<T>(fn: () => Promise<T>): Promise<T> {
  const locks = (globalThis.navigator as Navigator | undefined)?.locks
  return locks ? locks.request('workwear.refresh', fn) : fn()
}
