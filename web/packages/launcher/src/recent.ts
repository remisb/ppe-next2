/**
 * App Launcher's Recent apps are the foundation's, kept on the device under
 * `launcher:recent` for whoever signs in there. PPE's were each user's: on a
 * shared tablet the next person should not find the previous one's apps
 * under Recent. forgetOthersRecent, called as the launcher opens for a
 * user, forgets the list when it was another user's.
 */
const RECENT = 'launcher:recent'
const OWNER = 'launcher:recent:user'

export function forgetOthersRecent(userId: string, storage: Pick<Storage, 'getItem' | 'setItem' | 'removeItem'> | undefined = globalThis.localStorage): void {
  try {
    if (!storage || storage.getItem(OWNER) === userId) return
    storage.removeItem(RECENT)
    storage.setItem(OWNER, userId)
  } catch {
    // Storage may be off (a private window): recent apps are a convenience.
  }
}
