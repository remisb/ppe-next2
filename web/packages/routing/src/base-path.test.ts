import { afterEach, describe, expect, it, vi } from 'vitest'

import { adminBase, adminHref, launcherHref, staffHref } from './apps.ts'
import { channelOf, originOf, stripBase } from './base-path.ts'

describe('stripBase', () => {
  it('passes paths through with no base', () => {
    expect(stripBase('/employees', '')).toBe('/employees')
  })
  it('strips the prefix', () => {
    expect(stripBase('/app/employees', '/app')).toBe('/employees')
  })
  it('maps the bare prefix to the root', () => {
    expect(stripBase('/app', '/app')).toBe('/')
  })
  it('does not treat a longer sibling as the prefix', () => {
    expect(stripBase('/application', '/app')).toBe('/application')
  })
  it('leaves an unprefixed path unchanged', () => {
    expect(stripBase('/other', '/app')).toBe('/other')
  })
})

describe('app addresses', () => {
  it('links into the staff app at the root and Administration under /admin', () => {
    expect(staffHref('/orders')).toBe('/orders')
    expect(adminHref('/')).toBe('/admin/')
    expect(adminHref('/users')).toBe('/admin/users')
    expect(stripBase(adminHref('/users'), adminBase)).toBe('/users')
    expect(launcherHref('/')).toBe('/apps/')
  })
})

describe('a published app on the apps origin (A15)', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.resetModules()
  })

  it("reads the app-* meta tags, and links to the staff apps on the API's origin", async () => {
    const tags: Record<string, string> = {
      'app-mount': '/sim-scan/~beta/',
      'app-files': '/files/sim-scan/2026.12.10-ab12/',
      'app-version': '2026.12.10-ab12',
      'app-channel': 'beta',
      'app-api': 'https://workwear.test/api/v1',
    }
    vi.stubGlobal('document', { querySelector: (sel: string) => {
      const name = /name="([^"]+)"/.exec(sel)?.[1] ?? ''
      return name in tags ? { content: tags[name] } : null
    } })
    vi.resetModules()
    const r = await import('./index.ts')
    expect([r.basePath, r.filesBase, r.appVersion, r.appChannel, r.appApi, r.staffOrigin]).toEqual([
      '/sim-scan/~beta', '/files/sim-scan/2026.12.10-ab12/', '2026.12.10-ab12', 'beta', 'https://workwear.test/api/v1', 'https://workwear.test',
    ])
    expect(r.staffHref('/orders')).toBe('https://workwear.test/orders')
    expect(r.adminHref('/users')).toBe('https://workwear.test/admin/users')
    expect(r.launcherHref('/')).toBe('https://workwear.test/apps/')
    expect(r.stripBase('/sim-scan/~beta/find')).toBe('/find')
  })

  it('names a version opened by its own address as PPE does, and keeps ppe-* tags first', () => {
    expect(channelOf(null, '', '2026.12.10-ab12')).toBe('@2026.12.10-ab12')
    expect(channelOf(null, 'preview', 'v')).toBe('preview')
    expect(channelOf('stable', 'beta', 'v')).toBe('stable')
    expect(channelOf(null, null, 'v')).toBeNull()
    expect(originOf('not a url')).toBe('')
    expect(originOf(null)).toBe('')
  })
})
