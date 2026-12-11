import { type Session, useApi } from '@ppe/app-shell'
import { currentLang } from '@ppe/i18n'
import { APP_GROUPS, SignedIn, appIconNodes, launcherText } from '@ppe/launcher'
import { staffHref } from '@ppe/routing'
import { GavortEmblem } from '@ppe/ui/components/gavort-logo'
import { formatDate } from '@ppe/ui/lib/dates'
import { errorText } from '@ppe/ui/lib/use-load'
import type { LauncherApi } from '@remisb/foundation-core'
import { LauncherScreen } from '@remisb/foundation-react'
import { useEffect, useMemo } from 'react'

/**
 * App Launcher (ADR 0006): the apps and shortcuts the user's roles open, as
 * big coloured squares in groups (the foundation's LauncherScreen, A15-3c, its
 * look "squares" since WARE-64), a published
 * app's opening on the apps origin. It shares the staff app's sign-in, so
 * signing in or out here does so there too.
 */
export function App() {
  return (
    <SignedIn appName={launcherText().launcherName} tagline={launcherText().signInTagline}>
      {(session) => <Launcher key={session.userId} session={session} />}
    </SignedIn>
  )
}

function Launcher({ session }: { session: Session }) {
  const { client, signOut } = useApi()
  const text = launcherText()
  // PPE's client's launcher calls, as the foundation's LauncherApi.
  const api = useMemo<LauncherApi>(
    () => ({
      mine: () => client.launcher.mine(),
      pin: (slugs) => client.launcher.pin(slugs),
      feedback: (f) => client.launcher.feedback({ ...f, language: f.language as 'en' | 'lt' | 'ru' }),
      chooseChannel: (slug, channel) => client.launcher.chooseChannel(slug, channel),
      forApp: () => client.launcher.forApp(),
    }),
    [client],
  )
  const icons = useMemo(() => appIconNodes(), [])
  // The marker PPE's own per-user Recent kept until A15-4 (the last user's id); the foundation keeps
  // Recent by user now, so it goes. Storage may be off: nothing to do then.
  useEffect(() => {
    try {
      localStorage.removeItem('launcher:recent:user')
    } catch {
      // Private window: nothing kept.
    }
  }, [])
  return (
    <LauncherScreen
      api={api}
      locale={currentLang()}
      groups={Object.fromEntries(APP_GROUPS.map((g) => [g, text.groups[g]]))}
      icons={icons}
      words={text}
      // With the id, Recent is this user's alone on a shared device.
      user={{ id: session.userId, name: session.name }}
      logo={<GavortEmblem className="size-8 shrink-0 text-brand-mark" />}
      accountHref={staffHref('/account')}
      onSignOut={() => void signOut()}
      formatDate={(iso) => formatDate(iso, undefined)}
      errorText={errorText}
      // A till's buttons, as before A15-3c (WARE-64): each tile a square in its colour.
      look="squares"
    />
  )
}
