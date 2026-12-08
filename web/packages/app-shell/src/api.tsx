import { type AppName, type Client, NetworkError, type SessionResponse, type SignInNext, createClient } from '@ppe/api-client'
import { type Lang, deviceLanguage, isLang, rememberDeviceLanguage } from '@ppe/i18n'
import { appVersion } from '@ppe/routing'
import { Fragment, type ReactNode, createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react'

import { reportErrors } from './error-reporter.ts'
import { localizeManifest, registerOfflineScreen, watchInstallPrompt } from './home-screen.ts'
import { type Session, clearLegacyToken, readSession, rememberKeepSignedIn, sameSession, sessionFrom } from './session.ts'

/** Asked of the user when an action needs their password again (a recent sign-in). */
export interface PasswordPrompt {
  /** Confirms the password; rejects (400) when it is wrong, for the dialog to say so. */
  confirm: (password: string) => Promise<void>
  /**
   * Confirms with the authenticator app's code or a recovery code, for someone with a
   * second factor (confirm rejects them with 403 auth.step_up_required); rejects (400) when wrong.
   */
  confirmCode: (code: { code: string } | { recovery_code: string }) => Promise<void>
  cancel: () => void
}

interface ApiContext {
  client: Client
  session: Session | null
  /**
   * starting: asking the server whether this browser is signed in (its
   * cookies); offline: the server could not be reached to ask; ready:
   * the answer is session.
   */
  status: 'starting' | 'offline' | 'ready'
  /** Asks again after offline. */
  retry: () => void
  /**
   * Signs in with the password. When the user's roles need a second factor it
   * resolves to what comes next (the code, or setting up the authenticator app),
   * the sign-in waiting for it; finishSignIn ends it once given.
   */
  signIn: (email: string, password: string, keepSignedIn: boolean) => Promise<SignInNext | undefined>
  /** Takes up the sign-in the second factor just finished, as signIn does after the password alone. */
  finishSignIn: (keepSignedIn: boolean) => Promise<void>
  signOut: () => Promise<void>
  /** Saves the signed-in user's interface language on their account and switches to it. */
  setUserLanguage: (lang: Lang) => Promise<void>
  /** Set while an action waits for the password to be confirmed. */
  passwordPrompt: PasswordPrompt | null
}

const Ctx = createContext<ApiContext | null>(null)

type Refreshed = 'signedIn' | 'signedOut' | 'offline'

/**
 * The password was accepted, but the browser kept no sign-in cookie: it
 * refuses cookies for this site. Sign in says so rather than "wrong password".
 */
export class CookiesBlockedError extends Error {
  constructor() {
    super('the browser keeps no cookies for this site')
    this.name = 'CookiesBlockedError'
  }
}

/** How often an open app reads its sign-in again. */
const REREAD_MS = 5 * 60_000

/**
 * Tells this browser's other tabs that it signed out, so they do too at once,
 * or that someone signed in, so they read who it is at once (their requests
 * already act for them: the cookie is the browser's): every app's, since the
 * apps on this origin share one sign-in.
 */
const channel = typeof BroadcastChannel === 'undefined' ? null : new BroadcastChannel('workwear.session')

export interface ApiProviderProps {
  children: ReactNode
  /** Which app this is, sent with every request so the Audit log can say where a change was made. */
  app: AppName
  /** The app's language switch, which swaps its own words (its `t`) as well as the shared ones. */
  setLanguage: (lang: Lang) => void
  /** Run when the user signs out here, before the session is dropped: the app clears what it keeps per user on this device. */
  onSignOut?: (userId: string) => void
  /**
   * Run when the user signs in with the form here (not when a reload finds the
   * sign-in), with the signed-in client: true when the app is leaving for
   * another page, as the staff app does for App Launcher. Checking your
   * sign-in shows until it answers, and on while the page goes.
   */
  onSignedIn?: (session: Session, client: Client) => boolean | Promise<boolean>
}

export function ApiProvider({ children, app, setLanguage, onSignOut, onSignedIn }: ApiProviderProps) {
  const [session, setSession] = useState<Session | null>(null)
  const [status, setStatus] = useState<ApiContext['status']>('starting')
  // The current session at once, before React renders it.
  const sessionRef = useRef(session)
  sessionRef.current = session
  const signedInRef = useRef(onSignedIn)
  signedInRef.current = onSignedIn

  /** Takes the server's answer as the session; the language stays the one in use for the same user. */
  const apply = useCallback((res: SessionResponse): Session => {
    const cur = sessionRef.current
    // Someone else signed in on this browser (another tab): the page starts
    // again as theirs, so nothing the screen holds for the previous user (a
    // working order, a form) is kept or saved under the new one.
    if (cur && cur.userId !== res.user.id) {
      window.location.reload()
      return cur
    }
    const lang = cur ? cur.language : isLang(res.user.language) ? res.user.language : 'en'
    const next = sessionFrom(res, lang)
    if (cur && sameSession(cur, next)) return cur
    sessionRef.current = next
    setSession(next)
    return next
  }, [])

  // An expired sign-in keeps what the app holds for the user (onSignOut is not run).
  const drop = useCallback(() => {
    sessionRef.current = null
    setSession(null)
  }, [])

  // Reads who is signed in (readSession), one read at a time in this tab;
  // readSession makes tabs take turns trading the refresh cookie. No one
  // signed in drops the session; a network error leaves it as it is.
  const refreshing = useRef<Promise<Refreshed> | null>(null)
  const clientRef = useRef<Client | null>(null)
  const refresh = useCallback((): Promise<Refreshed> => {
    refreshing.current ??= readSession(clientRef.current!)
      .then(
        (res): Refreshed => {
          if (!res) {
            drop()
            return 'signedOut'
          }
          apply(res)
          return 'signedIn'
        },
        (err: unknown): Refreshed => (err instanceof NetworkError ? 'offline' : 'signedOut'),
      )
      .finally(() => {
        refreshing.current = null
      })
    return refreshing.current
  }, [apply, drop])

  const [prompt, setPrompt] = useState<{ resolve: (ok: boolean) => void } | null>(null)
  const promptPromise = useRef<Promise<boolean> | null>(null)

  const client = useMemo(() => {
    const c = createClient({
      app,
      // A published app's build, for System's error list.
      ...(appVersion ? { appVersion } : {}),
      // A refused request: the session cookie may have been rotated or never
      // set (readSession). Signed in again, it is sent once more.
      renew: () => refresh().then((r) => r === 'signedIn'),
      onUnauthenticated: drop,
      // Several requests refused at once share one prompt.
      confirmPassword: () => {
        promptPromise.current ??= new Promise<boolean>((resolve) => setPrompt({ resolve })).finally(() => {
          promptPromise.current = null
        })
        return promptPromise.current
      },
    })
    clientRef.current = c
    return c
  }, [app, refresh, drop])

  const start = useCallback(() => {
    setStatus('starting')
    void refresh().then((r) => setStatus(r === 'offline' ? 'offline' : 'ready'))
  }, [refresh])

  useEffect(() => {
    clearLegacyToken()
    start()
  }, [start])

  // While someone is signed in, the page's uncaught errors go to System's error list.
  const signedIn = session !== null
  useEffect(() => (signedIn ? reportErrors((r) => client.reportError(r)) : undefined), [signedIn, client])

  // Offline at start-up: ask again once the device is back online.
  useEffect(() => {
    if (status !== 'offline') return
    window.addEventListener('online', start)
    return () => window.removeEventListener('online', start)
  }, [status, start])

  useEffect(() => {
    if (!channel) return
    const onMessage = (e: MessageEvent) => {
      if (e.data === 'signed-out') drop()
      else if (e.data === 'signed-in') void refresh()
    }
    channel.addEventListener('message', onMessage)
    return () => channel.removeEventListener('message', onMessage)
  }, [drop, refresh])

  const finishSignIn = useCallback(
    async (keepSignedIn: boolean) => {
      // Read as at start-up (readSession), so a read that fails once is not
      // taken for a wrong password; none at all means no cookie was kept.
      const res = await readSession(client)
      if (!res) {
        // The sign-in the login made can never be used, and nothing here can
        // end it: it expires unused (A12-4c), listed meanwhile among the
        // user's devices.
        throw new CookiesBlockedError()
      }
      sessionRef.current = null
      const s = apply(res)
      channel?.postMessage('signed-in')
      rememberDeviceLanguage(s.language)
      rememberKeepSignedIn(keepSignedIn)
      const signedIn = signedInRef.current
      if (!signedIn) {
        setStatus('ready')
        return
      }
      setStatus('starting')
      const leaving = await Promise.resolve(signedIn(s, client)).catch(() => false)
      setStatus(leaving ? 'starting' : 'ready')
    },
    [client, apply],
  )

  const signIn = useCallback(
    async (email: string, password: string, keepSignedIn: boolean) => {
      // The server sets the session cookie: the sign-in, or one waiting for its second factor.
      const res = await client.login(email, password, keepSignedIn)
      if ('next' in res) return res.next
      await finishSignIn(keepSignedIn)
      return undefined
    },
    [client, finishSignIn],
  )

  // Sign out ends this browser's sign-in on the server (and its cookie), and
  // lets the app drop what it keeps for the user on this device (onSignOut).
  const signOut = useCallback(async () => {
    const cur = sessionRef.current
    if (cur) onSignOut?.(cur.userId)
    await client.logout().catch(() => {})
    channel?.postMessage('signed-out')
    drop()
  }, [client, drop, onSignOut])

  const applyLanguage = useCallback((lang: Lang) => {
    const cur = sessionRef.current
    if (!cur || cur.language === lang) return
    const next = { ...cur, language: lang }
    rememberDeviceLanguage(lang)
    sessionRef.current = next
    setSession(next)
  }, [])

  const setUserLanguage = useCallback(
    async (lang: Lang) => {
      const u = await client.setOwnLanguage(lang)
      if (isLang(u.language)) applyLanguage(u.language)
    },
    [client, applyLanguage],
  )

  // Reads the sign-in again while the app is open: every 5 minutes, when the
  // tab is shown again and when the device is back online, so a role changed
  // meanwhile shows its controls (the server checks every request at once)
  // and a sign-in ended elsewhere (signed out, the account deactivated, past
  // its limits) signs out here. A network error waits for the next read. A
  // request refused in between reads it too (the client's renew).
  const userId = session?.userId
  useEffect(() => {
    if (!userId) return
    const check = () => void refresh()
    const timer = window.setInterval(check, REREAD_MS)
    const onVisible = () => {
      if (document.visibilityState === 'visible') check()
    }
    document.addEventListener('visibilitychange', onVisible)
    window.addEventListener('online', check)
    return () => {
      window.clearInterval(timer)
      document.removeEventListener('visibilitychange', onVisible)
      window.removeEventListener('online', check)
    }
  }, [userId, refresh])

  const passwordPrompt = useMemo<PasswordPrompt | null>(
    () =>
      prompt && {
        confirm: async (password: string) => {
          // The server rotates the session cookie and records the time; the
          // request waiting for it is sent again at once, and the session's
          // new authTime is read after (a failed read waits for the next).
          await client.reauthenticate(password)
          setPrompt(null)
          prompt.resolve(true)
          void refresh()
        },
        confirmCode: async (code) => {
          await client.reauthenticateWithCode(code)
          setPrompt(null)
          prompt.resolve(true)
          void refresh()
        },
        cancel: () => {
          setPrompt(null)
          prompt.resolve(false)
        },
      },
    [prompt, client, refresh],
  )

  // The whole app remounts when the language changes, so nothing keeps text,
  // dates or amounts in the old one. Before sign-in, the device's language.
  const lang = session?.language ?? deviceLanguage()
  setLanguage(lang)
  // Installed from here, the app is named in this language, its icon's shortcuts too.
  useEffect(() => localizeManifest(lang), [lang])
  // The browser offers its Install prompt once, soon after the page loads; Account's Install app keeps it.
  useEffect(() => {
    watchInstallPrompt()
    registerOfflineScreen()
  }, [])

  const value = useMemo(
    () => ({ client, session, status, retry: start, signIn, finishSignIn, signOut, setUserLanguage, passwordPrompt }),
    [client, session, status, start, signIn, finishSignIn, signOut, setUserLanguage, passwordPrompt],
  )
  return (
    <Ctx.Provider value={value}>
      <Fragment key={lang}>{children}</Fragment>
    </Ctx.Provider>
  )
}

export function useApi(): ApiContext {
  const ctx = useContext(Ctx)
  if (!ctx) throw new Error('useApi outside ApiProvider')
  return ctx
}

/** The signed-in session; only call below the sign-in gate. */
export function useSession(): Session {
  const { session } = useApi()
  if (!session) throw new Error('useSession without a session')
  return session
}
