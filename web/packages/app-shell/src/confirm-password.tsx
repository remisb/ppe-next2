import { ApiError } from '@ppe/api-client'
import { Button } from '@ppe/ui/components/button'
import { Field, Input, PasswordInput, controlProps } from '@ppe/ui/components/field'
import { FormSheet } from '@ppe/ui/components/form-sheet'
import { errorText } from '@ppe/ui/lib/use-load'
import { type FormEvent, useState } from 'react'

import { type PasswordPrompt, useApi } from './api.tsx'
import { shellText } from './text.ts'

/**
 * Asks for the password again when an action needs a recent sign-in
 * (managing users, a sign-in older than API_RECENT_SIGN_IN). Continue
 * confirms it and the action goes ahead; Cancel leaves it undone. Someone
 * with a second factor confirms with the authenticator app's code instead
 * (A12-5b), or a recovery code: the session says who has one, and a password
 * refused with auth.step_up_required (a session read before the authenticator
 * was set up) switches to the code too.
 */
export function ConfirmPassword({ prompt }: { prompt: PasswordPrompt | null }) {
  const [error, setError] = useState<string>()
  const [busy, setBusy] = useState(false)
  const { session } = useApi()
  const [refused, setRefused] = useState(false)
  const withCode = refused || session?.secondFactor === true
  const cancel = () => {
    setError(undefined)
    prompt?.cancel()
  }

  const submit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    const form = e.currentTarget
    const value = String(new FormData(form).get(withCode ? 'code' : 'password') ?? '')
    if (!prompt || !value.trim()) {
      setError(withCode ? shellText().enterCode : shellText().passwordIncorrect)
      return
    }
    setBusy(true)
    setError(undefined)
    try {
      if (withCode) {
        // Six digits are the app's code; anything else a recovery code.
        const digits = value.replaceAll(' ', '')
        await prompt.confirmCode(/^\d{6}$/.test(digits) ? { code: digits } : { recovery_code: value.trim() })
      } else {
        await prompt.confirm(value)
      }
      form.reset()
    } catch (err) {
      if (err instanceof ApiError && err.code === 'auth.step_up_required') {
        setRefused(true)
        form.reset()
      } else if (err instanceof ApiError && err.isValidation) {
        setError(withCode ? shellText().wrongCode : shellText().passwordIncorrect)
      } else {
        setError(err instanceof ApiError && err.status === 429 ? shellText().tooManyAttempts : errorText(err))
      }
    } finally {
      setBusy(false)
    }
  }

  return (
    <FormSheet
      open={prompt !== null}
      onClose={cancel}
      title={withCode ? shellText().confirmCodeTitle : shellText().confirmPasswordTitle}
      description={withCode ? shellText().confirmCodeHint : shellText().confirmPasswordHint}
    >
      <form method="post" onSubmit={submit} className="flex flex-col gap-4" noValidate key={withCode ? 'code' : 'password'}>
        {withCode ? (
          <Field label={shellText().code} required error={error}>
            {(p) => <Input {...controlProps(p)} name="code" autoComplete="one-time-code" autoCapitalize="none" spellCheck={false} autoFocus className="font-mono" />}
          </Field>
        ) : (
          <Field label={shellText().password} required error={error}>
            {(p) => <PasswordInput {...controlProps(p)} name="password" autoComplete="current-password" autoFocus />}
          </Field>
        )}
        <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
          <Button type="button" variant="outline" onClick={cancel}>
            {shellText().cancel}
          </Button>
          <Button type="submit" disabled={busy}>
            {busy ? shellText().confirmingPassword : shellText().confirmPasswordButton}
          </Button>
        </div>
      </form>
    </FormSheet>
  )
}
