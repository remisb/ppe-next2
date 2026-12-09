/**
 * What the page says about itself. On this origin the API names a published
 * app's mount, its files' address, version and channel in ppe-* meta tags of
 * the index.html it answers (ADR 0006, phase 3; cmd/api/published-app-routes.go).
 * On the apps origin (A15) the foundation's launcherhttp.AppsOrigin adds app-*
 * ones: app-mount, app-files, app-version, app-channel and app-api (the API
 * the app signs in to by hand-over). Null in an app on a fixed address, and
 * in development.
 */
function meta(name: string): string | null {
  if (typeof document === 'undefined') return null
  return document.querySelector<HTMLMetaElement>(`meta[name="${name}"]`)?.content ?? null
}

/** A ppe-* meta tag, else its app-* twin. */
const either = (name: string): string | null => meta(`ppe-${name}`) ?? meta(`app-${name}`)

/**
 * The prefix the app is served under, without a trailing slash: '' at the
 * origin root, '/app' under a path. A published app's is its channel's or
 * version's address; any other's Vite's BASE_URL, so the router and the
 * bundle's asset URLs cannot disagree.
 */
export const basePath: string = (either('mount') ?? import.meta.env.BASE_URL).replace(/\/+$/, '')

/** Where the app's own files are, with a trailing slash: a published version's folder, else BASE_URL. */
export const filesBase: string = either('files') ?? import.meta.env.BASE_URL

/** A published app's version (YYYY.MM.DD-<commit>), else null. */
export const appVersion: string | null = either('version')

/** The channel a published app was opened on: stable, beta, preview, a variant's name, or "@<version>"; else null. */
export const appChannel: string | null = channelOf(meta('ppe-channel'), meta('app-channel'), appVersion)

/** The channel in PPE's words: the apps origin names a version opened by its own address "" (it is "@<version>" here). */
export function channelOf(ppe: string | null, app: string | null, version: string | null): string | null {
  if (ppe !== null) return ppe
  if (app === null) return null
  return app === '' ? `@${version ?? ''}` : app
}

/**
 * The API a published app on the apps origin signs in to by hand-over
 * (https://workwear.gavort.nl/api/v1), from its app-api meta tag; null on
 * this origin, where the apps sign in by the session cookie.
 */
export const appApi: string | null = meta('app-api')

/** The staff apps' origin, for links from the apps origin ('' on this origin: links stay paths). */
export const staffOrigin: string = originOf(appApi)

/** The origin of api, '' for none or one that does not parse. */
export function originOf(api: string | null): string {
  if (!api) return ''
  try {
    return new URL(api).origin
  } catch {
    return ''
  }
}

/**
 * Strip the mount prefix so '/app/employees' parses as '/employees'. The bare
 * prefix is the root, a path without the prefix passes through unchanged, and
 * a longer sibling ('/application') is not a prefix match.
 */
export function stripBase(pathname: string, base: string = basePath): string {
  if (!base) return pathname
  if (pathname === base) return '/'
  return pathname.startsWith(base + '/') ? pathname.slice(base.length) : pathname
}
