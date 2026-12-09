/**
 * App Launcher's rule for a tile's slug, also a variant's name: the API's
 * kit.AppSlug and launcher.ReservedSlugs (the foundation's), which a Go test
 * (TestWebClientKeepsTheSlugRule) keeps equal to these. Read by Manage apps
 * and make new-app (by path, so this file imports nothing).
 */
export const APP_SLUG_PATTERN = /^[a-z][a-z0-9-]{1,30}$/

/** The apps origin's own paths (its files, and the API's prefix) and App Launcher's under /apps/: never an app's slug. */
export const RESERVED_APP_SLUGS: readonly string[] = ['assets', 'files', 'api']
