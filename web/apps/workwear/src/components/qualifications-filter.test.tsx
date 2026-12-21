import type { Topology, TopologyHolding } from '@ppe/api-client'
import { act, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'

import seedJSON from '../../../../../internal/competence/topology/seed.json' with { type: 'json' }

import {
  filterCount,
  isQualificationFiltering,
  matchesQualificationFilter,
  noQualificationFilter,
  type PeopleQualificationFilter,
  QualificationsFilter,
} from './qualifications-filter'
import { matchTagOptions, tagOptions } from './qualifications-tag-field'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

// The sheet's <dialog> as a browser opens it.
HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
  this.open = true
}
HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
  this.open = false
}

const seed = seedJSON as Topology
let current: PeopleQualificationFilter = noQualificationFilter

function Screen() {
  const [value, setValue] = useState<PeopleQualificationFilter>(noQualificationFilter)
  current = value
  return <QualificationsFilter topology={seed} value={value} onChange={setValue} />
}

let unmount = () => {}
function render() {
  const container = document.body.appendChild(document.createElement('div'))
  const root = createRoot(container)
  act(() => root.render(<Screen />))
  unmount = () => {
    act(() => root.unmount())
    container.remove()
  }
  return container
}
afterEach(() => unmount())

const button = (root: HTMLElement, name: string) => {
  const found = [...root.querySelectorAll<HTMLButtonElement>('button, [role="tab"]')].find((b) => (b.getAttribute('aria-label') ?? b.textContent?.trim()) === name)
  if (!found) throw new Error(`no button ${name}`)
  return found as HTMLButtonElement
}
const click = (b: HTMLElement) => act(() => b.click())
const box = (root: HTMLElement) => root.querySelector<HTMLInputElement>('input[role="combobox"]') as HTMLInputElement
const type = (root: HTMLElement, text: string) =>
  act(() => {
    const b = box(root)
    b.focus()
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set?.call(b, text)
    b.dispatchEvent(new Event('input', { bubbles: true }))
  })
const press = (root: HTMLElement, key: string) => {
  let through = true
  act(() => {
    through = box(root).dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
  })
  return through
}
const choose = (root: HTMLElement, typed: string) => {
  type(root, typed)
  press(root, 'Enter')
}

describe('Filter by qualifications (WARE-90)', () => {
  it('opens on B - qualification; its cards filter by OR, or by AND when chosen', () => {
    const root = render()
    click(button(root, 'Qualifications'))
    const tabs = [...root.querySelectorAll('[role="tab"]')].map((tab) => `${tab.textContent}${tab.getAttribute('aria-selected') === 'true' ? '*' : ''}`)
    expect(tabs).toEqual(['B - qualification*', 'A - Tag field', 'Old'])
    choose(root, 'pipefitter')
    choose(root, '1st')
    click(button(root, 'Other Skills'))
    choose(root, 'hydraulics')
    expect(current.tab).toBe('picker')
    expect(filterCount(seed, current)).toBe(2)
    expect(button(root, 'Qualifications (2)')).toBeTruthy()
    const pipefitter1st: TopologyHolding[] = [
      { path: 'positions', tag: 'pipefitter', role: 'main' },
      { path: 'positions/pipefitter/level', tag: 'l1' },
    ]
    expect(matchesQualificationFilter(seed, pipefitter1st, current)).toBe(true)
    // With a tag box focused, pressing a button keeps the focus there: the list stays, so the centred sheet does not move under the pointer.
    act(() => box(root).focus())
    for (const name of ['AND', 'Done']) {
      let through = true
      act(() => {
        through = button(root, name).dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true }))
      })
      expect(through, name).toBe(false)
    }
    click(button(root, 'AND'))
    expect(current.picker.join).toBe('and')
    expect(root.textContent).toContain('Only people matching every card are shown.')
    expect(matchesQualificationFilter(seed, pipefitter1st, current)).toBe(false)
    expect(matchesQualificationFilter(seed, [...pipefitter1st, { path: 'other/systems', tag: 'hydraulics' }], current)).toBe(true)
    // Clear empties the open tab's choice, keeping AND.
    click(button(root, 'Clear'))
    expect(isQualificationFiltering(current)).toBe(false)
    expect(current.picker.join).toBe('and')
  })

  it('A - Tag field: chips inside the box, the welding ones in one record; Backspace takes the last away; Escape closes only the list; Old shows the same choice', () => {
    const root = render()
    click(button(root, 'Qualifications'))
    click(button(root, 'A - Tag field'))
    expect(current.tab).toBe('tags')
    type(root, 'tig')
    const groups = [...root.querySelectorAll('[role="listbox"] [role="group"]')].map((g) => g.getAttribute('aria-label'))
    expect(groups).toEqual(['Positions', 'Welding Capability'])
    // The second TIG: Welding Capability's, inside one record.
    press(root, 'ArrowDown')
    press(root, 'Enter')
    choose(root, 'stainless')
    choose(root, 'hydraulics')
    expect(current.tags).toEqual({ tags: ['hydraulics'], welding: ['tig', 'stainless'] })
    expect(root.textContent).toContain('Welding Capability, one record:')
    expect(press(root, 'Backspace')).toBe(false)
    expect(current.tags).toEqual({ tags: [], welding: ['tig', 'stainless'] })
    click(button(root, 'Remove Stainless'))
    expect(current.tags.welding).toEqual(['tig'])
    type(root, 'pla')
    expect(press(root, 'Escape')).toBe(false)
    expect(box(root).getAttribute('aria-expanded')).toBe('false')
    // Old edits the same choice: TIG pressed under Welding Capability.
    click(button(root, 'Old'))
    const welding = root.querySelector('[aria-label="Welding Capability"]')
    expect([...(welding?.querySelectorAll('button[aria-pressed="true"]') ?? [])].map((b) => b.textContent)).toEqual(['TIG'])
    expect(filterCount(seed, current)).toBe(1)
  })

  it('the tag field offers a shared tag once per list, retired tags too, found by any language or group', () => {
    const retired: Topology = { ...seed, tags: seed.tags.map((x) => (x.code === 'plastic' ? { ...x, retired: true } : x)) }
    const all = tagOptions(retired, 'en')
    expect(all.filter((o) => o.tag.code === 'mma').map((o) => `${o.section}:${o.where}:${o.record}`)).toEqual(['Positions:Methods:false', 'Welding Capability:Process:true'])
    expect(all.filter((o) => o.tag.code === 'l1').map((o) => o.where)).toEqual(['Level'])
    expect(all.some((o) => o.tag.code === 'plastic')).toBe(true)
    expect(matchTagOptions(all, 'MATERIAL').map((o) => o.tag.code)).toEqual(['black', 'stainless', 'cunife', 'aluminum', 'plastic'])
  })
})
