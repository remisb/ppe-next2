import { describe, expect, it } from 'vitest'

import { forgetOthersRecent } from './recent.ts'

function memory(): Storage {
  const m = new Map<string, string>()
  return {
    get length() {
      return m.size
    },
    clear: () => m.clear(),
    getItem: (k) => m.get(k) ?? null,
    key: (i) => [...m.keys()][i] ?? null,
    removeItem: (k) => void m.delete(k),
    setItem: (k, v) => void m.set(k, v),
  }
}

describe('forgetOthersRecent', () => {
  it("keeps a user's own recent apps and forgets another user's", () => {
    const s = memory()
    forgetOthersRecent('a', s)
    s.setItem('launcher:recent', '["sim-scan"]')
    forgetOthersRecent('a', s)
    expect(s.getItem('launcher:recent')).toBe('["sim-scan"]')
    forgetOthersRecent('b', s)
    expect(s.getItem('launcher:recent')).toBeNull()
  })

  it('does nothing without storage', () => {
    expect(() => forgetOthersRecent('a', undefined)).not.toThrow()
  })
})
