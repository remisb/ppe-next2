import type { Topology, TopologyHolding } from '@ppe/api-client'
import { applyLanguage } from '@ppe/i18n'
import { draftFindings, draftOf, type PickerDraft } from '@ppe/topology'
import { act, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'

import seedJSON from '../../../../internal/competence/topology/seed.json' with { type: 'json' }

import { QualificationPicker } from './picker.tsx'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const seed = seedJSON as Topology
let held: TopologyHolding[] = []

/** The picker as a screen holds it: the draft kept, the problems shown, the card as saved for Start over. */
function Harness({ start = [], mode = 'card' }: { start?: TopologyHolding[]; mode?: 'card' | 'filter' }) {
  const [saved] = useState<PickerDraft>(() => draftOf(seed, start))
  const [draft, setDraft] = useState<PickerDraft>(saved)
  const found = draftFindings(seed, draft.holdings, start, [])
  held = draft.holdings
  return (
    <form onSubmit={(e) => e.preventDefault()}>
      <QualificationPicker topology={seed} draft={draft} saved={saved} problems={found.problems} warnings={found.warnings} shown onChange={setDraft} mode={mode} />
    </form>
  )
}

let unmount = () => {}
function render(start: TopologyHolding[] = [], mode: 'card' | 'filter' = 'card') {
  const container = document.body.appendChild(document.createElement('div'))
  const root = createRoot(container)
  act(() => root.render(<Harness start={start} mode={mode} />))
  unmount = () => {
    act(() => root.unmount())
    container.remove()
  }
  return container
}
afterEach(() => {
  unmount()
  applyLanguage('en')
})

const button = (root: HTMLElement, name: string) => {
  const found = [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => (b.getAttribute('aria-label') ?? b.textContent?.trim()) === name)
  if (!found) throw new Error(`no button ${name}`)
  return found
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
/** Presses key in the box; answers whether its default (submitting the form, closing a sheet) was let through. */
const press = (root: HTMLElement, key: string) => {
  let through = true
  act(() => {
    through = box(root).dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
  })
  return through
}
const choose = (root: HTMLElement, typed: string) => {
  type(root, typed)
  expect(press(root, 'Enter')).toBe(false)
}
const options = (root: HTMLElement) => [...root.querySelectorAll('[role="option"]')].map((o) => o.textContent)
const cards = (root: HTMLElement) => [...root.querySelectorAll('li[aria-label]')].map((c) => c.getAttribute('aria-label'))
const keys = (hs: readonly TopologyHolding[]) => hs.map((h) => `${h.path}:${h.tag}${h.record ? '@' : ''}${h.role ? `(${h.role})` : ''}`).sort()

describe('QualificationPicker', () => {
  it('starts in Positions with nothing chosen; the first position chosen is Main and becomes the box\'s card', () => {
    const root = render()
    expect(root.textContent).toContain('Nothing chosen yet. Type a position to start.')
    expect(box(root).getAttribute('aria-label')).toBe('Add a tag to Positions')
    // Tabbing to the box opens nothing; a click does.
    act(() => box(root).focus())
    expect(box(root).getAttribute('aria-expanded')).toBe('false')
    click(box(root))
    expect(options(root).map((o) => o?.split('Main')[0])).toEqual(['Pipefitter', 'Steel Fitter', 'Welder', 'HVAC', 'Electrician'])
    choose(root, 'pipe')
    expect(held).toEqual([{ path: 'positions', tag: 'pipefitter', role: 'main' }])
    expect(cards(root)).toEqual(['Pipefitter (Main)'])
    expect(box(root).getAttribute('aria-label')).toBe('Add a tag to Pipefitter')
    expect(options(root).some((o) => o?.includes('Work Type'))).toBe(false)
  })

  it("two positions: each card offers only its own; ↑ makes the second Main; removing it keeps the other's choices", () => {
    const root = render()
    choose(root, 'pipefitter')
    choose(root, '1st')
    // With the list open, pressing a list's button keeps the focus in the box (the list does not close under the pointer).
    let through = true
    act(() => {
      through = button(root, 'Positions').dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true }))
    })
    expect(through).toBe(false)
    expect(box(root).getAttribute('aria-expanded')).toBe('true')
    click(button(root, 'Positions'))
    choose(root, 'steel')
    expect(cards(root)).toEqual(['Pipefitter (Main)', 'Steel Fitter (Additional)'])
    choose(root, 'constr')
    expect(keys(held)).toEqual(['positions/pipefitter/level:l1', 'positions/steel_fitter/work_type:construction', 'positions:pipefitter(main)', 'positions:steel_fitter(additional)'])
    click(button(root, 'Move Steel Fitter up'))
    expect(cards(root)).toEqual(['Steel Fitter (Main)', 'Pipefitter (Additional)'])
    expect(keys(held)).toContain('positions:steel_fitter(main)')
    click(button(root, 'Remove Steel Fitter (Main)'))
    expect(keys(held)).toEqual(['positions/pipefitter/level:l1', 'positions:pipefitter(main)'])
  })

  it('says what is still required, required tags first; Enter chooses, never submits; Escape closes the list only', () => {
    const root = render([
      { path: 'positions', tag: 'pipefitter', role: 'main' },
      { path: 'positions/pipefitter/pf_skills', tag: 'tack_welding' },
    ])
    expect(root.textContent).toContain('Required · Pipefitter › Pipefitter Skills › Tack Welding › Methods')
    expect(press(root, 'ArrowDown')).toBe(false)
    expect(options(root)[0]).toBe('MMAPipefitter › Pipefitter Skills › Tack Welding › Methods · required')
    expect(press(root, 'Enter')).toBe(false)
    expect(held).toContainEqual({ path: 'positions/pipefitter/pf_skills/tack_welding/methods', tag: 'mma' })
    expect(root.textContent).not.toContain('Required ·')
    expect(press(root, 'Escape')).toBe(false)
    expect(box(root).getAttribute('aria-expanded')).toBe('false')
    expect(press(root, 'Escape')).toBe(true)
  })

  it('a list is opened by typing its name; a Process starts a Welding Capability record; changing it keeps the record\'s Scope; two records stay apart', () => {
    const root = render()
    type(root, 'weld')
    expect(options(root)[0]).toBe('Welding Capabilityopen its list')
    press(root, 'Enter')
    expect(box(root).getAttribute('aria-label')).toBe('Add a tag to Welding Capability')
    choose(root, 'tig')
    choose(root, 'pipe')
    click(button(root, 'Welding Capability'))
    choose(root, 'mma')
    choose(root, 'plate')
    expect(cards(root)).toEqual(['TIG', 'MMA'])
    const second = held.filter((h) => h.record === held.find((x) => x.tag === 'mma')?.record)
    // Back to TIG's card: MIG/MAG replaces TIG, Pipe stays; MMA's record is untouched.
    click(button(root, 'TIG'))
    type(root, 'mig')
    expect(options(root)[0]).toContain('replaces TIG')
    press(root, 'Enter')
    expect(cards(root)).toEqual(['MIG/MAG', 'MMA'])
    const first = held.find((h) => h.tag === 'mig_mag')?.record
    expect(held.filter((h) => h.record === first).map((h) => h.tag).sort()).toEqual(['mig_mag', 'pipe'])
    expect(held.filter((h) => h.record === second[0]?.record)).toEqual(second)
  })

  it('Undo last edit steps back; Start over returns to the card as saved', () => {
    const root = render([{ path: 'other/systems', tag: 'hydraulics' }])
    expect(button(root, 'Undo last edit').disabled).toBe(true)
    expect(button(root, 'Start over').disabled).toBe(true)
    click(button(root, 'Other Skills'))
    choose(root, 'gas')
    choose(root, 'driving')
    expect(keys(held)).toEqual(['other/cutting:gas_torch', 'other/driving:driving', 'other/systems:hydraulics'])
    click(button(root, 'Undo last edit'))
    expect(keys(held)).toEqual(['other/cutting:gas_torch', 'other/systems:hydraulics'])
    click(button(root, 'Start over'))
    expect(keys(held)).toEqual(['other/systems:hydraulics'])
    // Start over is itself undone.
    click(button(root, 'Undo last edit'))
    expect(keys(held)).toEqual(['other/cutting:gas_torch', 'other/systems:hydraulics'])
  })

  it("a chip's description by its ⓘ, without taking it away; × takes it away with what is under it", () => {
    const root = render([
      { path: 'positions', tag: 'pipefitter', role: 'main' },
      { path: 'positions/pipefitter/pf_skills', tag: 'tack_welding' },
      { path: 'positions/pipefitter/pf_skills/tack_welding/methods', tag: 'tig' },
    ])
    click(button(root, 'What Tack Welding means'))
    expect([...root.querySelectorAll('[role="note"]')].map((n) => n.textContent)).toContain('Tack Welding: Short welds that hold parts in place before the full weld.×')
    expect(held).toHaveLength(3)
    click(button(root, 'Remove Tack Welding from Pipefitter › Pipefitter Skills'))
    expect(held).toEqual([{ path: 'positions', tag: 'pipefitter', role: 'main' }])
  })

  it('taking away a Main a newer version took away makes the next position Main', () => {
    const root = render([
      { path: 'positions', tag: 'scaffolder', role: 'main' },
      { path: 'positions', tag: 'welder', role: 'additional' },
    ])
    expect(cards(root)).toEqual(['Welder (Additional)'])
    click(button(root, 'Take away Positions › scaffolder'))
    expect(held).toEqual([{ path: 'positions', tag: 'welder', role: 'main' }])
    expect(cards(root)).toEqual(['Welder (Main)'])
  })

  it('lists a choice a newer version took away, which only taking away fixes', () => {
    const gone: TopologyHolding = { path: 'welding/finish', tag: 'polished', record: 'r1' }
    const root = render([{ path: 'other/systems', tag: 'hydraulics' }, gone])
    const stale = root.querySelector('[aria-label="No longer in the qualifications topology"]')
    expect(stale?.textContent).toContain('Welding Capability › finish › polished')
    click(button(root, 'Take away Welding Capability › finish › polished'))
    expect(held).toEqual([{ path: 'other/systems', tag: 'hydraulics' }])
    expect(root.querySelector('[aria-label="No longer in the qualifications topology"]')).toBeNull()
  })

  it('as a filter (WARE-90): no Main or Additional, no reordering, no Required line or Start over', () => {
    const root = render([], 'filter')
    expect(root.textContent).toContain('Each card is one condition.')
    expect(options(root)).toEqual([])
    click(box(root))
    expect(options(root)[0]).toBe('PipefitterPositions')
    choose(root, 'pipe')
    choose(root, 'tack')
    expect(cards(root)).toEqual(['Pipefitter'])
    expect(root.textContent).not.toContain('Main')
    expect(root.textContent).not.toContain('Required ·')
    expect(root.querySelector('button[aria-label="Move Pipefitter up"]')).toBeNull()
    expect([...root.querySelectorAll('button')].some((b) => b.textContent === 'Start over')).toBe(false)
    expect(button(root, 'Undo last edit').disabled).toBe(false)
  })

  it('speaks Lithuanian, a label with no translation in English', () => {
    applyLanguage('lt')
    const root = render([{ path: 'positions', tag: 'hvac', role: 'main' }])
    expect(cards(root)).toEqual(['HVAC (Pagrindinė)'])
    expect(button(root, 'Atšaukti paskutinį keitimą')).toBeTruthy()
  })
})
