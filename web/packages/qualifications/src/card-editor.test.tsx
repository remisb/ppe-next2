import type { Topology, TopologyHolding } from '@ppe/api-client'
import { applyLanguage } from '@ppe/i18n'
import { draftFindings } from '@ppe/topology'
import { act, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'

import seedJSON from '../../../../internal/competence/topology/seed.json' with { type: 'json' }

import { CardEditor } from './card-editor.tsx'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const seed = seedJSON as Topology
let held: TopologyHolding[] = []

/** The editor as a screen holds it: the choices and the added records kept, the problems shown. */
function Harness({ start = [] }: { start?: TopologyHolding[] }) {
  const [holdings, setHoldings] = useState<TopologyHolding[]>(start)
  const [records, setRecords] = useState<string[]>([])
  const found = draftFindings(seed, holdings, [], records)
  held = holdings
  return (
    <CardEditor
      topology={seed}
      holdings={holdings}
      records={records}
      problems={found.problems}
      warnings={found.warnings}
      shown
      onChange={setHoldings}
      onRecordsChange={setRecords}
    />
  )
}

let unmount = () => {}
function render(start: TopologyHolding[] = []) {
  const container = document.body.appendChild(document.createElement('div'))
  const root = createRoot(container)
  act(() => root.render(<Harness start={start} />))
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

const button = (root: HTMLElement, name: string, within: string | null = null) => {
  const scope = within ? root.querySelector<HTMLElement>(`[aria-label="${within}"]`) : root
  const found = [...(scope?.querySelectorAll<HTMLButtonElement>('button') ?? [])].find((b) => (b.getAttribute('aria-label') ?? b.textContent?.trim()) === name)
  if (!found) throw new Error(`no button ${name}`)
  return found
}
const click = (b: HTMLElement) => act(() => b.click())

/** Add a tag's box for a part of the card ("Pipefitter", "Welding Capability · Record 1"). */
const finder = (root: HTMLElement, part: string) => {
  const box = root.querySelector<HTMLInputElement>(`input[role="combobox"][aria-label="Add a tag to ${part}"]`)
  if (!box) throw new Error(`no Add a tag to ${part}`)
  return box
}
const type = (box: HTMLInputElement, text: string) =>
  act(() => {
    box.focus()
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set?.call(box, text)
    box.dispatchEvent(new Event('input', { bubbles: true }))
  })
/** Presses key in the box; answers whether the key's default (submitting the form, closing the sheet) was let through. */
const press = (box: HTMLInputElement, key: string) => {
  let through = true
  act(() => {
    through = box.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
  })
  return through
}
const options = (box: HTMLInputElement) =>
  [...(document.getElementById(box.getAttribute('aria-controls') ?? '')?.querySelectorAll('[role="option"]') ?? [])].map((o) => o.textContent)
const keys = (hs: readonly TopologyHolding[]) => hs.map((h) => `${h.path}:${h.tag}${h.record ? '@' : ''}${h.role ? `(${h.role})` : ''}`).sort()

describe('CardEditor', () => {
  it('starts with the top-level groups and the amber note for no position', () => {
    const root = render()
    const sections = [...root.querySelectorAll('section')].map((s) => s.getAttribute('aria-label'))
    expect(sections).toEqual(['Positions', 'Welding Capability', 'Other Skills'])
    expect(root.querySelector('[role="note"]')?.textContent).toContain('No position recorded. You can still save.')
    expect(root.textContent).not.toContain('Level')
  })

  it('opens a held position\'s groups, a held tag\'s, and says what a required one lacks', () => {
    const root = render()
    click(button(root, 'Main', 'Pipefitter: not held, Main or Additional'))
    expect(held).toEqual([{ path: 'positions', tag: 'pipefitter', role: 'main' }])
    expect(root.textContent).toContain('Level')
    expect(root.textContent).toContain('Pipefitter Skills')
    click(button(root, 'Tack Welding'))
    expect(root.textContent).toContain('Methods')
    expect([...root.querySelectorAll('[role="alert"]')].map((a) => a.textContent)).toContain('Choose at least one.')
    // Taking Pipefitter away takes the choices under it.
    click(button(root, 'Not held', 'Pipefitter: not held, Main or Additional'))
    expect(held).toEqual([])
    expect(root.textContent).not.toContain('Methods')
  })

  it('shows a tag\'s description by its ⓘ, without choosing it', () => {
    const root = render()
    click(button(root, 'Main', 'Pipefitter: not held, Main or Additional'))
    const notes = () => [...root.querySelectorAll('[role="note"]')].map((n) => n.textContent)
    click(button(root, 'What Iso Drawing means'))
    expect(notes()).toContain('Iso Drawing: Reads isometric drawings.×')
    expect(held.some((h) => h.tag === 'isometric')).toBe(false)
    click(button(root, 'Close'))
    expect(notes().some((n) => n?.includes('Reads isometric drawings.'))).toBe(false)
  })

  it('adds and removes a Welding Capability record, its Process required', () => {
    const root = render()
    click(button(root, 'Add Welding Capability'))
    expect(root.textContent).toContain('Record 1')
    expect(root.textContent).toContain('Fix the choices marked in red before saving.')
    click(button(root, 'Remove record 1'))
    expect(root.textContent).not.toContain('Record 1')
    expect(root.textContent).toContain('None recorded.')
  })

  it('lists a choice a newer version took away, which only taking away fixes', () => {
    const gone: TopologyHolding = { path: 'welding/finish', tag: 'polished', record: 'r1' }
    const root = render([{ path: 'other/systems', tag: 'hydraulics' }, gone])
    const box = root.querySelector('[aria-label="No longer in the qualifications topology"]')
    expect(box?.textContent).toContain('Welding Capability › finish › polished')
    click(button(root, 'Take away Welding Capability › finish › polished'))
    expect(held).toEqual([{ path: 'other/systems', tag: 'hydraulics' }])
    expect(root.querySelector('[aria-label="No longer in the qualifications topology"]')).toBeNull()
  })

  it("Add a tag offers each position only its own tags, Enter choosing at that position's path without submitting", () => {
    const root = render()
    click(button(root, 'Main', 'Pipefitter: not held, Main or Additional'))
    click(button(root, 'Main', 'Steel Fitter: not held, Main or Additional'))
    // The earlier Main is kept as Additional.
    expect(keys(held)).toEqual(['positions:pipefitter(additional)', 'positions:steel_fitter(main)'])
    const pipe = finder(root, 'Pipefitter')
    // Tabbing to it opens nothing; a click (or a tap, typing, ↓) does.
    act(() => pipe.focus())
    expect(pipe.getAttribute('aria-expanded')).toBe('false')
    click(pipe)
    expect(pipe.getAttribute('aria-expanded')).toBe('true')
    expect(options(pipe).map((o) => o?.split('Level')[0])).toContain('1st')
    expect(options(pipe).some((o) => o?.includes('Work Type'))).toBe(false)
    type(pipe, 'level')
    expect(options(pipe)).toHaveLength(3)
    expect(press(pipe, 'ArrowDown')).toBe(false)
    expect(press(pipe, 'Enter')).toBe(false)
    expect(keys(held)).toContain('positions/pipefitter/level:l15')
    expect(keys(held).filter((k) => k.includes('steel_fitter/'))).toEqual([])
    // The box empties for the next choice; a group of one, once chosen, is no longer offered; Steel Fitter's own Level still is.
    expect(pipe.value).toBe('')
    expect(options(pipe)).toEqual(['Iso DrawingPipefitter SkillsReads isometric drawings.', 'Tack WeldingPipefitter SkillsShort welds that hold parts in place before the full weld.'])
    const steel = finder(root, 'Steel Fitter')
    type(steel, 'level')
    expect(options(steel)).toHaveLength(3)
    // Escape closes the list, not the sheet; again, with the list closed, it is let through.
    expect(press(steel, 'Escape')).toBe(false)
    expect(steel.getAttribute('aria-expanded')).toBe('false')
    expect(press(steel, 'Escape')).toBe(true)
    // Taking Steel Fitter away takes only its own choices.
    click(button(root, 'Not held', 'Steel Fitter: not held, Main or Additional'))
    expect(keys(held)).toEqual(['positions/pipefitter/level:l15', 'positions:pipefitter(additional)'])
  })

  it('says what a part still requires, required tags first, and goes quiet once chosen', () => {
    const root = render([
      { path: 'positions', tag: 'pipefitter', role: 'main' },
      { path: 'positions/pipefitter/pf_skills', tag: 'tack_welding' },
    ])
    expect(root.textContent).toContain('Still required: Pipefitter Skills › Tack Welding › Methods')
    const pipe = finder(root, 'Pipefitter')
    expect(press(pipe, 'ArrowDown')).toBe(false)
    expect(options(pipe)[0]).toBe('MMAPipefitter Skills › Tack Welding › Methods · required')
    click(document.querySelector<HTMLElement>(`#${CSS.escape(pipe.getAttribute('aria-controls') ?? '')} [role="option"]`) as HTMLElement)
    expect(held).toContainEqual({ path: 'positions/pipefitter/pf_skills/tack_welding/methods', tag: 'mma' })
    expect(root.textContent).not.toContain('Still required')
  })

  it('keeps two Welding Capability records apart', () => {
    const root = render([
      { path: 'welding/process', tag: 'tig', record: 'r1' },
      { path: 'welding/scope', tag: 'pipe', record: 'r1' },
      { path: 'welding/process', tag: 'mma', record: 'r2' },
      { path: 'welding/scope', tag: 'plate', record: 'r2' },
    ])
    const before = held.filter((h) => h.record === 'r2')
    const first = finder(root, 'Welding Capability · Record 1')
    type(first, 'stainless')
    press(first, 'Enter')
    expect(held).toContainEqual({ path: 'welding/material', tag: 'stainless', record: 'r1' })
    expect(held.filter((h) => h.record === 'r2')).toEqual(before)
    // Record 1's process is chosen (a group of one): not offered there, still in record 2's chips.
    expect(options(first).some((o) => o?.startsWith('MIG/MAG'))).toBe(false)
  })

  it('speaks Lithuanian, a label with no translation in English', () => {
    applyLanguage('lt')
    const root = render()
    expect(button(root, 'Pagrindinė', 'HVAC: nėra, pagrindinė ar papildoma')).toBeTruthy()
    expect(root.textContent).toContain('Pozicijos neįrašytos. Išsaugoti vis tiek galima.')
  })
})
