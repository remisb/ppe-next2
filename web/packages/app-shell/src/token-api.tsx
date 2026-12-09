import { createClient } from '@ppe/api-client'
import { type Lang, deviceLanguage, isLang, rememberDeviceLanguage } from '@ppe/i18n'
import { appVersion, basePath, launcherHref, originOf } from '@ppe/routing'
import { type AppClient, appContext, createAppClient } from '@remisb/foundation-core'
import { Fragment, useCallback, useEffect, useMemo, useRef, useState } from 'react'

import type { ApiProviderProps } from './api.tsx'
import { type ApiContext, Ctx } from './context.ts'
import { reportErrors } from './error-reporter.ts'
import { type Session, sessionFromApp } from './session.ts'

// One hand-over per client: React runs a mounting effect twice in
// development, and the code in the address works once.
const signing = new WeakMap<AppClient, Promise<'signed-in' | 'redirected'>>()

function signInOnce(c: AppClient): Promise<'signed-in' | 'redirected'> {
  let p = signing.get(c)
  if (!p) {
    p = c.signIn()
    signing.set(c, p)
  }
  return p
}

const byHandOver = () => Promise.reject(new Error('A published app on the apps origin signs in by hand-over, not with a password'))

export interface TokenApiProviderProps extends ApiProviderProps {
  /** The API the app signs in to (the page's app-api meta tag): https://workwear.gavort.nl/api/v1. */
  api: string
  /** The foundation's app client (tests). */
  createApp?: typeof createAppClient
}

/**
 * A published app's sign-in on the apps origin (A15): the foundation's
 * hand-over gets an app token, kept in memory only, and PPE's typed client
 * runs on it (the app client's fetch: Bearer, refreshed, no cookies, no CSRF
 * header). The session is who /apps/me says the token acts for, with the
 * app's actions they hold as permissions. There is no sign-in form (an
 * ended token hands over again), no Confirm your password (a token passes
 * no step-up), no other tabs to tell and nothing kept under workwear.* keys.
 */
export function TokenApiProvider({ children, app, setLanguage, onSignOut, api, createApp = createAppClient }: TokenApiProviderProps) {
  const [session, setSession] = useState<Session | null>(null)
  const [status, setStatus] = useState<ApiContext['status']>('starting')
  const sessionRef = useRef(session)
  sessionRef.current = session

  const appClient = useMemo(() => createApp({ context: appContext({ api, mount: `${basePath}/` }) }), [api, createApp])

  // Set while handOverAgain's hand-over is under way: the page is leaving.
  const handingOver = useRef(false)
  // An ended token: the page hands over again (the browser leaves for the API).
  const handOverAgain = useCallback(() => {
    handingOver.current = true
    sessionRef.current = null
    setSession(null)
    setStatus('starting')
    signing.delete(appClient)
    void signInOnce(appClient).catch(() => {
      // Try again starts a new one.
      signing.delete(appClient)
      handingOver.current = false
      setStatus('offline')
    })
  }, [appClient])

  const client = useMemo(
    () =>
      createClient({
        app,
        ...(appVersion ? { appVersion } : {}),
        baseUrl: originOf(api),
        csrfHeader: false,
        fetch: (input, init) => appClient.fetch(input, init),
        onUnauthenticated: handOverAgain,
      }),
    [app, api, appClient, handOverAgain],
  )

  const start = useCallback(() => {
    setStatus('starting')
    // Signed in already (Try again after /apps/me failed): the token stands,
    // so only who it acts for is read again, with no new hand-over.
    const signedIn = appClient.signedIn ? Promise.resolve('signed-in' as const) : signInOnce(appClient)
    signedIn
      .then(async (r) => {
        // Redirected: the page is leaving for the API, and comes back with a code.
        if (r !== 'signed-in') return
        const me = await appClient.me()
        const lang: Lang = isLang(me.user.locale) ? me.user.locale : deviceLanguage()
        const s = sessionFromApp(me, lang)
        sessionRef.current = s
        setSession(s)
        setStatus('ready')
      })
      .catch(() => {
        // A 401 there handed over again already (handOverAgain): the page is leaving.
        if (handingOver.current) return
        // The hand-over failed (the code used or expired, the API out of
        // reach): Try again starts a new one. With a token, it reads /apps/me again.
        if (!appClient.signedIn) signing.delete(appClient)
        setStatus('offline')
      })
  }, [appClient])

  useEffect(() => {
    appClient.on({ onSignedOut: handOverAgain })
    start()
  }, [appClient, start, handOverAgain])

  // While someone is signed in, the page's uncaught errors go to System's error list.
  const signedIn = session !== null
  useEffect(() => (signedIn ? reportErrors((r) => client.reportError(r)) : undefined), [signedIn, client])

  // Sign out ends the app's token, not the staff sign-in, and goes back to App Launcher.
  const signOut = useCallback(async () => {
    const cur = sessionRef.current
    if (cur) onSignOut?.(cur.userId)
    await appClient.signOut().catch(() => {})
    window.location.assign(launcherHref('/'))
  }, [appClient, onSignOut])

  // The language changes here only: saving it on the account is the staff app's.
  const setUserLanguage = useCallback(async (lang: Lang) => {
    const cur = sessionRef.current
    if (!cur || cur.language === lang) return
    rememberDeviceLanguage(lang)
    const next = { ...cur, language: lang }
    sessionRef.current = next
    setSession(next)
  }, [])

  const lang = session?.language ?? deviceLanguage()
  setLanguage(lang)

  const value = useMemo<ApiContext>(
    () => ({ client, session, status, retry: start, signIn: byHandOver, finishSignIn: byHandOver, signOut, setUserLanguage, passwordPrompt: null, appClient }),
    [client, session, status, start, signOut, setUserLanguage, appClient],
  )
  return (
    <Ctx.Provider value={value}>
      <Fragment key={lang}>{children}</Fragment>
    </Ctx.Provider>
  )
}
