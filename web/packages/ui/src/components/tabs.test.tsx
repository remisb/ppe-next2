import { act, type ReactNode, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'

import { DisclosureSection, OpenSections } from './disclosure-section.tsx'
import { Tab, TabList, TabPanel, Tabs } from './tabs.tsx'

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

type V = 'overview' | 'person' | 'workwear'

function Record({ start = 'overview' as V, onChange = (_: V) => {} }) {
  const [tab, setTab] = useState<V>(start)
  return (
    <Tabs
      value={tab}
      onValueChange={(v) => {
        setTab(v)
        onChange(v)
      }}
    >
      <TabList label="Ona">
        <Tab value="overview">Overview</Tab>
        <Tab value="person">Person</Tab>
        <Tab value="workwear" attention="danger" attentionLabel="Needs attention">
          Workwear
        </Tab>
      </TabList>
      <TabPanel value="overview">Overview's part</TabPanel>
      <TabPanel value="person">Person's part</TabPanel>
      <TabPanel value="workwear">Workwear's part</TabPanel>
    </Tabs>
  )
}

const tabs = (c: HTMLElement) => [...c.querySelectorAll<HTMLElement>('[role="tab"]')]
// Base UI moves focus in a microtask after the key.
const key = async (el: HTMLElement, k: string) => {
  await act(async () => {
    el.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true }))
  })
}

describe('Tabs', () => {
  it('is a labelled tablist; the selected tab alone is in the tab order and its panel alone is shown', () => {
    const c = render(<Record start="person" />)
    expect(c.querySelector('[role="tablist"]')?.getAttribute('aria-label')).toBe('Ona')
    const [overview, person] = tabs(c)
    expect(person?.getAttribute('aria-selected')).toBe('true')
    expect(overview?.getAttribute('aria-selected')).toBe('false')
    expect(person?.tabIndex).toBe(0)
    expect(overview?.tabIndex).toBe(-1)
    const panels = [...c.querySelectorAll('[role="tabpanel"]')].filter((p) => !p.hasAttribute('hidden'))
    expect(panels.map((p) => p.textContent)).toEqual(["Person's part"])
    expect(panels[0]?.getAttribute('aria-labelledby')).toBe(person?.id)
  })

  it('moves with the arrow keys, Home and End, and opens a tab when it is chosen', async () => {
    const chosen: V[] = []
    const c = render(<Record onChange={(v) => chosen.push(v)} />)
    const [overview, person, workwear] = tabs(c)
    act(() => overview?.focus())
    await key(overview!, 'ArrowRight')
    expect(document.activeElement).toBe(person)
    await key(person!, 'End')
    expect(document.activeElement).toBe(workwear)
    await key(workwear!, 'Home')
    expect(document.activeElement).toBe(overview)
    // Focus alone opens nothing: Enter or a click does.
    expect(chosen).toEqual([])
    act(() => workwear?.click())
    expect(chosen).toEqual(['workwear'])
    expect(c.textContent).toContain("Workwear's part")
  })

  it("names a tab's attention dot", () => {
    const c = render(<Record />)
    expect(tabs(c)[2]?.querySelector('[role="img"]')?.getAttribute('aria-label')).toBe('Needs attention')
    expect(tabs(c)[1]?.querySelector('[role="img"]')).toBeNull()
  })
})

describe('OpenSections', () => {
  it('shows a DisclosureSection open, its heading words and count, no toggle', () => {
    const c = render(
      <OpenSections>
        <DisclosureSection id="items-given" title="Items given" count={3} rememberAs="test.items">
          Lines
        </DisclosureSection>
      </OpenSections>,
    )
    expect(c.querySelector('button')).toBeNull()
    expect(c.querySelector('h2')?.textContent).toBe('Items given3')
    expect(c.textContent).toContain('Lines')
  })

  it('leaves one outside it closed at first, behind its toggle', () => {
    const c = render(
      <DisclosureSection id="items-given" title="Items given">
        Lines
      </DisclosureSection>,
    )
    expect(c.querySelector('button')?.getAttribute('aria-expanded')).toBe('false')
    expect(c.textContent).not.toContain('Lines')
  })
})
