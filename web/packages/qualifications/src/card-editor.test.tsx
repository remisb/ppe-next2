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

  it('speaks Lithuanian, a label with no translation in English', () => {
    applyLanguage('lt')
    const root = render()
    expect(button(root, 'Pagrindinė', 'HVAC: nėra, pagrindinė ar papildoma')).toBeTruthy()
    expect(root.textContent).toContain('Pozicijos neįrašytos. Išsaugoti vis tiek galima.')
  })
})
