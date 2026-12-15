import { describe, expect, it } from 'vitest'

import { applyNavWidth, loadNavWidth, saveNavWidth } from './nav-width.ts'

describe('nav width', () => {
  it('is full until a user picks narrow, and is kept per user', () => {
    const storage = window.localStorage
    storage.clear()
    expect(loadNavWidth('u1', storage)).toBe('full')
    saveNavWidth('u1', 'narrow', storage)
    expect(loadNavWidth('u1', storage)).toBe('narrow')
    expect(loadNavWidth('u2', storage)).toBe('full')
    saveNavWidth('u1', 'full', storage)
    expect(storage.length).toBe(0)
  })

  it('ignores a value it does not know', () => {
    window.localStorage.setItem('ppe.nav.u1', 'wide')
    expect(loadNavWidth('u1')).toBe('full')
  })

  it('marks the page for the sidebar: and rail: variants, and clears it on sign out', () => {
    applyNavWidth('narrow')
    expect(document.documentElement.dataset['nav']).toBe('narrow')
    applyNavWidth(null)
    expect(document.documentElement.dataset['nav']).toBeUndefined()
  })
})
