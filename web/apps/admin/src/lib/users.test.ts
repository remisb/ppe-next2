import type { Role, User } from '@ppe/api-client'
import { describe, expect, it } from 'vitest'

import { draftOf, ownAccountLocks, roleName, roleRank, rolesOf, secondFactorOf, validateNewPassword, validateUser } from './users'

const role = (id: string, key: Role['key'], name: string, permissions: Role['permissions']): Role => ({
  id,
  key,
  name,
  description: `${name} things`,
  permissions,
  locked: key === 'admin',
  user_count: 0,
  // As the API derives it: holders of Manage users (and the like) sign in with a code.
  second_factor: permissions.includes('identity.user.write'),
  created_at: '',
  updated_at: '',
})

// As GET /api/v1/roles lists them: the built-ins first, then by name.
const admin = role('r-admin', 'admin', 'Administrator', ['identity.user.read', 'identity.user.write', 'access.role.write', 'settings.setting.write'])
const manager = role('r-manager', 'manager', 'Manager', ['identity.user.read', 'order.order.delete'])
const employee = role('r-employee', 'employee', 'Employee', ['dashboard.employee.read'])
const people = role('r-people', null, 'People', ['identity.user.read', 'identity.user.write'])
const all = [admin, manager, employee, people]

const user: User = {
  id: 'u1',
  email: 'ona@example.com',
  name: 'Ona',
  role_ids: ['r-employee', 'r-admin'],
  is_active: true,
  second_factor: false,
  language: 'en',
  created_at: '',
  updated_at: '',
}

describe('users', () => {
  it('says a user’s second factor: on, missing where their roles need one, else nothing', () => {
    expect(secondFactorOf({ ...user, second_factor: true }, all)).toBe('on')
    expect(secondFactorOf(user, all)).toBe('missing')
    expect(secondFactorOf({ ...user, is_active: false }, all)).toBeUndefined()
    expect(secondFactorOf({ ...user, role_ids: ['r-employee'] }, all)).toBeUndefined()
  })
  it('starts a new user as an active employee', () => {
    expect(draftOf(undefined, all)).toMatchObject({ roleIds: ['r-employee'], isActive: true, password: '' })
  })
  it('names built-in roles in the language in use and the others by their own name, highest first', () => {
    expect(rolesOf(user.role_ids, all).map(roleName)).toEqual(['Administrator', 'Employee'])
    expect(roleName(people)).toBe('People')
    expect(draftOf(user, all).roleIds).toEqual(['r-admin', 'r-employee'])
    expect(roleRank(user, all)).toBe(0)
    expect(roleRank({ ...user, role_ids: ['r-people'] }, all)).toBe(3)
  })
  it('requires name, a bare email and a role', () => {
    const d = { ...draftOf(undefined, all), password: 'long-enough', confirm: 'long-enough' }
    expect(validateUser({ ...d, name: ' ', email: 'x@y.lt' }, true).name).toBeDefined()
    expect(validateUser({ ...d, name: 'A', email: 'Ona <o@x.lt>' }, true).email).toBeDefined()
    expect(validateUser({ ...d, name: 'A', email: 'no-at-sign' }, true).email).toBeDefined()
    expect(validateUser({ ...d, name: 'A', email: 'o@x.lt', roleIds: [] }, true).roles).toBeDefined()
    expect(validateUser({ ...d, name: 'A', email: 'o@x.lt' }, true)).toEqual({})
  })
  it('asks for a password only for a new user', () => {
    const d = { ...draftOf(user, all) }
    expect(validateUser(d, false)).toEqual({})
    expect(validateUser(d, true).password).toMatch(/at least 8/)
  })
  it('checks a set password and its confirmation', () => {
    expect(validateNewPassword('short', 'short').password).toMatch(/at least 8/)
    expect(validateNewPassword('long-enough', 'different').confirm).toMatch(/do not match/)
    expect(validateNewPassword('long-enough', 'long-enough')).toEqual({})
  })
  it('locks deactivation, and a role that alone gives managing users or roles, on the own account only', () => {
    expect(ownAccountLocks(user, 'u1', all)).toEqual({ active: true, roleIds: ['r-admin'] })
    expect(ownAccountLocks(user, 'someone-else', all)).toEqual({ active: false, roleIds: [] })
    expect(ownAccountLocks({ ...user, role_ids: ['r-manager'] }, 'u1', all)).toEqual({ active: true, roleIds: [] })
    // People also manages users, but only Administrator manages roles: it stays locked; People does not.
    expect(ownAccountLocks({ ...user, role_ids: ['r-admin', 'r-people'] }, 'u1', all)).toEqual({ active: true, roleIds: ['r-admin'] })
    expect(ownAccountLocks({ ...user, role_ids: ['r-people'] }, 'u1', all)).toEqual({ active: true, roleIds: ['r-people'] })
    expect(ownAccountLocks(undefined, 'u1', all)).toEqual({ active: false, roleIds: [] })
  })
})
