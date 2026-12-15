import { longPress } from './long-press.ts'

describe('longPress', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  test('held 500 ms: it fires once, and the click that ends it is swallowed', () => {
    const fired = vi.fn()
    const p = longPress(fired)
    p.onPointerDown({ button: 0 })
    vi.advanceTimersByTime(499)
    expect(fired).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    expect(fired).toHaveBeenCalledTimes(1)
    p.onPointerUp()
    expect(p.takeClick()).toBe(true)
    expect(p.takeClick()).toBe(false)
  })

  test('a short press is a click; moving off or another button drops it', () => {
    const fired = vi.fn()
    const p = longPress(fired)
    p.onPointerDown({ button: 0 })
    vi.advanceTimersByTime(200)
    p.onPointerUp()
    vi.advanceTimersByTime(1000)
    expect(p.takeClick()).toBe(false)
    p.onPointerDown({ button: 0 })
    p.onPointerLeave()
    p.onPointerDown({ button: 2 })
    vi.advanceTimersByTime(1000)
    expect(fired).not.toHaveBeenCalled()
  })
})
