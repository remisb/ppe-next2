import type { Client, LauncherMine } from '@ppe/api-client'
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { mineTile } from './testing.ts'

// The signed-in user, as @ppe/app-shell's useApi would give it.
const api = vi.hoisted(() => ({ value: { client: null as unknown, session: null as { userId: string } | null } }))
vi.mock('@ppe/app-shell', () => ({ useApi: () => api.value }))

const { useLauncher } = await import('./load.ts')

// React warns unless it is told this is a test environment for act().
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

function Pins() {
  const { mine, failed, retry } = useLauncher()
  return (
    <button type="button" onClick={retry}>
      {failed ? 'failed' : mine ? mine.pins.join(',') : 'loading'}
    </button>
  )
}

const mineOf = (pins: string[]): LauncherMine => ({ tiles: [mineTile('workwear'), mineTile('admin')], pins, preview: false })

let unmount = () => {}
afterEach(() => unmount())

function mount() {
  const container = document.body.appendChild(document.createElement('div'))
  const root = createRoot(container)
  unmount = () => {
    act(() => root.unmount())
    container.remove()
  }
  return { container, root }
}

describe('useLauncher', () => {
  it("never gives one user the previous user's launcher", async () => {
    let second: (m: LauncherMine) => void = () => {}
    const mine = vi
      .fn()
      .mockResolvedValueOnce(mineOf(['admin']))
      .mockReturnValueOnce(new Promise<LauncherMine>((resolve) => (second = resolve)))
    const client = { launcher: { mine } } as unknown as Client
    const { container, root } = mount()
    const signIn = async (userId: string) => {
      api.value = { client, session: { userId } }
      await act(async () => root.render(<Pins />))
    }

    await signIn('switch-a')
    expect(container.textContent).toBe('admin')
    // B signs in on the same page (signing out does not reload it): A's launcher is not B's.
    await signIn('switch-b')
    expect(container.textContent).toBe('loading')
    await act(async () => second(mineOf(['workwear'])))
    expect(container.textContent).toBe('workwear')
    expect(mine).toHaveBeenCalledTimes(2)
  })

  it('asks again on Try again after a failed load', async () => {
    const mine = vi.fn().mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce(mineOf(['admin']))
    api.value = { client: { launcher: { mine } } as unknown as Client, session: { userId: 'retry-a' } }
    const { container, root } = mount()
    await act(async () => root.render(<Pins />))
    expect(container.textContent).toBe('failed')
    await act(async () => container.querySelector('button')?.click())
    expect(container.textContent).toBe('admin')
    expect(mine).toHaveBeenCalledTimes(2)
  })
})
