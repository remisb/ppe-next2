import { useCallback, useSyncExternalStore } from 'react'

/**
 * The desktop sidebar's width (WARE-75): full, its icons beside their labels, or
 * narrow, the tablet's rail of icons, for more room beside it. The user switches
 * it at the start of the page header (SidebarSwitch); it is saved per user on this device, shared by the
 * staff app and Administration (one origin), and outlives Sign out like density:
 * it is a preference, not work. It acts only through the `sidebar:` and `rail:`
 * variants (@ppe/ui styles.css), which read `<html data-nav="narrow">` from `xl`
 * only, so a phone and a tablet are as they were whatever is saved.
 */
export type NavWidth = 'full' | 'narrow'

const PREFIX = 'ppe.nav.'

export function loadNavWidth(userId: string, storage: Storage | undefined = globalThis.localStorage): NavWidth {
  try {
    return storage?.getItem(PREFIX + userId) === 'narrow' ? 'narrow' : 'full'
  } catch {
    return 'full'
  }
}

export function saveNavWidth(userId: string, w: NavWidth, storage: Storage | undefined = globalThis.localStorage): void {
  try {
    if (w === 'narrow') storage?.setItem(PREFIX + userId, w)
    else storage?.removeItem(PREFIX + userId)
  } catch {
    // Storage unavailable: the sidebar stays as chosen until the page is left.
  }
}

const listeners = new Set<() => void>()

/** Marks the page for the variants; null (signed out) clears the mark. */
export function applyNavWidth(w: NavWidth | null): void {
  const root = globalThis.document?.documentElement
  if (!root) return
  if (w === 'narrow') root.dataset['nav'] = w
  else delete root.dataset['nav']
  for (const l of listeners) l()
}

function current(): NavWidth {
  return globalThis.document?.documentElement.dataset['nav'] === 'narrow' ? 'narrow' : 'full'
}

function subscribe(l: () => void): () => void {
  listeners.add(l)
  return () => listeners.delete(l)
}

/** The sidebar's width in use and a setter that saves it for the user. */
export function useNavWidth(userId: string): [NavWidth, (w: NavWidth) => void] {
  const w = useSyncExternalStore(subscribe, current)
  const set = useCallback(
    (next: NavWidth) => {
      saveNavWidth(userId, next)
      applyNavWidth(next)
    },
    [userId],
  )
  return [w, set]
}
