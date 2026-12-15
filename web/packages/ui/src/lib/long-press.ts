import { useEffect, useMemo, useRef } from 'react'

/** How long a press must last to be a long press (ADR 0011: a tag's description). */
export const LONG_PRESS_MS = 500

/**
 * A long press on a control that also acts on a click (a tag chip on the
 * qualifications card): holding it `ms` calls onLongPress, and the click that
 * ends that press is swallowed, so the control does not act too. Moving off
 * the control or cancelling the pointer drops it. Pure, for its test; the
 * hook below gives a component its handlers.
 */
export function longPress(onLongPress: () => void, ms = LONG_PRESS_MS, timers: Pick<typeof globalThis, 'setTimeout' | 'clearTimeout'> = globalThis) {
  let timer: ReturnType<typeof setTimeout> | undefined
  let fired = false
  const cancel = () => {
    if (timer !== undefined) timers.clearTimeout(timer)
    timer = undefined
  }
  return {
    onPointerDown: (e: { button: number }) => {
      if (e.button !== 0) return
      cancel()
      fired = false
      timer = timers.setTimeout(() => {
        timer = undefined
        fired = true
        onLongPress()
      }, ms)
    },
    onPointerUp: cancel,
    onPointerLeave: cancel,
    onPointerCancel: cancel,
    /** Called first by the control's onClick: true when the click ends a long press, which then does nothing else. */
    takeClick: () => {
      const was = fired
      fired = false
      return was
    },
    cancel,
  }
}

/**
 * longPress for a component: spread `handlers` on the control (they also
 * keep a touch's callout menu away) and start its onClick with `takeClick()`.
 */
export function useLongPress(onLongPress: () => void, ms = LONG_PRESS_MS) {
  const latest = useRef(onLongPress)
  latest.current = onLongPress
  const press = useMemo(() => longPress(() => latest.current(), ms), [ms])
  useEffect(() => press.cancel, [press])
  return {
    handlers: {
      onPointerDown: press.onPointerDown,
      onPointerUp: press.onPointerUp,
      onPointerLeave: press.onPointerLeave,
      onPointerCancel: press.onPointerCancel,
      onContextMenu: (e: { preventDefault: () => void }) => e.preventDefault(),
    },
    takeClick: press.takeClick,
  }
}
