import type { Employee, QualificationsView, Topology, TopologyHolding, TopologyVersion } from '@ppe/api-client'
import { ApiError } from '@ppe/api-client'
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'

import seedJSON from '../../../../../internal/competence/topology/seed.json' with { type: 'json' }

import { QualificationsSection, useQualificationsEdit } from './qualifications'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const client = {
  qualifications: {
    saveCard: vi.fn<(id: string, hs: TopologyHolding[]) => Promise<QualificationsView>>(),
    topology: vi.fn<() => Promise<TopologyVersion>>(),
  },
}
vi.mock('@ppe/app-shell', () => ({ useApi: () => ({ client }) }))

const v1 = seedJSON as Topology
const version = (n: number, body: Topology): TopologyVersion => ({
  number: n,
  state: 'published',
  note: '',
  created_at: '',
  created_by_user_id: null,
  updated_at: '',
  updated_by_user_id: null,
  published_at: '',
  published_by_user_id: null,
  body,
})
const saved: TopologyHolding[] = [
  { path: 'positions', tag: 'welder', role: 'main' },
  { path: 'welding/process', tag: 'tig', record: 'r1' },
  { path: 'welding/scope', tag: 'pipe', record: 'r1' },
  { path: 'welding/material', tag: 'black', record: 'r1' },
]
const card: QualificationsView = {
  employee_id: 'e1',
  holdings: saved,
  topology_version: 1,
  updated_at: null,
  updated_by_user_id: null,
  latest_version: 1,
  problems: [],
  warnings: [],
}
const employee = { id: 'e1', full_name: 'Test Person' } as Employee
let savedMessage = ''

/** The Qualifications tab as the employee's record holds it. */
function Tab() {
  const edit = useQualificationsEdit(employee, { card, topology: v1 }, (_c, m) => {
    savedMessage = m
  })
  return <QualificationsSection data={{ card, topology: v1 }} error={undefined} edit={edit} />
}

let unmount = () => {}
function render() {
  const container = document.body.appendChild(document.createElement('div'))
  const root = createRoot(container)
  act(() => root.render(<Tab />))
  unmount = () => {
    act(() => root.unmount())
    container.remove()
  }
  return container
}
afterEach(() => {
  unmount()
  vi.clearAllMocks()
  savedMessage = ''
})

const flush = () => act(async () => {})
const button = (root: HTMLElement, name: string) => {
  const found = [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => (b.getAttribute('aria-label') ?? b.textContent?.trim()) === name)
  if (!found) throw new Error(`no button ${name}`)
  return found
}
const click = (b: HTMLElement) => act(() => b.click())
const choose = (root: HTMLElement, typed: string) => {
  const box = root.querySelector<HTMLInputElement>('input[role="combobox"]') as HTMLInputElement
  act(() => {
    box.focus()
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set?.call(box, typed)
    box.dispatchEvent(new Event('input', { bubbles: true }))
  })
  act(() => {
    box.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }))
  })
}
const submit = (root: HTMLElement) => act(() => (root.querySelector('form') as HTMLFormElement).requestSubmit())
const sent = (call: number) => (client.qualifications.saveCard.mock.calls[call]?.[1] ?? []).map((h) => `${h.path}:${h.tag}`).sort()

describe('Edit Qualifications in place', () => {
  it('Edit turns the tab into the picker; Save sends the choices; Cancel sends nothing', async () => {
    const root = render()
    expect(root.querySelector('form')).toBeNull()
    click(button(root, 'Edit Qualifications…'))
    expect(root.querySelector('form[aria-label="Edit Qualifications"]')).not.toBeNull()
    click(button(root, 'Other Skills'))
    choose(root, 'hydraulics')
    click(button(root, 'Cancel'))
    expect(root.querySelector('form')).toBeNull()
    expect(client.qualifications.saveCard).not.toHaveBeenCalled()
    // Editing again starts from the card as saved.
    click(button(root, 'Edit Qualifications…'))
    expect(root.textContent).not.toContain('Hydraulics')
    click(button(root, 'Other Skills'))
    choose(root, 'hydraulics')
    client.qualifications.saveCard.mockResolvedValueOnce(card)
    submit(root)
    await flush()
    expect(sent(0)).toEqual(['other/systems:hydraulics', 'positions:welder', 'welding/material:black', 'welding/process:tig', 'welding/scope:pipe'])
    expect(savedMessage).toBe('Test Person’s qualifications saved.')
    expect(root.querySelector('form')).toBeNull()
  })

  it('a save refused against a newer version: the card built from it, the unsaved edit kept, the choice it took away listed', async () => {
    const root = render()
    click(button(root, 'Edit Qualifications…'))
    click(button(root, 'Other Skills'))
    choose(root, 'hydraulics')
    // Version 2: Plastic Welding retired, Black taken out of Material.
    const v2: Topology = {
      ...v1,
      tags: v1.tags.map((tg) => (tg.code === 'plastic_welding' ? { ...tg, retired: true } : tg)),
      groups: v1.groups.map((g) => (g.code === 'material' ? { ...g, tags: g.tags.filter((x) => x !== 'black') } : g)),
    }
    client.qualifications.saveCard.mockRejectedValueOnce(
      new ApiError(400, 'invalid', undefined, undefined, undefined, { code: 'qualification.invalid', findings: [{ code: 'unknown_tag', path: 'welding/material', tag: 'black', record: 'r1' }] }),
    )
    client.qualifications.topology.mockResolvedValueOnce(version(2, v2))
    submit(root)
    await flush()
    expect(root.querySelector('form')).not.toBeNull()
    expect(root.textContent).toContain('The qualifications topology changed to version 2 while you were editing.')
    const stale = root.querySelector('[aria-label="No longer in the qualifications topology"]')
    expect(stale?.textContent).toContain('Welding Capability › TIG › Material › Black')
    expect(root.textContent).toContain('Hydraulics')
    // Plastic Welding, retired in version 2, is no longer offered.
    const box = root.querySelector<HTMLInputElement>('input[role="combobox"]') as HTMLInputElement
    act(() => box.click())
    expect([...root.querySelectorAll('[role="option"]')].some((o) => o.textContent?.startsWith('Plastic Welding'))).toBe(false)
    client.qualifications.saveCard.mockResolvedValueOnce(card)
    click(stale?.querySelector('button') as HTMLButtonElement)
    submit(root)
    await flush()
    expect(sent(1)).toEqual(['other/systems:hydraulics', 'positions:welder', 'welding/process:tig', 'welding/scope:pipe'])
  })

  it('lists a choice newly made in a group the newest version retired', async () => {
    const root = render()
    click(button(root, 'Edit Qualifications…'))
    click(button(root, 'TIG'))
    choose(root, 'stainless')
    const v2: Topology = { ...v1, groups: v1.groups.map((g) => (g.code === 'material' ? { ...g, retired: true } : g)) }
    client.qualifications.saveCard.mockRejectedValueOnce(
      new ApiError(400, 'invalid', undefined, undefined, undefined, { code: 'qualification.invalid', findings: [{ code: 'retired', path: 'welding/material', tag: 'stainless', record: 'r1' }] }),
    )
    client.qualifications.topology.mockResolvedValueOnce(version(2, v2))
    submit(root)
    await flush()
    const stale = root.querySelector('[aria-label="No longer in the qualifications topology"]')
    expect(stale?.textContent).toContain('Welding Capability › TIG › Material › Stainless')
    // Black, held before, stays: a retired group's earlier choices may stay (decision 11).
    expect(stale?.textContent).not.toContain('Black')
    client.qualifications.saveCard.mockResolvedValueOnce(card)
    click(stale?.querySelector('button') as HTMLButtonElement)
    submit(root)
    await flush()
    expect(sent(1)).toEqual(['positions:welder', 'welding/material:black', 'welding/process:tig', 'welding/scope:pipe'])
  })
})
