import { type AppMeResponse, ApiError, type Client, type Permission, type SessionResponse, isPermission } from '@ppe/api-client'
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
  /** The user has an authenticator app: confirming it is them takes its code, not the password. */
  secondFactor: boolean
  /** Their unused recovery codes, with a second factor; undefined without one. */
  recoveryCodesLeft: number | undefined
  /** What the user's roles allow, as the server read them. The server checks every request; this only picks the controls shown. */
  permissions: ReadonlySet<Permission>
  /** Whether the user's roles allow p. */
  can: (p: Permission) => boolean
}

/**
 * The session the server's answer describes, in language. A permission key
 * the client does not know is left out.
 */
export function sessionFrom(res: SessionResponse, language: Lang = 'en'): Session {
  const permissions: ReadonlySet<Permission> = new Set(res.permissions.filter(isPermission))
  return {
    userId: res.user.id,
    name: res.user.name,
    language,
    sessionId: res.session_id,
    authTime: res.auth_time,
    secondFactor: res.second_factor === true,
    recoveryCodesLeft: res.recovery_codes_left,
    permissions,
    can: (p) => permissions.has(p),
  }
}

/**
 * The session of a published app on the apps origin, signed in by its app
 * token (A15): who it acts for, and as permissions the app's actions they
 * hold (GET /api/v1/apps/me), the token's cap. It is no sign-in of its own:
 * no session id, and never a recent sign-in (a token passes no step-up).
 */
export function sessionFromApp(me: AppMeResponse, language: Lang): Session {
  const permissions: ReadonlySet<Permission> = new Set(me.actions.filter(isPermission))
  return {
    userId: me.user.id,
    name: me.user.name,
    language,
    sessionId: '',
    authTime: '',
    secondFactor: false,
    recoveryCodesLeft: undefined,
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
    a.secondFactor === b.secondFactor &&
    a.recoveryCodesLeft === b.recoveryCodesLeft &&
    a.permissions.size === b.permissions.size &&
    [...a.permissions].every((p) => b.permissions.has(p))
  )
}

const unauthenticated = (err: unknown) => err instanceof ApiError && err.status === 401

/**
 * Who this browser is signed in as, or null when no one is.
 *
 * The session cookie answers. When it does not, it asks once more, after
 * the other tabs (withRefreshLock): another tab's Confirm your password may
 * have rotated the session token meanwhile, and the browser holds the new one
 * now. A browser holding only the refresh cookie of a sign-in from before
 * A11-3a signs in again: the server traded those for session cookies until
 * A12-4b. A network or server error is thrown.
 */
export async function readSession(client: Pick<Client, 'session'>): Promise<SessionResponse | null> {
  try {
    return await client.session()
  } catch (err) {
    if (!unauthenticated(err)) throw err
  }
  return withRefreshLock(async () => {
    try {
      return await client.session()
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
  // The Qualifications topology, read-only (ADR 0011, WARE-79): the only screen there for the built-in Manager.
  'competence.topology.read',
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
 * tabs reading the sign-in again take turns after one confirms the password,
 * which rotates the session token. The lock's name is the one builds before
 * A11-3b took for their refresh, so they and these take turns too.
 */
export function withRefreshLock<T>(fn: () => Promise<T>): Promise<T> {
  const locks = (globalThis.navigator as Navigator | undefined)?.locks
  return locks ? locks.request('workwear.refresh', fn) : fn()
}
