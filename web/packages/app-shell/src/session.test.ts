import { ApiError, NetworkError, type SessionResponse } from '@ppe/api-client'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { canAdminister, readSession, sameSession, sessionFrom } from './session.ts'

const answer = (permissions: string[] = []): SessionResponse => ({
  user: { id: 'u1', name: 'Ona', language: 'lt' } as SessionResponse['user'],
  permissions,
  session_id: 's1',
  auth_time: '2026-12-02T09:00:00Z',
})

describe('sessionFrom', () => {
  it('reads the user, the sign-in and its permissions, leaving out a key it does not know', () => {
    const s = sessionFrom(answer(['catalogue.item.write', 'identity.user.write', 'users.manage', 'no.such.key']), 'lt')
    expect(s).toMatchObject({ userId: 'u1', name: 'Ona', language: 'lt', sessionId: 's1', authTime: '2026-12-02T09:00:00Z' })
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
  })
})

describe('readSession', () => {
  const signedOut = () => new ApiError(401, 'unauthenticated')
  afterEach(() => vi.unstubAllGlobals())

  it('is the session cookie\'s sign-in, without trading the refresh cookie', async () => {
    const client = { session: vi.fn(async () => answer()), exchangeSession: vi.fn() }
    await expect(readSession(client)).resolves.toEqual(answer())
    expect(client.exchangeSession).not.toHaveBeenCalled()
  })

  it('trades the refresh cookie when there is no session cookie, and is null when that fails too', async () => {
    const client = { session: vi.fn(async () => Promise.reject(signedOut())), exchangeSession: vi.fn(async () => answer()) }
    await expect(readSession(client)).resolves.toEqual(answer())
    expect(client.session).toHaveBeenCalledTimes(2)
    client.exchangeSession.mockRejectedValueOnce(signedOut())
    await expect(readSession(client)).resolves.toBeNull()
  })

  it('throws a network or server error rather than signing out', async () => {
    await expect(readSession({ session: async () => Promise.reject(new NetworkError(new Error('down'))), exchangeSession: vi.fn() })).rejects.toBeInstanceOf(NetworkError)
    const failing = { session: vi.fn().mockRejectedValueOnce(signedOut()).mockRejectedValueOnce(signedOut()), exchangeSession: vi.fn(async () => Promise.reject(new ApiError(500, 'boom'))) }
    await expect(readSession(failing)).rejects.toMatchObject({ status: 500 })
  })

  it('tabs take turns: the second asks again and finds the cookie the first got, spending the refresh cookie once', async () => {
    // A lock that runs one holder at a time, as Web Locks does across tabs.
    let held = Promise.resolve()
    const request = (_name: string, fn: () => Promise<unknown>) => {
      const run = held.then(fn)
      held = run.then(
        () => {},
        () => {},
      )
      return run
    }
    vi.stubGlobal('navigator', { locks: { request } })
    let cookie = false
    const client = {
      session: vi.fn(async () => (cookie ? answer() : Promise.reject(signedOut()))),
      exchangeSession: vi.fn(async () => {
        cookie = true
        return answer()
      }),
    }
    const [a, b] = await Promise.all([readSession(client), readSession(client)])
    expect(a).toEqual(answer())
    expect(b).toEqual(answer())
    expect(client.exchangeSession).toHaveBeenCalledOnce()
  })
})

describe('canAdminister', () => {
  const reader = (...perms: string[]) => ({ can: (p: string) => perms.includes(p) })
  it('is any of the permissions that open a screen in Administration', () => {
    for (const p of ['identity.user.write', 'access.role.write', 'settings.setting.write', 'workwear.backup.read', 'audit.event.read', 'workwear.security_log.read', 'ops.system.read', 'workwear.usage.read', 'launcher.app.admin']) expect(canAdminister(reader(p))).toBe(true)
    expect(canAdminister(reader('identity.user.read', 'catalogue.item.write', 'dashboard.overview.read'))).toBe(false)
  })
})
