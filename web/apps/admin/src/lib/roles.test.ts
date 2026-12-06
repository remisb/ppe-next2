import type { PermissionInfo } from '@ppe/api-client'
import { describe, expect, it } from 'vitest'

import { audienceLabel, draftOf, grouped, neededBy, recordedPermissionLabel, togglePermission, validateRole } from './roles'

// As GET /api/v1/permissions lists them (a part).
const catalogue: PermissionInfo[] = [
  { key: 'identity.user.read', group: 'administration', requires: [] },
  { key: 'identity.user.write', group: 'administration', requires: ['identity.user.read'] },
  { key: 'access.role.write', group: 'administration', requires: ['identity.user.read'] },
  { key: 'catalogue.item.write', group: 'workwear', requires: [] },
  { key: 'order.order.delete', group: 'workwear', requires: [] },
  { key: 'dashboard.manager.read', group: 'dashboards', requires: [] },
]

describe('roles', () => {
  it('ticks what a permission needs with it, in the catalogue order', () => {
    expect(togglePermission(['order.order.delete'], 'access.role.write', true, catalogue)).toEqual(['identity.user.read', 'access.role.write', 'order.order.delete'])
    expect(togglePermission(['identity.user.read'], 'identity.user.write', true, catalogue)).toEqual(['identity.user.read', 'identity.user.write'])
  })
  it('unticks what needs a permission with it', () => {
    expect(togglePermission(['identity.user.read', 'identity.user.write', 'access.role.write', 'order.order.delete'], 'identity.user.read', false, catalogue)).toEqual(['order.order.delete'])
    expect(togglePermission(['identity.user.read', 'identity.user.write'], 'identity.user.write', false, catalogue)).toEqual(['identity.user.read'])
  })
  it('says which ticked permissions keep one ticked', () => {
    expect(neededBy('identity.user.read', ['identity.user.read', 'identity.user.write', 'access.role.write'], catalogue)).toEqual(['identity.user.write', 'access.role.write'])
    expect(neededBy('identity.user.read', ['identity.user.read'], catalogue)).toEqual([])
  })
  it('groups the catalogue in its order', () => {
    expect(grouped(catalogue).map((g) => [g.group, g.permissions.length])).toEqual([
      ['administration', 3],
      ['workwear', 2],
      ['dashboards', 1],
    ])
  })
  it('requires a name of at most 100 characters', () => {
    expect(validateRole({ ...draftOf(undefined), name: ' ' }).name).toBeDefined()
    expect(validateRole({ ...draftOf(undefined), name: 'x'.repeat(101) }).name).toBeDefined()
    expect(validateRole({ ...draftOf(undefined), name: 'Storekeeper' })).toEqual({})
  })
})

describe('recorded keys', () => {
  it('reads a key the audit log recorded, one from before A11-1 included, as its permission', () => {
    expect(recordedPermissionLabel('identity.user.write')).toBe(recordedPermissionLabel('users.manage'))
    expect(recordedPermissionLabel('users.manage')).toBeTruthy()
    expect(recordedPermissionLabel('no.such.key')).toBeUndefined()
  })

  it('labels an audience by its permission keys alone; another key shows as it is', () => {
    expect(audienceLabel('identity.user.write')).toBe(recordedPermissionLabel('identity.user.write'))
    expect(audienceLabel('users.manage')).toBe('users.manage')
  })
})
