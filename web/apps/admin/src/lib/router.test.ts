import { describe, expect, it } from 'vitest'

import { parsePath, pathOf, startRoute } from './router'

describe('router', () => {
  it('round-trips every route', () => {
    for (const name of ['overview', 'users', 'roles', 'usage', 'settings'] as const) expect(parsePath(pathOf({ name }))).toEqual({ name })
    expect(parsePath('/')).toEqual({ name: 'overview' })
    expect(parsePath(pathOf({ name: 'audit', filter: {} }))).toEqual({ name: 'audit', filter: {} })
    expect(parsePath('/users/')).toEqual({ name: 'users' })
    // Users' filters are in its address, so a role's user count can open them.
    expect(parsePath('/users', '?status=inactive&role=r1')).toEqual({ name: 'users', status: 'inactive', role: 'r1' })
    expect(pathOf({ name: 'users', status: 'active', role: 'r1' })).toBe('/users?status=active&role=r1')
    expect(parsePath('/users', '?status=gone')).toEqual({ name: 'users' })
    expect(parsePath('/nope')).toEqual({ name: 'home' })
  })

  it('opens a mail template at its own address; an unknown one is the list', () => {
    expect(parsePath('/mail-templates')).toEqual({ name: 'mailTemplates' })
    expect(pathOf({ name: 'mailTemplates', key: 'sim.blocking' })).toBe('/mail-templates/sim.blocking')
    expect(parsePath('/mail-templates/sim.blocking')).toEqual({ name: 'mailTemplates', key: 'sim.blocking' })
    expect(parsePath('/mail-templates/sim.welcome')).toEqual({ name: 'mailTemplates' })
    expect(parsePath('/apps')).toEqual({ name: 'apps' })
    expect(parsePath('/apps/sim-scan')).toEqual({ name: 'apps', app: 'sim-scan' })
    expect(pathOf({ name: 'apps', app: 'sim-scan' })).toBe('/apps/sim-scan')
  })

  it('opens a document template at its own address', () => {
    expect(parsePath('/document-templates')).toEqual({ name: 'documentTemplates' })
    expect(parsePath('/document-templates/')).toEqual({ name: 'documentTemplates' })
    expect(pathOf({ name: 'documentTemplates' })).toBe('/document-templates')
    expect(pathOf({ name: 'documentTemplates', id: 't1' })).toBe('/document-templates/t1')
    expect(parsePath('/document-templates/t1')).toEqual({ name: 'documentTemplates', id: 't1' })
    expect(parsePath('/document-templates/t1/x')).toEqual({ name: 'home' })
  })

  it('keeps the System tab and the open error in its address; Backups moved there', () => {
    expect(parsePath('/system')).toEqual({ name: 'system', tab: 'status' })
    for (const tab of ['errors', 'backups'] as const) expect(parsePath(pathOf({ name: 'system', tab }))).toEqual({ name: 'system', tab })
    expect(pathOf({ name: 'system', tab: 'errors', error: 'e1' })).toBe('/system/errors/e1')
    expect(parsePath('/system/errors/e1')).toEqual({ name: 'system', tab: 'errors', error: 'e1' })
    // Backups' address before it was a tab of System is retired: the start screen, as any unknown one.
    expect(parsePath('/backups')).toEqual({ name: 'home' })
    expect(parsePath('/system/backups/x')).toEqual({ name: 'home' })
  })

  it('keeps the Audit log\'s filters and open change in its address', () => {
    expect(parsePath('/audit')).toEqual({ name: 'audit', filter: {} })
    const route = { name: 'audit', filter: { area: 'catalogue', from: '2026-10-01', entity_type: 'user', entity_id: 'u1' }, event: 'e1' } as const
    expect(pathOf(route)).toBe('/audit/e1?area=catalogue&entity_type=user&entity_id=u1&from=2026-10-01')
    expect(parsePath('/audit/e1', '?area=catalogue&entity_type=user&entity_id=u1&from=2026-10-01')).toEqual(route)
    // Unknown and empty parameters are dropped.
    expect(parsePath('/audit', '?area=&colour=blue&event=order.given')).toEqual({ name: 'audit', filter: { event: 'order.given' } })
  })

  it('keeps the Security tab, and the sign-ins\' filters, in its address', () => {
    expect(parsePath('/security')).toEqual({ name: 'security', tab: 'sign-ins', filter: {} })
    for (const tab of ['devices', 'review'] as const) {
      expect(pathOf({ name: 'security', tab, filter: {} })).toBe(`/security/${tab}`)
      expect(parsePath(`/security/${tab}`, '?kind=sign_in')).toEqual({ name: 'security', tab, filter: {} })
    }
    const route = { name: 'security', tab: 'sign-ins', filter: { kind: 'sign_in_failed', user: 'u1', from: '2026-10-01' } } as const
    expect(pathOf(route)).toBe('/security?kind=sign_in_failed&user=u1&from=2026-10-01')
    expect(parsePath('/security', '?kind=sign_in_failed&user=u1&from=2026-10-01&colour=blue')).toEqual(route)
    expect(parsePath('/security/other')).toEqual({ name: 'home' })
  })

  it('opens the first screen the user may open, and only screens they may', () => {
    const holding = (...perms: string[]) => (p: string) => perms.includes(p)
    const admin = holding('identity.user.read', 'identity.user.write', 'access.role.write', 'settings.setting.write', 'workwear.backup.read')
    const backupsOnly = holding('workwear.backup.read')
    // Every Administration permission but seeing the qualifications topology opens the Overview, the first screen.
    expect(startRoute({ name: 'home' }, admin)).toEqual({ name: 'overview' })
    expect(startRoute({ name: 'home' }, backupsOnly)).toEqual({ name: 'overview' })
    expect(startRoute({ name: 'roles' }, admin)).toEqual({ name: 'roles' })
    expect(startRoute({ name: 'roles' }, holding('identity.user.write'))).toEqual({ name: 'overview' })
    expect(startRoute({ name: 'users' }, backupsOnly)).toEqual({ name: 'overview' })
    expect(startRoute({ name: 'security', tab: 'review', filter: {} }, admin)).toEqual({ name: 'overview' })
    expect(startRoute({ name: 'audit', filter: {} }, admin)).toEqual({ name: 'overview' })
    // System opens on the first tab the user may see; Backups alone opens it at Backups.
    expect(startRoute({ name: 'system', tab: 'status' }, backupsOnly)).toEqual({ name: 'system', tab: 'backups' })
    expect(startRoute({ name: 'system', tab: 'backups' }, admin)).toEqual({ name: 'system', tab: 'backups' })
    expect(startRoute({ name: 'system', tab: 'errors' }, holding('ops.system.read'))).toEqual({ name: 'system', tab: 'errors' })
    expect(startRoute({ name: 'system', tab: 'backups' }, holding('ops.system.read'))).toEqual({ name: 'system', tab: 'status' })
    expect(startRoute({ name: 'system', tab: 'status' }, holding('audit.event.read'))).toEqual({ name: 'overview' })
    // Document Templates is for whoever manages them, the template open kept.
    const templates = holding('vault.template.write')
    expect(startRoute({ name: 'documentTemplates', id: 't1' }, templates)).toEqual({ name: 'documentTemplates', id: 't1' })
    expect(startRoute({ name: 'documentTemplates' }, admin)).toEqual({ name: 'overview' })
    // users.read alone opens nothing here.
    expect(startRoute({ name: 'home' }, holding('identity.user.read', 'catalogue.item.write'))).toBeNull()
    // Seeing the qualifications topology alone (the built-in Manager) opens that screen, not the Overview.
    const manager = holding('identity.user.read', 'competence.topology.read')
    expect(startRoute({ name: 'home' }, manager)).toEqual({ name: 'qualifications' })
    expect(startRoute({ name: 'overview' }, manager)).toEqual({ name: 'qualifications' })
    expect(startRoute({ name: 'qualifications', version: 2 }, manager)).toEqual({ name: 'qualifications', version: 2 })
    expect(startRoute({ name: 'qualifications' }, admin)).toEqual({ name: 'overview' })
  })

  it('keeps the qualifications topology\'s version in its address', () => {
    expect(parsePath('/qualifications')).toEqual({ name: 'qualifications' })
    expect(parsePath('/qualifications/3')).toEqual({ name: 'qualifications', version: 3 })
    expect(pathOf({ name: 'qualifications', version: 3 })).toBe('/qualifications/3')
    expect(pathOf({ name: 'qualifications' })).toBe('/qualifications')
    expect(parsePath('/qualifications/draft')).toEqual({ name: 'qualifications', draft: true })
    expect(pathOf({ name: 'qualifications', draft: true })).toBe('/qualifications/draft')
    for (const bad of ['/qualifications/0', '/qualifications/x', '/qualifications/3/4']) expect(parsePath(bad)).toEqual({ name: 'home' })
  })
})
