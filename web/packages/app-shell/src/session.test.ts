import { ApiError, NetworkError, type SessionResponse } from '@ppe/api-client'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { canAdminister, readSession, sameSession, sessionFrom } from './session.ts'

const answer = (permissions: string[] = []): SessionResponse => ({
  user: { id: 'u1', name: 'Ona', language: 'lt' } as SessionResponse['user'],
  permissions,
  session_id: 's1',
  auth_time: '2026-12-02T09:00:00Z',
  second_factor: false,
})

describe('sessionFrom', () => {
  it('reads the user, the sign-in and its permissions, leaving out a key it does not know', () => {
    const s = sessionFrom(answer(['catalogue.item.write', 'identity.user.write', 'users.manage', 'no.such.key']), 'lt')
    expect(s).toMatchObject({ userId: 'u1', name: 'Ona', language: 'lt', sessionId: 's1', authTime: '2026-12-02T09:00:00Z', secondFactor: false })
    expect(sessionFrom({ ...answer(), second_factor: true }).secondFactor).toBe(true)
    expect(sessionFrom({ ...answer(), second_factor: true, recovery_codes_left: 9 }).recoveryCodesLeft).toBe(9)
    expect(sessionFrom(answer()).recoveryCodesLeft).toBeUndefined()
    expect(s.can('catalogue.item.write')).toBe(true)
    expect(s.can('identity.user.write')).toBe(true)
    expect(s.can('order.order.delete')).toBe(false)
    expect([...s.permissions].sort()).toEqual(['catalogue.item.write', 'identity.user.write'])
  })

  it('read again unchanged is the same session; a changed role or Confirm your password is not', () => {
    const s = sessionFrom(answer(['catalogue.item.write']), 'lt')
    expect(sameSession(s, sessionFrom(answer(['catalogue.item.write']), 'lt'))).toBe(true)
    expect(sameSession(s, sessionFrom(answer(['catalogue.item.write', 'order.order.delete']), 'lt'))).toBe(false)
    expect(sameSession(s, sessionFrom(answer(['order.order.delete']), 'lt'))).toBe(false)
    expect(sameSession(s, sessionFrom({ ...answer(['catalogue.item.write']), auth_time: '2026-12-02T10:00:00Z' }, 'lt'))).toBe(false)
    expect(sameSession(s, sessionFrom({ ...answer(['catalogue.item.write']), second_factor: true }, 'lt'))).toBe(false)
    expect(sameSession(s, sessionFrom({ ...answer(['catalogue.item.write']), recovery_codes_left: 9 }, 'lt'))).toBe(false)
  })
})

describe('readSession', () => {
  const signedOut = () => new ApiError(401, 'unauthenticated')
  afterEach(() => vi.unstubAllGlobals())

  it('is the session cookie\'s sign-in', async () => {
    const client = { session: vi.fn(async () => answer()) }
    await expect(readSession(client)).resolves.toEqual(answer())
    expect(client.session).toHaveBeenCalledOnce()
  })

  it('asks once more, for a token another tab rotated, and is null when signed out', async () => {
    const client = { session: vi.fn().mockRejectedValueOnce(signedOut()).mockResolvedValueOnce(answer()) }
    await expect(readSession(client)).resolves.toEqual(answer())
    expect(client.session).toHaveBeenCalledTimes(2)
    const out = { session: vi.fn(async () => Promise.reject(signedOut())) }
    await expect(readSession(out)).resolves.toBeNull()
    expect(out.session).toHaveBeenCalledTimes(2)
  })

  it('throws a network or server error rather than signing out', async () => {
    await expect(readSession({ session: async () => Promise.reject(new NetworkError(new Error('down'))) })).rejects.toBeInstanceOf(NetworkError)
    const failing = { session: vi.fn().mockRejectedValueOnce(signedOut()).mockRejectedValueOnce(new ApiError(500, 'boom')) }
    await expect(readSession(failing)).rejects.toMatchObject({ status: 500 })
  })
})

describe('canAdminister', () => {
  const reader = (...perms: string[]) => ({ can: (p: string) => perms.includes(p) })
  it('is any of the permissions that open a screen in Administration', () => {
    for (const p of ['identity.user.write', 'access.role.write', 'settings.setting.write', 'workwear.backup.read', 'audit.event.read', 'workwear.security_log.read', 'ops.system.read', 'workwear.usage.read', 'launcher.app.admin']) expect(canAdminister(reader(p))).toBe(true)
    expect(canAdminister(reader('identity.user.read', 'catalogue.item.write', 'dashboard.overview.read'))).toBe(false)
  })
})
