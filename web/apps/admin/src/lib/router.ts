import type { AuditEntityType, MailTemplateKey, Permission } from '@ppe/api-client'
import { ADMINISTRATION_PERMISSIONS, type Router, linkWith, useAddressRouter } from '@ppe/app-shell'

/**
 * The Audit log's filters, as its address carries them (/audit?area=…), so a
 * filtered view can be bookmarked or sent to another administrator. From and
 * to are days (YYYY-MM-DD) in the organisation's timezone.
 */
export interface AuditFilter {
  area?: string
  event?: string
  actor?: string
  entity_type?: AuditEntityType
  entity_id?: string
  from?: string
  to?: string
}

const auditFilterKeys = ['area', 'event', 'actor', 'entity_type', 'entity_id', 'from', 'to'] as const

/** The Security screen's sign-in filters, in its address as the Audit log's are. */
export interface SecurityFilter {
  kind?: string
  user?: string
  from?: string
  to?: string
}

const securityFilterKeys = ['kind', 'user', 'from', 'to'] as const

/** The Security screen's tabs: sign-ins (/security), signed-in devices and the access review. */
export const securityTabs = ['sign-ins', 'devices', 'review'] as const

export type SecurityTab = (typeof securityTabs)[number]

/** System's tabs: the API and database (/system), the error list, and the backups. */
export const systemTabs = ['status', 'errors', 'backups'] as const

export type SystemTab = (typeof systemTabs)[number]

/** The permission each System tab needs. */
export const systemTabPermission: Record<SystemTab, Permission> = {
  status: 'ops.system.read',
  errors: 'ops.system.read',
  backups: 'workwear.backup.read',
}

/** Administration's screens, at their addresses under /admin. */
export type Route =
  /** An unknown address: the first screen the user may open (see startRoute). */
  | { name: 'home' }
  /** The Overview at the root: what needs attention, then figures. */
  | { name: 'overview' }
  /** User accounts and the roles each holds, filtered by status and by a role's id (/users?status=inactive&role=<id>). */
  | { name: 'users'; status?: UserStatus; role?: string }
  /** Roles & permissions: what each role allows. */
  | { name: 'roles' }
  /** The Audit log, filtered; event is the change open beside it (/audit/<id>). */
  | { name: 'audit'; filter: AuditFilter; event?: string }
  /** Sign-ins, every user's signed-in devices and the access review; filter applies to sign-ins. */
  | { name: 'security'; tab: SecurityTab; filter: SecurityFilter }
  /** Who uses the system and how: activity, sign-ins, changes, devices, links, data quality. */
  | { name: 'usage' }
  /** The organisation's settings (the supplier's WhatsApp group, the SIM providers, AI). */
  | { name: 'settings' }
  /** The companies catalogue items are bought from. */
  | { name: 'suppliers' }
  /** The companies employees are employed by, and the default one. */
  | { name: 'companies' }
  /** The templates of the emails the app prepares; key is the one open (/mail-templates/<key>). */
  | { name: 'mailTemplates'; key?: MailTemplateKey }
  /** The templates documents are generated from; id is the one open in its editor (/document-templates/<id>). */
  | { name: 'documentTemplates'; id?: string }
  /** The API, the database, the error list (error: the one open beside it) and the backups. */
  | { name: 'system'; tab: SystemTab; error?: string }
  /** Manage apps: App Launcher's apps and shortcuts; app is the one open beside the list (/apps/<slug>). */
  | { name: 'apps'; app?: string }
  /**
   * The qualifications topology (ADR 0011): version is the one shown (/qualifications/<n>), else the
   * newest published; draft is the draft's editor (/qualifications/draft, Manage the topology).
   */
  | { name: 'qualifications'; version?: number; draft?: true }

export type Screen = Exclude<Route['name'], 'home'>

/** The Users screen's status tabs, All being none. */
export type UserStatus = 'active' | 'inactive'

const paths: Record<Exclude<Route['name'], 'audit' | 'security' | 'system' | 'mailTemplates' | 'documentTemplates' | 'apps' | 'users' | 'qualifications' | 'home'>, string> = {
  overview: '/',
  roles: '/roles',
  usage: '/usage',
  settings: '/settings',
  suppliers: '/suppliers',
  companies: '/companies',
}

/**
 * The permissions that open each screen (any one of them), in the Main navigation's order.
 * The Overview is for whoever administers something: seeing the qualifications topology alone
 * (the built-in Manager's way in) opens that screen, not an Overview with nothing on it.
 */
export const screens: readonly { name: Screen; permissions: readonly Permission[] }[] = [
  { name: 'overview', permissions: ADMINISTRATION_PERMISSIONS.filter((p) => p !== 'competence.topology.read') },
  { name: 'users', permissions: ['identity.user.write'] },
  { name: 'roles', permissions: ['access.role.write'] },
  { name: 'audit', permissions: ['audit.event.read'] },
  { name: 'security', permissions: ['workwear.security_log.read'] },
  { name: 'system', permissions: ['ops.system.read', 'workwear.backup.read'] },
  { name: 'usage', permissions: ['workwear.usage.read'] },
  { name: 'settings', permissions: ['settings.setting.write'] },
  { name: 'mailTemplates', permissions: ['template.email.write'] },
  { name: 'documentTemplates', permissions: ['vault.template.write'] },
  { name: 'suppliers', permissions: ['catalogue.supplier.write'] },
  { name: 'companies', permissions: ['workwear.company.write'] },
  { name: 'apps', permissions: ['launcher.app.admin'] },
  { name: 'qualifications', permissions: ['competence.topology.read'] },
]

/** The mail templates' keys, as their addresses carry them. */
const mailTemplateKeys: readonly MailTemplateKey[] = ['sim.activation', 'sim.blocking']

/** Unknown paths land on the start screen, as the root does. */
export function parsePath(pathname: string, search = ''): Route {
  const path = pathname.replace(/\/+$/, '') || '/'
  const audit = /^\/audit(?:\/([^/]+))?$/.exec(path)
  if (audit) {
    const query = new URLSearchParams(search)
    const filter: AuditFilter = {}
    for (const key of auditFilterKeys) {
      const v = query.get(key)
      if (v) (filter as Record<string, string>)[key] = v
    }
    return audit[1] ? { name: 'audit', filter, event: decodeURIComponent(audit[1]) } : { name: 'audit', filter }
  }
  const security = /^\/security(?:\/(devices|review))?$/.exec(path)
  if (security) {
    const query = new URLSearchParams(search)
    const filter: SecurityFilter = {}
    if (!security[1]) {
      for (const key of securityFilterKeys) {
        const v = query.get(key)
        if (v) filter[key] = v
      }
    }
    return { name: 'security', tab: (security[1] as SecurityTab | undefined) ?? 'sign-ins', filter }
  }
  const mail = /^\/mail-templates(?:\/([^/]+))?$/.exec(path)
  if (mail) {
    if (!mail[1]) return { name: 'mailTemplates' }
    const key = decodeURIComponent(mail[1]) as MailTemplateKey
    return mailTemplateKeys.includes(key) ? { name: 'mailTemplates', key } : { name: 'mailTemplates' }
  }
  const documents = /^\/document-templates(?:\/([^/]+))?$/.exec(path)
  if (documents) return documents[1] ? { name: 'documentTemplates', id: decodeURIComponent(documents[1]) } : { name: 'documentTemplates' }
  if (path === '/users') {
    const query = new URLSearchParams(search)
    const status = query.get('status')
    const role = query.get('role')
    return { name: 'users', ...(status === 'active' || status === 'inactive' ? { status } : {}), ...(role ? { role } : {}) }
  }
  if (path === '/qualifications/draft') return { name: 'qualifications', draft: true }
  const qualifications = /^\/qualifications(?:\/([1-9][0-9]{0,8}))?$/.exec(path)
  if (qualifications) return qualifications[1] ? { name: 'qualifications', version: Number(qualifications[1]) } : { name: 'qualifications' }
  const apps = /^\/apps(?:\/([^/]+))?$/.exec(path)
  if (apps) return apps[1] ? { name: 'apps', app: decodeURIComponent(apps[1]) } : { name: 'apps' }
  const system = /^\/system(?:\/(errors|backups))?(?:\/([^/]+))?$/.exec(path)
  if (system) {
    const tab = (system[1] as SystemTab | undefined) ?? 'status'
    if (system[2] && tab !== 'errors') return { name: 'home' }
    return system[2] ? { name: 'system', tab, error: decodeURIComponent(system[2]) } : { name: 'system', tab }
  }
  for (const [name, p] of Object.entries(paths)) {
    if (p === path) return { name } as Route
  }
  return { name: 'home' }
}

export function pathOf(route: Route): string {
  if (route.name === 'security') {
    if (route.tab !== 'sign-ins') return `/security/${route.tab}`
    const query = new URLSearchParams()
    for (const key of securityFilterKeys) {
      const v = route.filter[key]
      if (v) query.set(key, v)
    }
    const q = query.toString()
    return q ? `/security?${q}` : '/security'
  }
  if (route.name === 'system') {
    if (route.tab === 'status') return '/system'
    return route.error ? `/system/errors/${encodeURIComponent(route.error)}` : `/system/${route.tab}`
  }
  if (route.name === 'home') return '/'
  if (route.name === 'mailTemplates') return route.key ? `/mail-templates/${encodeURIComponent(route.key)}` : '/mail-templates'
  if (route.name === 'documentTemplates') return route.id ? `/document-templates/${encodeURIComponent(route.id)}` : '/document-templates'
  if (route.name === 'apps') return route.app ? `/apps/${encodeURIComponent(route.app)}` : '/apps'
  if (route.name === 'qualifications') return route.draft ? '/qualifications/draft' : route.version ? `/qualifications/${route.version}` : '/qualifications'
  if (route.name === 'users') {
    const query = new URLSearchParams()
    if (route.status) query.set('status', route.status)
    if (route.role) query.set('role', route.role)
    const q = query.toString()
    return q ? `/users?${q}` : '/users'
  }
  if (route.name !== 'audit') return paths[route.name]
  const query = new URLSearchParams()
  for (const key of auditFilterKeys) {
    const v = route.filter[key]
    if (v) query.set(key, v)
  }
  const path = route.event ? `/audit/${encodeURIComponent(route.event)}` : '/audit'
  const q = query.toString()
  return q ? `${path}?${q}` : path
}

/**
 * The route of a screen opened from the navigation: the Audit log unfiltered,
 * Security and System on their first tab the user may open.
 */
export function screenRoute(name: Screen, can: (p: Permission) => boolean = () => true): Route {
  if (name === 'audit') return { name, filter: {} }
  if (name === 'security') return { name, tab: 'sign-ins', filter: {} }
  if (name === 'system') return { name, tab: systemTabs.find((tab) => can(systemTabPermission[tab])) ?? 'status' }
  return { name } as Route
}

/**
 * The screen to show for route: an unknown address, a screen the user may
 * not open, or a System tab they may not, is the first screen they may open
 * (the Overview); none at all is null (not for them).
 */
export function startRoute(route: Route, can: (p: Permission) => boolean): Route | null {
  const allowed = screens.filter((s) => s.permissions.some(can))
  if (route.name !== 'home' && allowed.some((s) => s.name === route.name)) {
    return route.name === 'system' && !can(systemTabPermission[route.tab]) ? screenRoute('system', can) : route
  }
  return allowed[0] ? screenRoute(allowed[0].name, can) : null
}

const addresses = { parse: (pathname: string, search: string) => parsePath(pathname, search), pathOf }

export function useRouter(): Router<Route> {
  return useAddressRouter(addresses)
}

/** Props for an <a> that navigates within Administration. */
export function linkTo(to: Route, navigate: (to: Route) => void) {
  return linkWith(pathOf, to, navigate)
}
