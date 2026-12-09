import type { LauncherApp, LauncherTile } from '@ppe/api-client'

/** A tile as Manage apps gets it, with only what a test sets differing. */
export function tile(slug: string, more: Partial<LauncherApp> = {}): LauncherApp {
  return {
    id: slug, slug, kind: 'app', group: 'workwear', icon: 'shirt', color: '#1c2060', href: `/${slug}/`, tier: 'here', stage: 'live',
    names: { en: slug, lt: `${slug} (lt)`, ru: `${slug} (ru)` }, any_of: [], all_of: [], position: 10, customized: false, created_at: '', updated_at: '', ...more,
  }
}

/** A tile as a user's launcher gets it. */
export function mineTile(slug: string, more: Partial<LauncherTile> = {}): LauncherTile {
  return {
    slug, kind: 'app', group: 'workwear', icon: 'shirt', color: '#1c2060', tier: 'here', url: `/${slug}/`, stage: 'live',
    names: { en: slug, lt: `${slug} (lt)`, ru: `${slug} (ru)` }, ...more,
  }
}
