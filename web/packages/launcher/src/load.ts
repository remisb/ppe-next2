import type { Client, LauncherMine } from '@ppe/api-client'
import { useApi } from '@ppe/app-shell'
import { useCallback, useEffect, useState } from 'react'

/**
 * One GET /api/v1/launcher per signed-in user and page: every app's Apps
 * entry asks, the staff app at sign-in, and the launcher. A failed load is
 * forgotten, so Try again asks again.
 */
const loaded = new Map<string, Promise<LauncherMine>>()

export function loadLauncher(client: Client, userId: string): Promise<LauncherMine> {
  let p = loaded.get(userId)
  if (!p) {
    p = client.launcher.mine()
    loaded.set(userId, p)
    p.catch(() => loaded.delete(userId))
  }
  return p
}

/** The signed-in user's launcher: null while it loads (or for no one), failed with retry when it could not be read. */
export interface Launcher {
  mine: LauncherMine | null
  failed: boolean
  retry: () => void
}

/**
 * The signed-in user's launcher, given only to that user: on a shared
 * device the next person to sign in never sees the previous one's tiles and
 * pins. None in a published app signed in by its token.
 */
export function useLauncher(): Launcher {
  const { client, session, appClient } = useApi()
  // A published app on the apps origin reads its own view instead (AppFrame):
  // its token may not read the launcher.
  const userId = appClient ? null : (session?.userId ?? null)
  const [state, setState] = useState<{ userId: string | null; mine: LauncherMine | null; failed: boolean }>({ userId: null, mine: null, failed: false })
  const [attempt, setAttempt] = useState(0)
  useEffect(() => {
    if (!userId) return
    let live = true
    loadLauncher(client, userId).then(
      (mine) => live && setState({ userId, mine, failed: false }),
      () => live && setState({ userId, mine: null, failed: true }),
    )
    return () => {
      live = false
    }
  }, [client, userId, attempt])
  const retry = useCallback(() => {
    setState((s) => ({ ...s, failed: false }))
    setAttempt((n) => n + 1)
  }, [])
  const mine = state.userId === userId ? state.mine : null
  return { mine, failed: state.userId === userId && state.failed, retry }
}
