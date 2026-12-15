import type { Permission } from '@ppe/api-client'
import { CheckingSignIn, ConfirmPassword, Offline, SignIn, applyDensity, applyNavWidth, canAdminister, loadDensity, loadNavWidth, useApi, useNavWidth } from '@ppe/app-shell'
import { setAppNames } from '@ppe/audit'
import { appName, appNames, hasSeveralApps, launcherText, useLauncher } from '@ppe/launcher'
import { adminHref, launcherHref } from '@ppe/routing'
import { FormSheet } from '@ppe/ui/components/form-sheet'
import { Brand, NavFlyout, NavNarrowContext, NavTip, moreIcon, moreItem, moreSubList, navFlyoutItem, navIcon, navItem, navSubItem, navSubList, railLabel, railTip } from '@ppe/ui/components/main-nav'
import { Loading } from '@ppe/ui/components/states'
import { useRememberedOpen } from '@ppe/ui/lib/remembered-open'
import { useLoad } from '@ppe/ui/lib/use-load'
import { cn } from '@ppe/ui/lib/utils'
import { SidebarSwitch, SidebarSwitchContext } from '@ppe/ui/components/sidebar-switch'
import { linkVariants } from '@ppe/ui/components/link'
import { Kbd } from '@ppe/ui/components/kbd'
import { BookOpen, Boxes, ChevronDown, ClipboardList, Ellipsis, Grip, History as HistoryIcon, Keyboard, FileText, LayoutDashboard, Link2, LogOut, Package, Plus, RotateCcw, Search, ShieldCheck, Shirt, UserRound, Users } from 'lucide-react'
import { Fragment, type ReactNode, Suspense, lazy, useEffect, useId, useLayoutEffect, useRef, useState } from 'react'

import { CommandPalette, type PaletteApp, type PaletteSection } from '@/components/command-palette'
import { t } from '@/i18n'
import { useOpenKey } from '@/lib/open-sections'
import { type EmployeeTab } from '@/lib/employee-page'
import { type Route, cameFrom, canGoBack, employeePageTab, kept, linkTo, startRoute, useRouter } from '@/lib/router'
import { type GoTarget, shortcutList, useShortcuts } from '@/lib/shortcuts'
import { seesVault } from '@/lib/vault'
import { draftLineCount } from '@/lib/working-order'

import { Account } from './routes/account'
import { AssetPage } from './routes/asset'
import { AssetFormPage } from './routes/asset-form'
import { Assets } from './routes/assets'
import { Catalogue } from './routes/catalogue'
import { ConfirmPage } from './routes/confirm'
import { CreateOrder } from './routes/create-order'
import { Dashboard } from './routes/dashboard'
import { EmployeeDashboard } from './routes/employee-dashboard'
import { EmployeeDetail } from './routes/employee'
import { Employees } from './routes/employees'
import { History } from './routes/history'
import { ItemSets } from './routes/item-sets'
import { Vault } from './routes/vault'
import { ManagerDashboard } from './routes/manager-dashboard'
import { RecordPage } from './routes/record'
import { Replacements } from './routes/replacements'
import { SharedPage } from './routes/shared'
import { SharedLinks } from './routes/shared-links'

// The guide's text in three languages is read rarely: its own chunk, loaded when Help opens.
const Help = lazy(() => import('./routes/help').then((m) => ({ default: m.Help })))

interface Tab {
  route: Route
  label: string
  short: string
  icon: typeof Users
  /** The section's own screens, listed under it in the sidebar and the phone's More panel; its link opens the first. */
  screens?: { route: Route; label: string }[]
}

/** The everyday sections, in the language in use (so built on each render, never at import). */
const tabs = (can: (p: Permission) => boolean): Tab[] => [
  { route: { name: 'createOrder' }, label: t.shell.createOrder, short: t.shell.shortOrder, icon: ClipboardList },
  { route: { name: 'history' }, label: t.shell.history, short: t.shell.shortHistory, icon: HistoryIcon },
  { route: { name: 'employees' }, label: t.shell.employees, short: t.shell.shortEmployees, icon: Users },
  // Company Assets lists the registers its user may see: SIM Cards with See SIM Cards (sim_cards.read),
  // Equipment with the Equipment Assignments role (equipment.read); with one, the section is that one, with no list.
  ...(can('asset.sim.read') || can('asset.equipment.read')
    ? [
        {
          route: { name: can('asset.sim.read') ? 'simCards' : 'equipment' },
          label: t.shell.companyAssets,
          short: t.shell.shortAssets,
          icon: Boxes,
          ...(can('asset.sim.read') && can('asset.equipment.read')
            ? {
                screens: [
                  { route: { name: 'simCards' }, label: t.assets.simCards },
                  { route: { name: 'equipment' }, label: t.assets.equipment },
                ],
              }
            : {}),
        } satisfies Tab,
      ]
    : []),
  // Document Vault (ADR 0008): its readers', and Personnel files' readers', who find ID documents there (seesVault).
  ...(seesVault(can) ? [{ route: { name: 'vault' }, label: t.shell.vault, short: t.shell.shortVault, icon: FileText } satisfies Tab] : []),
  { route: { name: 'catalogue' }, label: t.shell.catalogue, short: t.shell.shortCatalogue, icon: Shirt },
  // Item Sets take See Item Sets (item_sets.read); Create Order offers the active ones to everyone.
  ...(can('catalogue.item_set.read') ? [{ route: { name: 'itemSets' }, label: t.shell.itemSets, short: t.shell.shortItemSets, icon: Package } satisfies Tab] : []),
]
/**
 * The sections the desktop sidebar lists under Workwear, which shows or hides them;
 * the bar, More and the rail keep them as sections of their own.
 */
const workwearSections: Route['name'][] = ['history', 'catalogue', 'itemSets']
/** The section the desktop sidebar lists below Company Assets; the bar and the rail keep it in its place. */
const belowAssets: Route['name'] = 'employees'
/** A start screen's tab: the Dashboard for administrators, managers and the employee role alike. */
const homeTab = (name: 'dashboard' | 'managerDashboard' | 'employeeDashboard'): Tab => ({
  route: { name },
  label: t.shell.dashboard,
  short: t.shell.shortDashboard,
  icon: LayoutDashboard,
})
/**
 * A record belongs to Orders (History in the code), an employee to Employees
 * and an item to Item Catalogue, so those stay the current section; so does
 * a user's one Dashboard tab for another role's dashboard opened from it.
 */
function isCurrent(current: Route['name'], tab: Route['name']): boolean {
  return (
    current === tab ||
    (current === 'record' && tab === 'history') ||
    // Shared Links is reached from Employees (its ⋯ and Share Link): the section stays current.
    ((current === 'employee' || current === 'employeePage' || current === 'sharedLinks') && tab === 'employees') ||
    // Company Assets' link is the SIM cards'; Equipment and an asset's page are in the section too.
    ((current === 'equipment' || current === 'asset' || current === 'assetForm') && tab === 'simCards') ||
    (current === 'managerDashboard' && tab === 'dashboard') ||
    (current === 'employeeDashboard' && (tab === 'dashboard' || tab === 'managerDashboard')) ||
    // Replacements due is opened from a dashboard: the user's one Dashboard tab stays current.
    (current === 'replacements' && (tab === 'dashboard' || tab === 'managerDashboard' || tab === 'employeeDashboard'))
  )
}

/** The phone tab bar holds this many sections; the rest, the account and Sign out are under More. */
const phoneTabs = 4
/**
 * Where the phone bar puts the other sections: Create Order is the raised
 * button in the middle (order 3) and More is last, so the rail and sidebar
 * keep the one order of the markup.
 */
const phoneOrder = ['max-md:order-1', 'max-md:order-2', 'max-md:order-4', 'max-md:order-5']

export function App() {
  const { session, status, retry, signOut, client, passwordPrompt } = useApi()
  // The user's App Launcher tiles, for the Apps entry and ⌘K, and the names Changes give apps.
  const launcher = useLauncher()
  useEffect(() => setAppNames(appNames(launcher.mine?.tiles ?? [])), [launcher.mine])
  const { route: asked, navigate } = useRouter()
  const [moreOpen, setMoreOpen] = useState(false)
  const [paletteOpen, setPaletteOpen] = useState(false)
  const [helpOpen, setHelpOpen] = useState(false)
  const morePanel = useRef<HTMLDivElement>(null)
  // Orders waiting for the employee's confirmation, as a count on History;
  // refreshed on every navigation, so it follows Mark as Ordered and confirmations.
  const awaiting = useLoad(
    () => (session ? client.orders.list({ status: 'ORDERED', page_size: 1 }).then((p) => p.total) : Promise.resolve(0)),
    [asked, session],
  )

  // "G then a letter" goes to a section the user has; D is their start screen.
  const goTo: Record<GoTarget, Route> = {
    d: { name: 'home' },
    o: { name: 'createOrder' },
    h: { name: 'history' },
    e: { name: 'employees' },
    a: { name: 'simCards' },
    c: { name: 'catalogue' },
    s: { name: 'itemSets' },
    u: { name: 'administration', path: '/users' },
  }
  useShortcuts(
    {
      palette: () => setPaletteOpen(true),
      // The screen's own search or Add Item field; the palette where there is none.
      search: () => {
        const field = document.querySelector<HTMLElement>('[data-shortcut=search]')
        if (!field) return setPaletteOpen(true)
        // Into view by scroll-padding, so it never lands under the screen's stuck header.
        field.focus({ preventScroll: true })
        field.scrollIntoView({ block: 'nearest' })
      },
      newOrder: () => navigate({ name: 'createOrder' }),
      go: (k) => {
        if ((k !== 'u' || session?.can('identity.user.write')) && (k !== 's' || session?.can('catalogue.item_set.read'))) navigate(goTo[k])
      },
      help: () => setHelpOpen(true),
    },
    session !== null,
  )

  // The signed-in user's table density; no one's once signed out.
  useEffect(() => applyDensity(session ? loadDensity(session.userId) : null), [session?.userId])
  // And the sidebar's width, before the first signed-in paint so it does not jump.
  useLayoutEffect(() => applyNavWidth(session ? loadNavWidth(session.userId) : null), [session?.userId])
  const [navWidth, setNavWidth] = useNavWidth(session?.userId ?? '')

  // More closes when a section is chosen (any navigation) and on Escape.
  useEffect(() => setMoreOpen(false), [asked])
  // Users, Settings and Backups are Administration's: links and G then U go there.
  useEffect(() => {
    if (asked.name === 'administration') window.location.replace(adminHref(asked.path))
  }, [asked])
  useEffect(() => {
    if (!moreOpen) return
    morePanel.current?.querySelector<HTMLElement>('a, button')?.focus()
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && setMoreOpen(false)
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [moreOpen])

  // The public confirmation page is checked before the session gate: its
  // visitor is an employee with a link, not a signed-in user.
  if (asked.name === 'confirm') return <ConfirmPage token={asked.token} />
  // So is a shared link's page (WARE-51): whoever has the link, signed in or not.
  if (asked.name === 'shared') return <SharedPage token={asked.token} />
  // A screen that moved to Administration: the effect above sends the browser there.
  if (asked.name === 'administration') return <CheckingSignIn />
  // The refresh cookie answers whether this browser is signed in; until then, neither the app nor Sign in.
  if (status === 'starting') return <CheckingSignIn />
  if (status === 'offline') return <Offline onRetry={retry} />
  if (!session) return <SignIn appName={t.common.appName} tagline={t.shell.signInTagline} />
  const route = startRoute(asked, session.can)
  // Administration's link, for users who may open one of its screens.
  const administration = canAdminister(session)
  // App Launcher's link, and the other apps in ⌘K, for users with more than one app (ADR 0006).
  const apps = launcher.mine?.tiles ?? []
  const severalApps = hasSeveralApps(apps)
  // The logo goes to App Launcher too, for the same users.
  const launcherLink = severalApps ? { href: launcherHref('/'), label: launcherText().launcherName } : undefined
  const otherApps: PaletteApp[] = severalApps
    ? [
        { key: 'launcher', label: launcherText().launcherName, href: launcherHref('/') },
        ...apps
          .filter((a) => a.kind === 'app' && a.slug !== 'workwear')
          .map((a) => ({ key: a.slug, label: appName(a), href: a.url, newTab: a.tier === 'linked' })),
      ]
    : []
  const home = startRoute({ name: 'home' }, session.can)
  const shownTabs = [
    ...(home.name === 'dashboard' || home.name === 'managerDashboard' || home.name === 'employeeDashboard' ? [homeTab(home.name)] : []),
    ...tabs(session.can),
  ]

  const sections: PaletteSection[] = [
    // A section with screens of its own is each of them in the palette.
    ...shownTabs.flatMap((tab) => (tab.screens ?? [tab]).map((s) => ({ route: s.route, label: s.label, icon: tab.icon }))),
    { route: { name: 'replacements' }, label: t.shell.replacements, icon: RotateCcw },
    { route: { name: 'sharedLinks' }, label: t.shares.title, icon: Link2 },
    { route: { name: 'account' }, label: t.shell.accountAndPassword, icon: UserRound },
    { route: { name: 'help' }, label: t.shell.userGuide, icon: BookOpen },
  ]
  const primary = shownTabs.slice(0, phoneTabs)
  const more = shownTabs.slice(phoneTabs)
  const moreCurrent = route.name === 'account' || more.some((tab) => isCurrent(route.name, tab.route.name))
  const waiting = awaiting.data ?? 0
  // The saved draft's lines, read again on every render (each navigation among them): the New order button shows them.
  const draftLines = draftLineCount(session.userId)
  let placed = 0

  const link = (to: Route) => linkTo(to, navigate)
  const sidebarSwitch = (
    <SidebarSwitch
      narrow={navWidth === 'narrow'}
      onToggle={() => setNavWidth(navWidth === 'narrow' ? 'full' : 'narrow')}
      text={{ collapse: t.shell.collapseSidebar, expand: t.shell.expandSidebar }}
    />
  )
  const workwear = shownTabs.filter((tab) => workwearSections.includes(tab.route.name))
  const workwearCurrent = workwear.find((tab) => isCurrent(route.name, tab.route.name))
  const movedDown = shownTabs.find((tab) => tab.route.name === belowAssets)
  /**
   * A section's link, and in the rail (and under More, the phone's More panel) the screens listed under it.
   * The sidebar shows a section with screens, and Workwear in the place of its first section, as a SidebarGroup instead (sidebar:hidden),
   * and Employees below Company Assets.
   */
  const section = (tab: Tab, props: Omit<Parameters<typeof NavLink>[0], 'tab' | 'current' | 'link'> = {}, subList = navSubList) => {
    const current = isCurrent(route.name, tab.route.name)
    const screen = tab.screens?.find((s) => s.route.name === route.name)
    return (
      <Fragment key={tab.route.name}>
        {tab === workwear[0] ? (
          <SidebarGroup
            id="workwear"
            label={t.shell.workwear}
            icon={Shirt}
            current={workwearCurrent !== undefined}
            screens={workwear.map((w) => ({
              route: w.route,
              label: w.label,
              current: w === workwearCurrent,
              badge: w.route.name === 'history' ? waiting : 0,
            }))}
            link={link}
          />
        ) : null}
        {tab.screens ? (
          <SidebarGroup
            id={tab.route.name}
            label={tab.label}
            icon={tab.icon}
            current={current}
            screens={tab.screens.map((s) => ({ route: s.route, label: s.label, current: s === screen }))}
            link={link}
          />
        ) : null}
        <NavLink
          tab={tab}
          current={screen ? 'section' : current}
          link={link}
          flyout={tab.screens?.map((s) => (
            <a key={s.route.name} {...link(s.route)} aria-current={s === screen ? 'page' : undefined} className={navFlyoutItem}>
              {s.label}
            </a>
          ))}
          {...props}
          className={cn(props.className, (workwear.includes(tab) || tab.screens || tab === movedDown) && 'sidebar:hidden')}
        />
        {tab.screens ? (
          <div className={cn(subList, 'sidebar:hidden')}>
            {tab.screens.map((s) => (
              <a key={s.route.name} {...link(s.route)} aria-current={s === screen ? 'page' : undefined} className={navSubItem}>
                {s.label}
              </a>
            ))}
          </div>
        ) : null}
        {tab.route.name === 'simCards' && movedDown ? (
          <div className="hidden sidebar:contents">
            <NavLink tab={movedDown} current={isCurrent(route.name, movedDown.route.name)} link={link} />
          </div>
        ) : null}
      </Fragment>
    )
  }
  /** Back to where the user came from inside the app, else to the given screen (a shared or bookmarked link). */
  const back = (fallback: Route) => () => (canGoBack() ? window.history.back() : navigate(fallback))
  // The employee's page goes back where its link was (an order: "WE-000010"), named by it; opened
  // directly or from ⌘K, which names no place, to Employees. Its words and where it goes always agree.
  // Each tab chosen on it is a history entry (Back returns to the tab before), counted in tabSteps,
  // so its own way back steps over them all at once.
  const employeePage = (r: Extract<Route, { name: 'employeePage' }>) => {
    const from = cameFrom()
    const steps = Number(kept('tabSteps') ?? 0)
    const back =
      from && canGoBack()
        ? { label: from, onBack: () => window.history.go(-(steps + 1)) }
        : { label: t.employees.title, onBack: () => navigate({ name: 'employees' }) }
    const onTab = (tab: EmployeeTab) => {
      if (tab === (employeePageTab(r) ?? 'overview')) return
      navigate({ name: 'employeePage', id: r.id, ...(from ? { from } : {}), ...(tab === 'overview' ? {} : { tab }) }, { scroll: false, keep: { tabSteps: steps + 1 } })
    }
    return { page: true as const, back, tab: employeePageTab(r), onTab, editSizes: r.edit === 'sizes' }
  }

  // No grid in print: the navigation is hidden there, and the page would fall into its narrow column.
  return (
    <div className="min-h-dvh md:grid md:grid-cols-[5.5rem_minmax(0,1fr)] sidebar:grid-cols-[15rem_minmax(0,1fr)] narrow:grid-cols-[4rem_minmax(0,1fr)] print:block">
      <a
        href="#main"
        className="sr-only z-50 rounded-md bg-background px-4 py-2 focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:ring-2 focus:ring-ring"
      >
        {t.shell.skipToContent}
      </a>

      <header className="sticky top-0 z-30 border-b border-border bg-background/95 pt-[env(safe-area-inset-top)] backdrop-blur supports-[backdrop-filter]:bg-background/80 md:hidden print:hidden">
        <div className="flex h-14 items-center px-4">
          <Brand name={t.common.appName} to={launcherLink} />
        </div>
      </header>

      {/* Collapsed (WARE-75), the sidebar's icons name themselves in tooltips (NavTip, NavFlyout). */}
      <NavNarrowContext value={navWidth === 'narrow'}>
        <aside className="print:hidden md:sticky md:top-0 md:flex md:h-dvh md:flex-col md:border-r md:border-border md:bg-sidebar">
          <div className="hidden h-16 shrink-0 items-center justify-center px-3 md:flex sidebar:justify-start sidebar:px-5">
            <Brand name={t.common.appName} to={launcherLink} />
          </div>
          {/* The palette's way in for the mouse: an icon in the rail, a search field look in the sidebar. */}
          <div className="hidden px-2 pb-1 md:block sidebar:px-3">
            <NavTip label={t.common.search}>
              <button
                type="button"
                onClick={() => setPaletteOpen(true)}
                className={cn(
                  navItem,
                  'w-full cursor-pointer sidebar:justify-between sidebar:border sidebar:border-border sidebar:bg-background sidebar:py-2 sidebar:text-muted-foreground sidebar:hover:bg-background',
                )}
              >
                <span className={navIcon}>
                  <Search aria-hidden className="size-5 md:size-4" />
                </span>
                <span className="sidebar:hidden narrow:hidden">{t.common.search}</span>
                <span className="hidden flex-1 text-left sidebar:inline">{t.shell.searchEllipsis}</span>
                <Kbd size="tiny" className="hidden sidebar:inline">⌘K</Kbd>
              </button>
            </NavTip>
          </div>
          {/* A phone's More panel dims the page, a screen's stuck header (z-40) too; a tap outside closes it. */}
          {moreOpen ? <div aria-hidden className="fixed inset-0 z-[41] bg-black/30 md:hidden" onClick={() => setMoreOpen(false)} /> : null}
          <nav
            aria-label={t.shell.mainNav}
            className={cn(
              'fixed inset-x-0 bottom-0 z-30 grid grid-cols-5 border-t border-border bg-background/95 pb-[env(safe-area-inset-bottom)] backdrop-blur supports-[backdrop-filter]:bg-background/80',
              // A long press on a tab neither selects its label nor opens a link preview, as in a phone's own apps.
              'max-md:select-none max-md:[-webkit-touch-callout:none]',
              // Above the dimmed page while More is open (cn keeps the later z).
              moreOpen && 'z-[42]',
              // On a short window the sections scroll, so the foot (Help, Account, Sign out) stays in reach.
              'md:static md:flex md:min-h-0 md:flex-col md:gap-0.5 md:overflow-y-auto sidebar:gap-1 md:border-0 md:bg-transparent md:p-2 md:backdrop-blur-none sidebar:p-3',
            )}
          >
            {/* The rail and sidebar's New order, above Dashboard; on a phone it is the raised button in the middle of the bar. */}
            <NavLink
              tab={{ route: { name: 'createOrder' }, label: t.shell.newOrderButton, short: t.shell.newOrderButton, icon: Plus }}
              current={route.name === 'createOrder'}
              link={link}
              className="max-md:hidden"
            />
            {primary.map((tab) =>
              tab.route.name === 'createOrder' ? (
                <NewOrderLink key={tab.route.name} tab={tab} current={isCurrent(route.name, tab.route.name)} link={link} draftLines={draftLines} />
              ) : (
                section(tab, { badge: tab.route.name === 'history' ? waiting : 0, className: phoneOrder[placed++] })
              ),
            )}
            <button
              type="button"
              aria-expanded={moreOpen}
              aria-controls="more-sections"
              data-active={moreOpen || moreCurrent}
              onClick={() => setMoreOpen((o) => !o)}
              className={cn(navItem, 'cursor-pointer max-md:order-5 md:hidden')}
            >
              <span className={navIcon}>
                <Ellipsis aria-hidden className="size-5" />
              </span>
              {t.shell.more}
            </button>
            {/*
              The rest of the sections: a panel above the tab bar on a phone,
              opened by More; from md they flow on in the rail and sidebar.
            */}
            <div
              id="more-sections"
              ref={morePanel}
              className={cn(
                moreOpen
                  ? 'fixed inset-x-0 bottom-[var(--bottom-nav)] z-30 flex max-h-[70dvh] flex-col gap-1 overflow-y-auto rounded-t-2xl border-t border-border bg-background p-2 shadow-lg'
                  : 'hidden',
                'md:contents',
              )}
            >
              <button
                type="button"
                onClick={() => {
                  setMoreOpen(false)
                  setPaletteOpen(true)
                }}
                className={cn(moreItem, 'w-full cursor-pointer md:hidden')}
              >
                <span className={moreIcon}>
                  <Search aria-hidden className="size-5" />
                </span>
                {t.common.search}
              </button>
              {more.map((tab) => section(tab, { item: moreItem, icon: moreIcon }, moreSubList))}
              {/* The rail and sidebar show the account and Sign out at their foot instead. */}
              <div className="mt-1 flex flex-col gap-1 border-t border-border pt-1 md:hidden">
                {severalApps ? (
                  <a href={launcherHref('/')} className={moreItem}>
                    <span className={moreIcon}>
                      <Grip aria-hidden className="size-5" />
                    </span>
                    {launcherText().apps}
                  </a>
                ) : null}
                {administration ? (
                  <a href={adminHref('/')} className={moreItem}>
                    <span className={moreIcon}>
                      <ShieldCheck aria-hidden className="size-5" />
                    </span>
                    {t.shell.administration}
                  </a>
                ) : null}
                <a {...link({ name: 'help' })} aria-current={route.name === 'help' ? 'page' : undefined} className={moreItem}>
                  <span className={moreIcon}>
                    <BookOpen aria-hidden className="size-5" />
                  </span>
                  {t.shell.help}
                </a>
                <a {...link({ name: 'account' })} aria-current={route.name === 'account' ? 'page' : undefined} className={moreItem}>
                  <span className={moreIcon}>
                    <UserRound aria-hidden className="size-5" />
                  </span>
                  <span className="flex min-w-0 flex-col items-start leading-tight">
                    <span className="truncate">{session.name}</span>
                    <span className="text-xs font-normal text-muted-foreground">{t.shell.accountAndPassword}</span>
                  </span>
                </a>
                <button type="button" onClick={signOut} className={cn(moreItem, 'w-full cursor-pointer')}>
                  <span className={moreIcon}>
                    <LogOut aria-hidden className="size-5" />
                  </span>
                  {t.shell.signOut}
                </button>
              </div>
            </div>
          </nav>
          <div className="mt-auto hidden flex-col gap-0.5 border-t border-border p-2 md:flex sidebar:gap-1 sidebar:p-3">
            {severalApps ? (
              <NavTip label={launcherText().apps}>
                <a href={launcherHref('/')} title={launcherText().apps} className={navItem}>
                  <span className={navIcon}>
                    <Grip aria-hidden className="size-5 md:size-4" />
                  </span>
                  <span className={railTip}>{launcherText().apps}</span>
                </a>
              </NavTip>
            ) : null}
            {administration ? (
              <NavTip label={t.shell.administration}>
                <a href={adminHref('/')} title={t.shell.administration} className={navItem}>
                  <span className={navIcon}>
                    <ShieldCheck aria-hidden className="size-5 md:size-4" />
                  </span>
                  <span aria-hidden className={cn(railTip, 'sidebar:hidden')}>
                    {t.shell.shortAdministration}
                  </span>
                  <span className="sr-only sidebar:not-sr-only">{t.shell.administration}</span>
                </a>
              </NavTip>
            ) : null}
            <NavTip label={t.shell.help}>
              <a {...link({ name: 'help' })} aria-current={route.name === 'help' ? 'page' : undefined} title={t.shell.userGuide} className={navItem}>
                <span className={navIcon}>
                  <BookOpen aria-hidden className="size-5 md:size-4" />
                </span>
                <span className={railTip}>{t.shell.help}</span>
              </a>
            </NavTip>
            <NavTip label={t.shell.keyboardShortcuts}>
              <button type="button" onClick={() => setHelpOpen(true)} className={cn(navItem, 'w-full cursor-pointer pointer-coarse:hidden')}>
                <span className={navIcon}>
                  <Keyboard aria-hidden className="size-5 md:size-4" />
                </span>
                <span className={cn(railTip, 'sidebar:hidden')}>{t.shell.shortKeys}</span>
                <span className="hidden sidebar:inline">{t.shell.keyboardShortcuts}</span>
              </button>
            </NavTip>
            <NavTip label={t.shell.accountAndPassword}>
              <a
                {...link({ name: 'account' })}
                aria-current={route.name === 'account' ? 'page' : undefined}
                title={t.shell.accountAndPassword}
                className={navItem}
              >
                <span className={navIcon}>
                  <UserRound aria-hidden className="size-5 md:size-4" />
                </span>
                <span className={cn(railTip, 'sidebar:hidden')}>{t.shell.shortAccount}</span>
                <span className="hidden truncate sidebar:inline">{session.name}</span>
              </a>
            </NavTip>
            <NavTip label={t.shell.signOut}>
              <button type="button" onClick={signOut} className={cn(navItem, 'w-full cursor-pointer')}>
                <span className={navIcon}>
                  <LogOut aria-hidden className="size-5 md:size-4" />
                </span>
                <span className={railTip}>{t.shell.signOut}</span>
              </button>
            </NavTip>
          </div>
        </aside>
      </NavNarrowContext>

      <main
        id="main"
        tabIndex={-1}
        className={cn(
          'w-full min-w-0 px-4 pt-5 pb-[calc(var(--bottom-nav)+1.5rem)] outline-none',
          'md:px-6 md:py-8 print:p-0',
        )}
      >
        {/* Each screen's header starts with Collapse sidebar / Expand sidebar, from xl (WARE-75). */}
        <SidebarSwitchContext value={sidebarSwitch}>
          {route.name === 'dashboard' ? <Dashboard navigate={navigate} /> : null}
          {route.name === 'managerDashboard' ? <ManagerDashboard navigate={navigate} /> : null}
          {route.name === 'employeeDashboard' ? <EmployeeDashboard navigate={navigate} /> : null}
          {route.name === 'createOrder' ? <CreateOrder prefill={route.prefill} navigate={navigate} /> : null}
          {/* One element for the list and an open employee, so the list keeps its search and tab behind her. */}
          {route.name === 'employees' || route.name === 'employee' ? (
            <Employees missing={route.name === 'employees' && (route.missing ?? false)} selected={route.name === 'employee' ? route.id : undefined} navigate={navigate} />
          ) : null}
          {route.name === 'employeePage' ? <EmployeeDetail key={route.id} id={route.id} place={employeePage(route)} navigate={navigate} /> : null}
          {route.name === 'simCards' || route.name === 'equipment' ? (
            // startRoute has already sent anyone from a register they may not see (equipment.read, sim_cards.read).
            <Assets
              key={`${route.name}-${route.tile ?? 'all'}`}
              kind={route.name === 'equipment' ? 'EQUIPMENT' : 'SIM'}
              tile={route.tile}
              asset={route.asset}
              navigate={navigate}
            />
          ) : null}
          {route.name === 'asset' ? (
            <AssetPage key={route.id} id={route.id} navigate={navigate} onBack={(kind) => back({ name: kind === 'EQUIPMENT' ? 'equipment' : 'simCards' })()} />
          ) : null}
          {route.name === 'assetForm' ? (
            <AssetFormPage
              id={route.id}
              assignment={route.assignment}
              draft={route.draft}
              autoPrint={route.print ?? false}
              onBack={back({ name: 'asset', id: route.id })}
            />
          ) : null}
          {route.name === 'catalogue' ? <Catalogue item={route.item} status={route.status} navigate={navigate} /> : null}
          {route.name === 'itemSets' ? <ItemSets navigate={navigate} /> : null}
          {route.name === 'vault' ? <Vault selected={route.document} navigate={navigate} /> : null}
          {route.name === 'replacements' ? <Replacements navigate={navigate} onBack={back({ name: 'home' })} /> : null}
          {route.name === 'sharedLinks' ? <SharedLinks navigate={navigate} /> : null}
          {route.name === 'account' ? <Account onSignOut={signOut} /> : null}
          {route.name === 'help' ? (
            <Suspense fallback={<Loading />}>
              <Help />
            </Suspense>
          ) : null}
          {route.name === 'history' ? (
            <History
              selected={route.order}
              status={route.status}
              navigate={navigate}
              onOpenRecord={(id, print) => navigate({ name: 'record', id, print })}
            />
          ) : null}
          {route.name === 'record' ? (
            <RecordPage id={route.id} autoPrint={route.print ?? false} onBack={back({ name: 'history' })} />
          ) : null}
        </SidebarSwitchContext>
      </main>
      <ConfirmPassword prompt={passwordPrompt} />
      <CommandPalette open={paletteOpen} sections={sections} apps={otherApps} userId={session.userId} onClose={() => setPaletteOpen(false)} navigate={navigate} />
      <FormSheet
        open={helpOpen}
        onClose={() => setHelpOpen(false)}
        title={t.shell.keyboardShortcuts}
        description={t.shell.shortcutsHint}
        footer={
          <a
            {...link({ name: 'help' })}
            onClick={(e) => {
              setHelpOpen(false)
              link({ name: 'help' }).onClick(e)
            }}
            className={linkVariants({ weight: 'medium', className: 'inline-flex items-center gap-2 text-sm' })}
          >
            <BookOpen aria-hidden className="size-4" />
            {t.shell.userGuide}
          </a>
        }
      >
        <dl className="grid gap-x-6 gap-y-3 text-sm sm:grid-cols-[auto_1fr]">
          {shortcutList().map((s) => (
            <div key={s.keys} className="contents">
              <dt>
                <Kbd size="chip">{s.keys}</Kbd>
              </dt>
              <dd className="text-muted-foreground max-sm:mb-2">{s.does}</dd>
            </div>
          ))}
        </dl>
      </FormSheet>
    </div>
  )
}

/** One section's link: icon, a short label in the tab bar and rail, the full label in the sidebar. */
function NavLink({
  tab: { route: r, label, short, icon: Icon },
  current,
  link,
  badge = 0,
  item = navItem,
  icon = navIcon,
  className,
  flyout,
}: {
  tab: Tab
  /** section: the page is one of the screens listed under it. */
  current: boolean | 'section'
  link: (to: Route) => ReturnType<typeof linkTo>
  /** A count beside the icon, such as orders waiting; 0 shows none. */
  badge?: number
  item?: string
  icon?: string
  /** Placement, such as the phone bar's order. */
  className?: string | undefined
  /** A section's own screens' links, the collapsed sidebar's flyout beside it. */
  flyout?: ReactNode
}) {
  const anchor = (
    <a {...link(r)} aria-current={current === 'section' ? 'true' : current ? 'page' : undefined} className={cn(item, className)}>
      <span className={cn(icon, 'relative')}>
        <Icon aria-hidden className="size-5 md:size-4" />
        {/* On the icon in the tab bar and rail; at the end of the row in the sidebar. */}
        {badge > 0 ? <Count n={badge} className="absolute -top-1 left-[calc(50%+0.25rem)] sidebar:hidden" /> : null}
      </span>
      <span aria-hidden className={cn(railLabel, item === moreItem && 'max-md:hidden')}>
        {short}
      </span>
      <span className={cn('sr-only sidebar:not-sr-only', item === moreItem && 'max-md:not-sr-only')}>{label}</span>
      {badge > 0 ? (
        <>
          <Count n={badge} className="ml-auto hidden sidebar:block" />
          <span className="sr-only"> {t.shell.waiting(badge)}</span>
        </>
      ) : null}
    </a>
  )
  return flyout ? (
    <NavFlyout label={label} screens={flyout}>
      {anchor}
    </NavFlyout>
  ) : (
    <NavTip label={label}>{anchor}</NavTip>
  )
}

/**
 * A section in the desktop sidebar with its screens listed under it (Workwear,
 * Company Assets): a click on its row shows or hides the list, remembered per
 * user on this device; open at first. It opens no screen itself: the screens
 * listed under it do. Closed, its row is highlighted while it is the current
 * section, and shows the count its screens show (Orders' waiting, under Workwear). Below xl it is not shown: the bar, More and the rail list the screens themselves.
 */
function SidebarGroup({
  id,
  label,
  icon: Icon,
  current,
  screens,
  link,
}: {
  /** Part of the storage key. */
  id: string
  label: string
  icon: typeof Users
  current: boolean
  screens: { route: Route; label: string; current: boolean; badge?: number }[]
  link: (to: Route) => ReturnType<typeof linkTo>
}) {
  const [open, setOpen] = useRememberedOpen(useOpenKey(`nav.${id}`), true)
  const listId = useId()
  const hiddenBadge = screens.reduce((n, s) => n + (s.badge ?? 0), 0)
  return (
    <div className="hidden sidebar:contents">
      <button
        type="button"
        aria-expanded={open}
        aria-controls={listId}
        aria-current={current ? 'true' : undefined}
        onClick={() => setOpen(!open)}
        className={cn(navItem, 'w-full cursor-pointer', !open && 'sidebar:aria-[current=true]:bg-accent')}
      >
        <span className={navIcon}>
          <Icon aria-hidden className="size-4" />
        </span>
        <span className="min-w-0 flex-1 truncate text-left">{label}</span>
        {/* Closed, it shows its screens' count, such as Orders' waiting, which the list would. */}
        {!open && hiddenBadge > 0 ? (
          <>
            <Count n={hiddenBadge} />
            <span className="sr-only"> {t.shell.waiting(hiddenBadge)}</span>
          </>
        ) : null}
        <ChevronDown aria-hidden className={cn('size-4 shrink-0 transition-transform motion-reduce:transition-none', !open && '-rotate-90')} />
      </button>
      <div id={listId} hidden={!open} className={navSubList}>
        {screens.map((s) => (
          <a key={s.route.name} {...link(s.route)} aria-current={s.current ? 'page' : undefined} className={navSubItem}>
            {s.label}
            {s.badge ? (
              <>
                <Count n={s.badge} className="ml-auto" />
                <span className="sr-only"> {t.shell.waiting(s.badge)}</span>
              </>
            ) : null}
          </a>
        ))}
      </div>
    </div>
  )
}

/**
 * Create Order. On a phone it is the raised button in the middle of the tab
 * bar, labelled New order, or Draft with its line count when a draft is
 * saved: the button reopens it, as Create Order always does. The rail and
 * sidebar have their own New order link instead, first, above Dashboard.
 */
function NewOrderLink({
  tab: { route: r, label, short, icon: Icon },
  current,
  link,
  draftLines,
}: {
  tab: Tab
  current: boolean
  link: (to: Route) => ReturnType<typeof linkTo>
  draftLines: number
}) {
  const draft = draftLines > 0
  return (
    <a {...link(r)} aria-current={current ? 'page' : undefined} className={cn(navItem, 'max-md:order-3 max-md:justify-end max-md:pb-1.5 md:hidden')}>
      <span
        className={cn(
          navIcon,
          'relative',
          // The phone's raised button: above the bar, in the primary colour, whatever the state.
          'max-md:-mt-5 max-md:size-12 max-md:max-w-none max-md:rounded-2xl max-md:bg-primary max-md:text-primary-foreground max-md:shadow-lg max-md:ring-4 max-md:ring-background',
          'max-md:group-hover:bg-primary/90 max-md:group-aria-[current=page]:bg-primary',
        )}
      >
        <Plus aria-hidden className="size-6 md:hidden" />
        <Icon aria-hidden className="size-5 max-md:hidden sidebar:size-4" />
        {draft && !current ? (
          <span
            aria-hidden
            className="absolute -top-1.5 -right-1.5 min-w-5 rounded-full border border-border bg-background px-1 text-center text-[0.6875rem] leading-[1.125rem] font-semibold text-foreground tabular-nums md:hidden"
          >
            {draftLines > 99 ? '99+' : draftLines}
          </span>
        ) : null}
      </span>
      <span aria-hidden className="max-w-full truncate px-0.5 md:hidden">
        {draft ? t.shell.draft : t.shell.newOrderButton}
      </span>
      <span aria-hidden className="max-w-full truncate px-0.5 max-md:hidden sidebar:hidden">
        {short}
      </span>
      <span className="sr-only sidebar:not-sr-only">{label}</span>
      {draft ? <span className="sr-only"> {t.shell.draftLines(draftLines)}</span> : null}
    </a>
  )
}

function Count({ n, className }: { n: number; className?: string }) {
  return (
    <span
      aria-hidden
      className={cn('min-w-4 rounded-full bg-destructive px-1 text-center text-[0.625rem] leading-4 font-semibold text-white tabular-nums', className)}
    >
      {n > 99 ? '99+' : n}
    </span>
  )
}
