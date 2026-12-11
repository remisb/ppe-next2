import type { LauncherAppView } from '@ppe/api-client'
import { CheckingSignIn, ConfirmPassword, Offline, type Session, SignIn, applyDensity, loadDensity, useApi } from '@ppe/app-shell'
import { currentLang } from '@ppe/i18n'
import { launcherHref, staffHref } from '@ppe/routing'
import { Button, buttonVariants } from '@ppe/ui/components/button'
import { Brand } from '@ppe/ui/components/main-nav'
import { EmptyState, PageHeader } from '@ppe/ui/components/states'
import { cn } from '@ppe/ui/lib/utils'
import { type AppClient, type AppView, chosenHref, hasSeveralApps, mayStay, screenOf, stableHref } from '@remisb/foundation-core'
import { ChannelStripe } from '@remisb/foundation-react'
import { ArrowLeft, Grip, LogOut } from 'lucide-react'
import { type MouseEvent, type ReactNode, useEffect, useState } from 'react'

import { useLauncher } from './load.ts'
import { launcherText } from './text.ts'

/**
 * A small app's way in (ADR 0006): checking the sign-in, offline, Sign in
 * with the app's name, the user's density, and Confirm your password; the
 * app itself once signed in. The sign-in is the staff app's, shared.
 */
export function SignedIn({ appName, tagline, children }: { appName: string; tagline: string; children: (session: Session) => ReactNode }) {
  const { session, status, retry, passwordPrompt } = useApi()
  useEffect(() => applyDensity(session ? loadDensity(session.userId) : null), [session?.userId])
  if (status === 'starting') return <CheckingSignIn />
  if (status === 'offline') return <Offline onRetry={retry} />
  if (!session) return <SignIn appName={appName} tagline={tagline} />
  return (
    <>
      {children(session)}
      <ConfirmPassword prompt={passwordPrompt} />
    </>
  )
}

/** The words of NotForYou, in the app's own dictionary. */
export interface NotForYouText {
  title: string
  text: string
  backToWorkwear: string
  signOut: string
}

/**
 * A small app's screen for a signed-in user whom none of it is for: back to
 * the staff app, or sign out to use another account.
 */
export function NotForYou({ text, onSignOut }: { text: NotForYouText; onSignOut: () => void }) {
  return (
    <main className="mx-auto grid min-h-dvh w-full max-w-xl content-center px-4 py-8">
      <PageHeader title={text.title} />
      <EmptyState
        action={
          <div className="flex flex-wrap justify-center gap-2">
            <a href={staffHref('/')} className={buttonVariants()}>
              {text.backToWorkwear}
            </a>
            <Button variant="outline" onClick={onSignOut}>
              {text.signOut}
            </Button>
          </div>
        }
      >
        {text.text}
      </EmptyState>
    </main>
  )
}

/** One of a small app's screens in its tabs. */
export interface FrameTab {
  key: string
  label: string
  current: boolean
  href: string
  onClick?: (e: MouseEvent<HTMLAnchorElement>) => void
}

/**
 * What a published app on the apps origin reads of the launcher by its
 * token (GET /api/v1/launcher/app): whether its user has several apps, and
 * for a tester the app's channels and the one they chose. failed: it could
 * not be read, and the page may then stay only on Stable (fail closed).
 */
function useAppView(appClient: AppClient | undefined, signedIn: boolean): { view: AppView | null; failed: boolean } {
  const { client } = useApi()
  const [state, setState] = useState<{ view: AppView | null; failed: boolean }>({ view: null, failed: false })
  useEffect(() => {
    if (!appClient || !signedIn) return
    let live = true
    // A throw as the call starts fails as the answer would (fail closed).
    Promise.resolve()
      .then(() => client.launcher.forApp())
      .then(
        (v: LauncherAppView) => live && setState(v && Array.isArray(v.channels) ? { view: v as AppView, failed: false } : { view: null, failed: true }),
        () => live && setState({ view: null, failed: true }),
      )
    return () => {
      live = false
    }
  }, [appClient, client, signedIn])
  return state
}

/**
 * The frame of a small app on this site, such as Scan SIMs (ADR 0006): a
 * published app's stripe off Stable, the app's name, the way back to where
 * it came from, App Launcher (for users with several apps) and Sign out, its
 * screens as tabs, then the screen.
 *
 * On the apps origin (A15-3c, signed in by its app token) it reads its view
 * of the launcher (useAppView): the way to App Launcher is its "several";
 * a tester who opened Stable is sent on to the channel they chose; and a page
 * on an address their view does not give them (a channel, a version) goes
 * back to Stable, as when the view cannot be read (@remisb/foundation-core's
 * mayStay and chosenHref; the foundation's AppFrame does the same). The
 * stripe is the foundation's. On the staff origin (development, with Vite)
 * it is the user's launcher list, and there is no stripe.
 *
 * The bar scrolls away: each screen's own header (PageHeader) is the one that
 * sticks, as in the staff app. Two sticky headers cover each other, which is
 * how Scan SIMs' overlapped (8eb4fc0); the e2e Scan SIMs step checks it.
 */
export function AppFrame({
  name,
  back,
  navLabel,
  tabs = [],
  children,
}: {
  name: string
  /** Where the app came from, such as SIM Cards in the staff app. */
  back?: { href: string; label: string }
  /** The tabs' name for screen readers. */
  navLabel: string
  /** Shown when there are two or more. */
  tabs?: FrameTab[]
  children: ReactNode
}) {
  const { signOut, appClient, session } = useApi()
  const launcher = useLauncher()
  const { view, failed } = useAppView(appClient, session !== null)
  const ctx = appClient?.context
  const allowed = !ctx || mayStay(view, failed, ctx)
  useEffect(() => {
    if (!ctx || !session) return
    const { pathname, search } = window.location
    if (!allowed) window.location.replace(stableHref(ctx.slug, screenOf(pathname, ctx.mount), search))
    else {
      const chosen = chosenHref(view, ctx, pathname, search)
      if (chosen) window.location.replace(chosen)
    }
  }, [ctx, session, allowed, view])
  const severalApps = appClient ? (view?.several ?? false) : hasSeveralApps(launcher.mine?.tiles ?? [])
  const t = launcherText()
  if (!allowed) return <CheckingSignIn />
  return (
    <div className="min-h-dvh">
      <a
        href="#main"
        className="sr-only z-50 rounded-md bg-background px-4 py-2 focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:ring-2 focus:ring-ring"
      >
        {t.skipToContent}
      </a>
      <header data-slot="app-frame-bar" className="border-b border-border bg-background pt-[env(safe-area-inset-top)]">
        {ctx ? <ChannelStripe channel={ctx.channel || ''} version={ctx.version} locale={currentLang()} context={ctx} view={view} /> : null}
        <div className="mx-auto flex h-14 max-w-5xl items-center gap-2 px-4 md:px-6">
          <Brand name={name} to={severalApps ? { href: launcherHref('/'), label: t.launcherName } : undefined} />
          {back ? (
            <a href={back.href} className={cn(buttonVariants({ variant: 'ghost', size: 'sm' }), 'ml-auto')}>
              <ArrowLeft aria-hidden className="size-4" />
              {back.label}
            </a>
          ) : (
            <span className="ml-auto" />
          )}
          {severalApps ? (
            <a href={launcherHref('/')} aria-label={t.apps} title={t.apps} className={buttonVariants({ variant: 'ghost', size: 'icon' })}>
              <Grip aria-hidden className="size-4" />
            </a>
          ) : null}
          <Button variant="ghost" size="icon" aria-label={t.signOut} title={t.signOut} onClick={() => void signOut()}>
            <LogOut aria-hidden className="size-4" />
          </Button>
        </div>
        {tabs.length > 1 ? (
          <nav aria-label={navLabel} className="mx-auto flex max-w-5xl gap-1 px-4 pb-2 md:px-6">
            {tabs.map((x) => (
              <a
                key={x.key}
                href={x.href}
                onClick={x.onClick}
                aria-current={x.current ? 'page' : undefined}
                className={cn(buttonVariants({ variant: x.current ? 'secondary' : 'ghost', size: 'sm' }), 'aria-[current=page]:font-semibold')}
              >
                {x.label}
              </a>
            ))}
          </nav>
        ) : null}
      </header>
      <main id="main" tabIndex={-1} className="mx-auto w-full max-w-5xl min-w-0 px-4 pt-5 pb-10 outline-none md:px-6 md:py-8">
        {children}
      </main>
    </div>
  )
}
