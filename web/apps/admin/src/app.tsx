import { CheckingSignIn, ConfirmPassword, Offline, SignIn, applyDensity, applyNavWidth, loadDensity, loadNavWidth, useApi, useNavWidth } from '@ppe/app-shell'
import { setAppNames } from '@ppe/audit'
import { NotForYou, appNames, hasSeveralApps, launcherText, useLauncher } from '@ppe/launcher'
import { launcherHref, staffHref } from '@ppe/routing'
import { Brand, NavNarrowContext, NavTip, moreIcon, moreItem, navIcon, navItem, railLabel, railTip } from '@ppe/ui/components/main-nav'
import { cn } from '@ppe/ui/lib/utils'
import { SidebarSwitch, SidebarSwitchContext } from '@ppe/ui/components/sidebar-switch'
import {
  Activity,
  ArrowLeft,
  BarChart3,
  Building2,
  Ellipsis,
  FileText,
  Gauge,
  Grip,
  KeyRound,
  LayoutGrid,
  LogOut,
  Mail,
  ScrollText,
  Settings as SettingsIcon,
  ShieldCheck,
  Tags,
  Truck,
  UserCog,
  UserRound,
} from 'lucide-react'
import { useEffect, useLayoutEffect, useRef, useState } from 'react'

import { t } from '@/i18n'
import { type Route, type Screen, linkTo, screenRoute, screens, startRoute, useRouter } from '@/lib/router'

import { AppsPage } from './routes/apps'
import { AuditPage } from './routes/audit'
import { DocumentTemplatesPage } from './routes/document-templates'
import { MailTemplatesPage } from './routes/mail-templates'
import { OverviewPage } from './routes/overview'
import { QualificationsPage } from './routes/qualifications'
import { RolesPage } from './routes/roles'
import { SecurityPage } from './routes/security'
import { SettingsPage } from './routes/settings'
import { SuppliersPage } from './routes/suppliers'
import { CompaniesPage } from './routes/companies'
import { SystemPage } from './routes/system'
import { UsagePage } from './routes/usage'
import { UsersPage } from './routes/users'

interface Section {
  name: Screen
  label: string
  short: string
  icon: typeof UserCog
  /** On a phone the section is in More rather than the bar: screens rarely needed away from a desk. */
  inMore?: boolean
}

/** Each screen's place in the Main navigation, in the language in use (built on each render, never at import). */
const sections = (): Record<Screen, Section> => ({
  overview: { name: 'overview', label: t.shell.overview, short: t.shell.shortOverview, icon: Gauge },
  users: { name: 'users', label: t.shell.users, short: t.shell.shortUsers, icon: UserCog },
  roles: { name: 'roles', label: t.shell.roles, short: t.shell.shortRoles, icon: KeyRound, inMore: true },
  audit: { name: 'audit', label: t.shell.audit, short: t.shell.shortAudit, icon: ScrollText },
  security: { name: 'security', label: t.shell.security, short: t.shell.shortSecurity, icon: ShieldCheck },
  system: { name: 'system', label: t.shell.system, short: t.shell.shortSystem, icon: Activity, inMore: true },
  usage: { name: 'usage', label: t.shell.usage, short: t.shell.shortUsage, icon: BarChart3, inMore: true },
  settings: { name: 'settings', label: t.shell.settings, short: t.shell.shortSettings, icon: SettingsIcon, inMore: true },
  mailTemplates: { name: 'mailTemplates', label: t.shell.mailTemplates, short: t.shell.shortMailTemplates, icon: Mail, inMore: true },
  documentTemplates: { name: 'documentTemplates', label: t.shell.documentTemplates, short: t.shell.shortDocumentTemplates, icon: FileText, inMore: true },
  suppliers: { name: 'suppliers', label: t.shell.suppliers, short: t.shell.shortSuppliers, icon: Truck, inMore: true },
  companies: { name: 'companies', label: t.shell.companies, short: t.shell.shortCompanies, icon: Building2, inMore: true },
  apps: { name: 'apps', label: t.shell.manageApps, short: t.shell.shortManageApps, icon: LayoutGrid, inMore: true },
  qualifications: { name: 'qualifications', label: t.shell.qualifications, short: t.shell.shortQualifications, icon: Tags, inMore: true },
})

/** The phone bar's columns, by how many sections are in it (none to four): those, and More. */
const phoneColumns = ['grid-cols-1', 'grid-cols-2', 'grid-cols-3', 'grid-cols-4', 'grid-cols-5']

/*
 * Administration's frame, the staff app's in look (@ppe/ui main-nav): a
 * bottom bar on a phone, a rail on a tablet, a sidebar on a desktop. Its
 * sections are the screens the user's permissions open; on a phone, Roles,
 * System, Usage, Settings, Mail Templates, Document Templates, Suppliers, Companies, Manage apps and Qualifications topology are in More, so the bar holds at most four and More. More and the
 * rail and sidebar's foot hold the way back to the staff app, Account (the
 * staff app's) and Sign out. Both apps share one sign-in, so signing in
 * or out here does so there too.
 */
export function App() {
  const { session, status, retry, signOut, passwordPrompt } = useApi()
  // The user's App Launcher tiles, for the Apps entry and the names the Audit log, System and Usage give apps.
  const launcher = useLauncher()
  const severalApps = hasSeveralApps(launcher.mine?.tiles ?? [])
  // The logo goes to App Launcher, for the users its Apps entry is for.
  const launcherLink = severalApps ? { href: launcherHref('/'), label: launcherText().launcherName } : undefined
  useEffect(() => setAppNames(appNames(launcher.mine?.tiles ?? [])), [launcher.mine])
  const { route: asked, navigate } = useRouter()
  const [moreOpen, setMoreOpen] = useState(false)
  const morePanel = useRef<HTMLDivElement>(null)

  // The signed-in user's table density; no one's once signed out.
  useEffect(() => applyDensity(session ? loadDensity(session.userId) : null), [session?.userId])
  // And the sidebar's width, the staff app's choice too (one origin), before the first signed-in paint.
  useLayoutEffect(() => applyNavWidth(session ? loadNavWidth(session.userId) : null), [session?.userId])
  const [navWidth, setNavWidth] = useNavWidth(session?.userId ?? '')

  // More closes when a section is chosen (any navigation) and on Escape.
  useEffect(() => setMoreOpen(false), [asked])
  useEffect(() => {
    if (!moreOpen) return
    morePanel.current?.querySelector<HTMLElement>('a, button')?.focus()
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && setMoreOpen(false)
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [moreOpen])

  if (status === 'starting') return <CheckingSignIn />
  if (status === 'offline') return <Offline onRetry={retry} />
  if (!session) return <SignIn appName={t.common.appName} tagline={t.shell.signInTagline} />

  const route = startRoute(asked, session.can)
  if (!route) return <NotForYou text={{ title: t.shell.notForYouTitle, text: t.shell.notForYou, backToWorkwear: t.shell.backToWorkwear, signOut: t.shell.signOut }} onSignOut={signOut} />
  const all = sections()
  const shown = screens.filter((s) => s.permissions.some(session.can)).map((s) => all[s.name])
  const inBar = shown.filter((s) => !s.inMore)
  const inMore = shown.filter((s) => s.inMore)
  const link = (to: Route) => linkTo(to, navigate)

  return (
    <div className="min-h-dvh md:grid md:grid-cols-[5.5rem_minmax(0,1fr)] sidebar:grid-cols-[15rem_minmax(0,1fr)] narrow:grid-cols-[4rem_minmax(0,1fr)]">
      <a
        href="#main"
        className="sr-only z-50 rounded-md bg-background px-4 py-2 focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:ring-2 focus:ring-ring"
      >
        {t.shell.skipToContent}
      </a>

      <header className="sticky top-0 z-30 border-b border-border bg-background/95 pt-[env(safe-area-inset-top)] backdrop-blur supports-[backdrop-filter]:bg-background/80 md:hidden">
        <div className="flex h-14 items-center px-4">
          <Brand name={t.common.appName} to={launcherLink} />
        </div>
      </header>

      {/* Collapsed (WARE-75), the sidebar's icons name themselves in tooltips (NavTip). */}
      <NavNarrowContext value={navWidth === 'narrow'}>
        <aside className="md:sticky md:top-0 md:flex md:h-dvh md:flex-col md:border-r md:border-border md:bg-sidebar">
          <div className="hidden h-16 shrink-0 items-center justify-center px-3 md:flex sidebar:justify-start sidebar:px-5">
            <Brand name={t.common.appName} to={launcherLink} />
          </div>
          {/* A phone's More panel dims the page, a screen's stuck header (z-40) too; a tap outside closes it. */}
          {moreOpen ? <div aria-hidden className="fixed inset-0 z-[41] bg-black/30 md:hidden" onClick={() => setMoreOpen(false)} /> : null}
          <nav
            aria-label={t.shell.mainNav}
            className={cn(
              'fixed inset-x-0 bottom-0 z-30 grid border-t border-border bg-background/95 pb-[env(safe-area-inset-bottom)] backdrop-blur supports-[backdrop-filter]:bg-background/80',
              // A long press on a tab neither selects its label nor opens a link preview, as in a phone's own apps.
              'max-md:select-none max-md:[-webkit-touch-callout:none]',
              // Above the dimmed page while More is open (cn keeps the later z).
              moreOpen && 'z-[42]',
              phoneColumns[inBar.length],
              // On a short window the sections scroll, so the foot (the way back, Account, Sign out) stays in reach.
              'md:static md:flex md:min-h-0 md:flex-col md:overflow-y-auto md:gap-0.5 md:border-0 sidebar:gap-1 md:bg-transparent md:p-2 md:backdrop-blur-none sidebar:p-3',
            )}
          >
            {shown.map((s) => (
              <NavTip key={s.name} label={s.label}>
                <a
                  {...link(screenRoute(s.name, session.can))}
                  aria-current={route.name === s.name ? 'page' : undefined}
                  className={cn(navItem, s.inMore && 'max-md:hidden')}
                >
                  <span className={navIcon}>
                    <s.icon aria-hidden className="size-5 md:size-4" />
                  </span>
                  <span aria-hidden className={railLabel}>
                    {s.short}
                  </span>
                  <span className="sr-only sidebar:not-sr-only">{s.label}</span>
                </a>
              </NavTip>
            ))}
            <button
              type="button"
              aria-expanded={moreOpen}
              aria-controls="more-sections"
              data-active={moreOpen || inMore.some((s) => s.name === route.name)}
              onClick={() => setMoreOpen((o) => !o)}
              className={cn(navItem, 'cursor-pointer md:hidden')}
            >
              <span className={navIcon}>
                <Ellipsis aria-hidden className="size-5" />
              </span>
              {t.shell.more}
            </button>
            {/* The way back, the account and Sign out: a panel above the tab bar on a phone, the foot of the rail and sidebar. */}
            <div
              id="more-sections"
              ref={morePanel}
              className={cn(
                moreOpen
                  ? 'fixed inset-x-0 bottom-[var(--bottom-nav)] z-30 flex max-h-[70dvh] flex-col gap-1 overflow-y-auto rounded-t-2xl border-t border-border bg-background p-2 shadow-lg'
                  : 'hidden',
                'md:hidden',
              )}
            >
              {inMore.map((s) => (
                <a key={s.name} {...link(screenRoute(s.name, session.can))} aria-current={route.name === s.name ? 'page' : undefined} className={moreItem}>
                  <span className={moreIcon}>
                    <s.icon aria-hidden className="size-5" />
                  </span>
                  {s.label}
                </a>
              ))}
              <FootLinks name={session.name} severalApps={severalApps} onSignOut={signOut} item={moreItem} icon={moreIcon} />
            </div>
          </nav>
          <div className="mt-auto hidden flex-col gap-0.5 border-t border-border p-2 md:flex sidebar:gap-1 sidebar:p-3">
            <FootLinks name={session.name} severalApps={severalApps} onSignOut={signOut} item={navItem} icon={navIcon} />
          </div>
        </aside>
      </NavNarrowContext>

      <main
        id="main"
        tabIndex={-1}
        className="w-full min-w-0 px-4 pt-5 pb-[calc(var(--bottom-nav)+1.5rem)] outline-none md:px-6 md:py-8"
      >
        {/* Each screen's header starts with Collapse sidebar / Expand sidebar, from xl (WARE-75). */}
        <SidebarSwitchContext
          value={
            <SidebarSwitch
              narrow={navWidth === 'narrow'}
              onToggle={() => setNavWidth(navWidth === 'narrow' ? 'full' : 'narrow')}
              text={{ collapse: t.shell.collapseSidebar, expand: t.shell.expandSidebar }}
            />
          }
        >
          {route.name === 'overview' ? <OverviewPage navigate={navigate} /> : null}
          {route.name === 'users' ? <UsersPage route={route} navigate={navigate} /> : null}
          {route.name === 'roles' ? <RolesPage navigate={navigate} /> : null}
          {route.name === 'audit' ? <AuditPage route={route} navigate={navigate} /> : null}
          {route.name === 'security' ? <SecurityPage route={route} navigate={navigate} /> : null}
          {route.name === 'settings' ? <SettingsPage /> : null}
          {route.name === 'mailTemplates' ? <MailTemplatesPage route={route} navigate={navigate} /> : null}
          {route.name === 'documentTemplates' ? <DocumentTemplatesPage route={route} navigate={navigate} /> : null}
          {route.name === 'suppliers' ? <SuppliersPage navigate={navigate} /> : null}
          {route.name === 'companies' ? <CompaniesPage navigate={navigate} /> : null}
          {route.name === 'apps' ? <AppsPage route={route} navigate={navigate} /> : null}
          {route.name === 'system' ? <SystemPage route={route} navigate={navigate} /> : null}
          {route.name === 'usage' ? <UsagePage navigate={navigate} /> : null}
        {route.name === 'qualifications' ? <QualificationsPage route={route} navigate={navigate} /> : null}
        </SidebarSwitchContext>
      </main>
      <ConfirmPassword prompt={passwordPrompt} />
    </div>
  )
}

/** App Launcher (for users with more than one app), back to the staff app, the account (the staff app's Account) and Sign out. */
function FootLinks({ name, severalApps, onSignOut, item, icon }: { name: string; severalApps: boolean; onSignOut: () => void; item: string; icon: string }) {
  const phoneRow = item === moreItem
  return (
    <>
      {severalApps ? (
        <NavTip label={launcherText().apps}>
          <a href={launcherHref('/')} title={launcherText().apps} className={item}>
            <span className={icon}>
              <Grip aria-hidden className="size-5 md:size-4" />
            </span>
            <span aria-hidden className={cn(railTip, 'sidebar:hidden', phoneRow && 'max-md:hidden')}>
              {launcherText().apps}
            </span>
            <span className={cn('sr-only sidebar:not-sr-only', phoneRow && 'max-md:not-sr-only')}>{launcherText().apps}</span>
          </a>
        </NavTip>
      ) : null}
      <NavTip label={t.shell.workwear}>
        <a href={staffHref('/')} title={t.shell.workwear} className={item}>
          <span className={icon}>
            <ArrowLeft aria-hidden className="size-5 md:size-4" />
          </span>
          <span aria-hidden className={cn(railTip, 'sidebar:hidden', phoneRow && 'max-md:hidden')}>
            {t.shell.shortWorkwear}
          </span>
          <span className={cn('sr-only sidebar:not-sr-only', phoneRow && 'max-md:not-sr-only')}>{t.shell.workwear}</span>
        </a>
      </NavTip>
      <NavTip label={t.shell.accountAndPassword}>
        <a href={staffHref('/account')} title={t.shell.accountAndPassword} className={item}>
          <span className={icon}>
            <UserRound aria-hidden className="size-5 md:size-4" />
          </span>
          <span className={cn(railTip, 'sidebar:hidden', phoneRow && 'max-md:hidden')}>{t.shell.shortAccount}</span>
          <span className={cn('hidden truncate sidebar:inline', phoneRow && 'max-md:inline')}>{name}</span>
        </a>
      </NavTip>
      <NavTip label={t.shell.signOut}>
        <button type="button" onClick={onSignOut} className={cn(item, 'w-full cursor-pointer')}>
          <span className={icon}>
            <LogOut aria-hidden className="size-5 md:size-4" />
          </span>
          <span className={railTip}>{t.shell.signOut}</span>
        </button>
      </NavTip>
    </>
  )
}

/** A signed-in user whose roles open none of Administration's screens. */