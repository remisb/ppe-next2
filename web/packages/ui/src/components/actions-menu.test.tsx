import { act, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'

import type { RecordAction } from '../lib/record-actions.ts'
import { ActionsMenu, filterGroups, groupActions } from './actions-menu.tsx'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let unmount = () => {}
function render(node: ReactNode) {
  const container = document.body.appendChild(document.createElement('div'))
  const root = createRoot(container)
  act(() => root.render(node))
  unmount = () => {
    act(() => root.unmount())
    container.remove()
  }
  return container
}
afterEach(() => unmount())

const ran: string[] = []
const action = (id: string, label: string, group: string, more: Partial<RecordAction> = {}): RecordAction => ({
  id,
  label,
  group,
  place: 'menu',
  run: () => ran.push(id),
  ...more,
})

const actions = [
  action('newOrder', 'New Order', 'Workwear'),
  action('editSizes', 'Edit Sizes', 'Workwear'),
  action('giveSim', 'Give SIM', 'Company assets'),
  action('merge', 'Merge with…', 'Record', { asks: true }),
  action('delete', 'Delete employee…', 'Record', { destructive: true, disabledReason: 'Holds SIM-000001' }),
  action('loose', 'No group', ''),
]

describe('groupActions and filterGroups', () => {
  it('groups by area in the order the actions first name them, leaving out an action with none', () => {
    expect(groupActions(actions).map((g) => [g.label, g.actions.map((a) => a.id)])).toEqual([
      ['Workwear', ['newOrder', 'editSizes']],
      ['Company assets', ['giveSim']],
      ['Record', ['merge', 'delete']],
    ])
  })

  it('keeps what has the words typed, in its name or its area, as ⌘K does', () => {
    const groups = groupActions(actions)
    expect(filterGroups(groups, '').length).toBe(3)
    expect(filterGroups(groups, ' SIZES ').map((g) => g.actions.map((a) => a.id))).toEqual([['editSizes']])
    expect(filterGroups(groups, 'record').flatMap((g) => g.actions.map((a) => a.id))).toEqual(['merge', 'delete'])
    expect(filterGroups(groups, 'nothing like it')).toEqual([])
  })
})

describe('ActionsMenu', () => {
  const words = { label: 'Actions', search: 'Search actions', noMatch: (q: string) => `Nothing matches “${q}”.` }
  const key = (el: Element, k: string) => act(() => void el.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true })))
  const openMenu = async (c: HTMLElement) => {
    await act(async () => c.querySelector('button')?.click())
    return document.querySelector<HTMLInputElement>('input[role="combobox"]')!
  }

  it('opens on a search box over the grouped list; the arrows mark an action and Enter runs it', async () => {
    ran.length = 0
    const c = render(<ActionsMenu groups={groupActions(actions)} words={words} />)
    expect(c.querySelector('button')?.textContent).toBe('Actions')
    const box = await openMenu(c)
    expect(box.getAttribute('aria-label')).toBe('Search actions')
    const list = document.getElementById(box.getAttribute('aria-controls')!)
    expect(list?.getAttribute('role')).toBe('listbox')
    expect([...list!.querySelectorAll('[role="group"]')].map((g) => g.getAttribute('aria-label'))).toEqual(['Workwear', 'Company assets', 'Record'])
    // The first is marked; the arrows move the mark, the box keeps the focus.
    const marked = () => document.getElementById(box.getAttribute('aria-activedescendant')!)?.textContent
    expect(marked()).toBe('New Order')
    key(box, 'ArrowDown')
    expect(marked()).toBe('Edit Sizes')
    key(box, 'ArrowUp')
    key(box, 'ArrowUp')
    expect(marked()).toBe('Delete employee…')
    key(box, 'Home')
    key(box, 'ArrowDown')
    key(box, 'Enter')
    expect(ran).toEqual(['editSizes'])
  })

  it('narrows to what is typed, says when nothing matches, and never runs a disabled action', async () => {
    ran.length = 0
    const c = render(<ActionsMenu groups={groupActions(actions)} words={words} />)
    const box = await openMenu(c)
    const type = (v: string) =>
      act(() => {
        Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set?.call(box, v)
        box.dispatchEvent(new Event('input', { bubbles: true }))
      })
    type('delete')
    const options = () => [...document.querySelectorAll('[role="option"]')]
    expect(options().map((o) => o.textContent)).toEqual(['Delete employee…'])
    expect(options()[0]?.getAttribute('aria-disabled')).toBe('true')
    expect(options()[0]?.getAttribute('title')).toBe('Holds SIM-000001')
    key(box, 'Enter')
    expect(ran).toEqual([])
    type('zzz')
    expect(document.querySelector('[role="listbox"]')?.textContent).toBe('Nothing matches “zzz”.')
  })
})
