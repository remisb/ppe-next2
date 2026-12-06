import { describe, expect, it } from 'vitest'

import { decodeToken, isTokenExpired } from './auth.ts'

function token(payload: object): string {
  const b64 = btoa(JSON.stringify(payload)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
  return `x.${b64}.y`
}

describe('decodeToken', () => {
  it('reads sub, perms and exp, dropping permissions it does not know', () => {
    expect(decodeToken(token({ sub: 'u1', perms: ['order.order.delete', 'everything'], roles: ['manager'], exp: 100 }))).toEqual({
      sub: 'u1',
      perms: ['order.order.delete'],
      exp: 100,
    })
    expect(decodeToken(token({ sub: 'u1', exp: 100 }))).toEqual({ sub: 'u1', perms: [], exp: 100 })
  })
  it('keeps the permission keys it knows, once; a key from before A11-1 is not one', () => {
    expect(decodeToken(token({ sub: 'u1', perms: ['asset.sim.read', 'sim_cards.read', 'orders.delete', 'asset.sim.read'], exp: 100 }))?.perms).toEqual([
      'asset.sim.read',
    ])
  })
  it('rejects malformed tokens', () => {
    expect(decodeToken('nope')).toBeNull()
    expect(decodeToken('a.!!!.c')).toBeNull()
    expect(decodeToken(token({ perms: [] }))).toBeNull()
  })
  it('checks expiry', () => {
    const claims = { sub: 'u', perms: [], exp: 10 }
    expect(isTokenExpired(claims, 9_000)).toBe(false)
    expect(isTokenExpired(claims, 10_000)).toBe(true)
  })
})
