import type { Client, SignInNext } from '@ppe/api-client'
import type { Lang } from '@ppe/i18n'
import type { AppClient } from '@remisb/foundation-core'
import { createContext, useContext } from 'react'

import type { Session } from './session.ts'

/** Asked of the user when an action needs their password again (a recent sign-in). */
export interface PasswordPrompt {
  /** Confirms the password; rejects (400) when it is wrong, for the dialog to say so. */
  confirm: (password: string) => Promise<void>
  /**
   * Confirms with the authenticator app's code or a recovery code, for someone with a
   * second factor (confirm rejects them with 403 auth.step_up_required); rejects (400) when wrong.
   */
  confirmCode: (code: { code: string } | { recovery_code: string }) => Promise<void>
  cancel: () => void
}

export interface ApiContext {
  client: Client
  session: Session | null
  /**
   * starting: asking the server whether this browser is signed in (its
   * cookies); offline: the server could not be reached to ask; ready:
   * the answer is session.
   */
  status: 'starting' | 'offline' | 'ready'
  /** Asks again after offline. */
  retry: () => void
  /**
   * Signs in with the password. When the user's roles need a second factor it
   * resolves to what comes next (the code, or setting up the authenticator app),
   * the sign-in waiting for it; finishSignIn ends it once given.
   */
  signIn: (email: string, password: string, keepSignedIn: boolean) => Promise<SignInNext | undefined>
  /** Takes up the sign-in the second factor just finished, as signIn does after the password alone. */
  finishSignIn: (keepSignedIn: boolean) => Promise<void>
  signOut: () => Promise<void>
  /** Saves the signed-in user's interface language on their account and switches to it. */
  setUserLanguage: (lang: Lang) => Promise<void>
  /** Set while an action waits for the password to be confirmed. */
  passwordPrompt: PasswordPrompt | null
  /**
   * A published app on the apps origin (token mode, A15-3b): the
   * foundation's app client it signed in with, whose context is the page's
   * (slug, mount, channel, version); absent on the staff origin.
   */
  appClient?: AppClient | undefined
}

export const Ctx = createContext<ApiContext | null>(null)

export function useApi(): ApiContext {
  const ctx = useContext(Ctx)
  if (!ctx) throw new Error('useApi outside ApiProvider')
  return ctx
}

/** The signed-in session; only call below the sign-in gate. */
export function useSession(): Session {
  const { session } = useApi()
  if (!session) throw new Error('useSession without a session')
  return session
}
