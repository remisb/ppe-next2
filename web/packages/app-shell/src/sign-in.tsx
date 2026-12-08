import { ApiError, type Enrollment, type SignInNext } from '@ppe/api-client'
import { Button } from '@ppe/ui/components/button'
import { Field, Input, PasswordInput, controlProps } from '@ppe/ui/components/field'
import { GavortLogo } from '@ppe/ui/components/gavort-logo'
import { errorText } from '@ppe/ui/lib/use-load'
import { type FormEvent, useCallback, useEffect, useRef, useState } from 'react'

import { CookiesBlockedError, useApi } from './api.tsx'
import { keepSignedInChoice } from './session.ts'
import { shellText } from './text.ts'

/**
 * Sign in, in Gavort's quiet colours: the company's logo, the app's name and a
 * faint contour pattern on the page's own background, and the form beside them
 * (from lg, past a rule; above it on a phone and a tablet, as a short band, where
 * the logo drops its tagline). The logo is navy, and white in dark mode. The page
 * is in the device's language (deviceLanguage).
 */
export function SignIn({ appName, tagline }: { appName: string; tagline: string }) {
  const { signIn } = useApi()
  const [error, setError] = useState<string | undefined>()
  const [busy, setBusy] = useState(false)
  // After the password, when the user's roles need a second factor (A12-5b):
  // the step the sign-in waits for, and whether to keep it signed in.
  const [next, setNext] = useState<{ step: SignInNext; keep: boolean } | null>(null)

  // The values are read from the form, not from React state: a browser or
  // password manager that fills the fields does not always send the events
  // React listens for (Chrome holds an autofilled value back until the first
  // tap on the page), so a button disabled until the fields "changed" could
  // not be pressed after autofill.
  const submit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    const data = new FormData(e.currentTarget)
    const email = String(data.get('email') ?? '').trim()
    const password = String(data.get('password') ?? '')
    const keepSignedIn = data.get('keep-signed-in') !== null
    if (!email || !password) {
      setError(shellText().enterEmailAndPassword)
      return
    }
    setBusy(true)
    setError(undefined)
    try {
      const step = await signIn(email, password, keepSignedIn)
      if (step) setNext({ step, keep: keepSignedIn })
    } catch (err) {
      // 429: too many attempts from this address, or failed ones for this account.
      if (err instanceof ApiError && err.status === 429) setError(shellText().tooManyAttempts)
      else if (err instanceof CookiesBlockedError) setError(shellText().cookiesBlocked)
      else setError(errorText(err) === 'unauthenticated' ? shellText().wrongPassword : errorText(err))
    } finally {
      setBusy(false)
    }
  }

  // Back to the password, saying why when the waiting sign-in ended.
  const restart = useCallback((why?: string) => {
    setNext(null)
    setError(why)
  }, [])

  return (
    <main className="grid min-h-dvh grid-rows-[auto_1fr] bg-background lg:grid-cols-[5fr_6fr] lg:grid-rows-none">
      <div className="relative overflow-hidden px-5 pt-[max(1.5rem,env(safe-area-inset-top))] pb-6 text-brand-mark lg:flex lg:flex-col lg:border-r lg:border-border lg:p-10">
        <Contours />
        {/* The book's clear space around the logo is an eighth of its width: 30px at w-60. */}
        <div className="relative flex flex-col items-center gap-4 lg:flex-1 lg:justify-center">
          <GavortLogo className="h-16 w-auto lg:hidden" />
          <GavortLogo withTagline className="hidden h-auto w-60 lg:block" />
          <p className="text-xs opacity-70 lg:hidden">{appName}</p>
        </div>
        <div className="relative hidden lg:block">
          <p className="max-w-[16ch] text-2xl font-semibold tracking-tight">{appName}</p>
          <p className="mt-2 max-w-[34ch] text-sm opacity-70">{tagline}</p>
        </div>
      </div>
      <div className="flex justify-center px-5 py-8 lg:items-center lg:p-10">
        <div className="w-full max-w-sm">
          {next?.step === 'totp' && <CodeStep keep={next.keep} restart={restart} />}
          {next?.step === 'enroll_totp' && <EnrollStep keep={next.keep} restart={restart} />}
          {!next && (
            <>
              <h1 className="text-2xl font-semibold tracking-tight">{shellText().signIn}</h1>
              <p className="mt-1 text-sm text-muted-foreground">{shellText().signInHint}</p>
              {/*
               * Password managers find the account by the fields' stable names and
               * autocomplete tokens (email / username, password / current-password),
               * and offer to save it when this form is submitted with a password
               * field in it. Keep both if the form changes.
               */}
              <form method="post" onSubmit={submit} className="mt-6 flex flex-col gap-4" noValidate>
                <Field label={shellText().email} required>
                  {(p) => <Input {...controlProps(p)} name="email" type="email" inputMode="email" autoCapitalize="none" autoCorrect="off" spellCheck={false} autoComplete="username" autoFocus />}
                </Field>
                <Field label={shellText().password} required error={error}>
                  {(p) => <PasswordInput {...controlProps(p)} name="password" autoComplete="current-password" />}
                </Field>
                {/* Ticked unless it was unticked at the last sign-in on this device (a shared one). */}
                <label className="flex min-h-11 items-start gap-3 text-sm">
                  <input type="checkbox" name="keep-signed-in" defaultChecked={keepSignedInChoice()} className="mt-0.5 size-5 shrink-0 accent-primary" />
                  <span>
                    <span className="font-medium">{shellText().keepSignedIn}</span>
                    <span className="block text-muted-foreground">{shellText().keepSignedInHint}</span>
                  </span>
                </label>
                <Button type="submit" className="bg-brand text-brand-foreground hover:bg-brand/90" disabled={busy}>
                  {busy ? shellText().signingIn : shellText().signIn}
                </Button>
              </form>
            </>
          )}
        </div>
      </div>
    </main>
  )
}

interface StepProps {
  /** Keep me signed in, as ticked with the password. */
  keep: boolean
  /** Back to the password; why, when the waiting sign-in ended. */
  restart: (why?: string) => void
}

/**
 * What a refused code says: a wrong or used one, too many tries, or the waiting
 * sign-in gone (ten minutes, or five wrong codes), which goes back to the password.
 */
function codeError(err: unknown, restart: StepProps['restart']): string | undefined {
  if (err instanceof ApiError && err.status === 401) {
    restart(shellText().signInExpired)
    return undefined
  }
  if (err instanceof ApiError && err.status === 429) return shellText().tooManyAttempts
  if (err instanceof ApiError && err.status === 400) return shellText().wrongCode
  if (err instanceof CookiesBlockedError) return shellText().cookiesBlocked
  return errorText(err)
}

/** The code input: six digits, filled by the phone's one-time-code suggestion where it offers one. */
function CodeField({ error, label }: { error: string | undefined; label: string }) {
  return (
    <Field label={label} required error={error}>
      {(p) => (
        <Input
          {...controlProps(p)}
          name="code"
          inputMode="numeric"
          autoComplete="one-time-code"
          pattern="[0-9 ]*"
          maxLength={7}
          spellCheck={false}
          autoFocus
          className="font-mono tracking-widest"
        />
      )}
    </Field>
  )
}

/** The second step of a sign-in: the authenticator app's code, or one of the recovery codes. */
function CodeStep({ keep, restart }: StepProps) {
  const { client, finishSignIn } = useApi()
  const [recovery, setRecovery] = useState(false)
  const [error, setError] = useState<string | undefined>()
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    const value = String(new FormData(e.currentTarget).get('code') ?? '').trim()
    if (!value) {
      setError(shellText().enterCode)
      return
    }
    setBusy(true)
    setError(undefined)
    try {
      await client.totp.verify(recovery ? { recovery_code: value } : { code: value.replaceAll(' ', '') })
      await finishSignIn(keep)
    } catch (err) {
      setError(codeError(err, restart))
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <h1 className="text-2xl font-semibold tracking-tight">{shellText().codeTitle}</h1>
      <p className="mt-1 text-sm text-muted-foreground">{recovery ? shellText().recoveryCodeHint : shellText().codeHint}</p>
      <form method="post" onSubmit={submit} className="mt-6 flex flex-col gap-4" noValidate key={recovery ? 'recovery' : 'code'}>
        {recovery ? (
          <Field label={shellText().recoveryCode} required error={error}>
            {(p) => <Input {...controlProps(p)} name="code" autoComplete="off" autoCapitalize="none" autoCorrect="off" spellCheck={false} autoFocus className="font-mono" />}
          </Field>
        ) : (
          <CodeField label={shellText().code} error={error} />
        )}
        <Button type="submit" className="bg-brand text-brand-foreground hover:bg-brand/90" disabled={busy}>
          {busy ? shellText().checking : shellText().continue}
        </Button>
        <Button
          type="button"
          variant="ghost"
          onClick={() => {
            setRecovery(!recovery)
            setError(undefined)
          }}
        >
          {recovery ? shellText().useAuthenticatorCode : shellText().useRecoveryCode}
        </Button>
        <BackToSignIn restart={restart} />
      </form>
    </>
  )
}

/**
 * The first sign-in of someone whose roles need a second factor: the QR code to
 * scan (or the key to type), a code from the app to confirm it, then the
 * recovery codes, shown once, before the app opens.
 */
function EnrollStep({ keep, restart }: StepProps) {
  const { client, finishSignIn } = useApi()
  const [enrollment, setEnrollment] = useState<Enrollment | null>(null)
  const [codes, setCodes] = useState<string[] | null>(null)
  // Copy codes: not yet, done, or refused by the browser (then the person selects them).
  const [copied, setCopied] = useState<'no' | 'yes' | 'failed'>('no')
  const [error, setError] = useState<string | undefined>()
  const [busy, setBusy] = useState(false)

  // One enrollment per step: StrictMode runs this effect twice in development,
  // and a second request would replace the secret the first QR code shows.
  const enrolling = useRef<Promise<Enrollment> | null>(null)
  useEffect(() => {
    let live = true
    enrolling.current ??= client.totp.enroll()
    enrolling.current.then(
      (e) => live && setEnrollment(e),
      (err: unknown) => live && setError(codeError(err, restart)),
    )
    return () => {
      live = false
    }
  }, [client, restart])

  const submit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    const value = String(new FormData(e.currentTarget).get('code') ?? '').replaceAll(' ', '')
    if (!value) {
      setError(shellText().enterCode)
      return
    }
    setBusy(true)
    setError(undefined)
    try {
      setCodes((await client.totp.confirm(value)).recovery_codes)
    } catch (err) {
      setError(codeError(err, restart))
    } finally {
      setBusy(false)
    }
  }

  const saved = async () => {
    setBusy(true)
    setError(undefined)
    try {
      await finishSignIn(keep)
    } catch (err) {
      setError(codeError(err, restart))
      setBusy(false)
    }
  }

  if (codes) {
    return (
      <>
        <h1 className="text-2xl font-semibold tracking-tight">{shellText().codesTitle}</h1>
        <p className="mt-1 text-sm text-muted-foreground">{shellText().codesHint}</p>
        <ul aria-label={shellText().codesTitle} className="mt-6 grid grid-cols-2 gap-2 rounded-md border border-border bg-muted/40 p-4 font-mono text-sm">
          {codes.map((c) => (
            <li key={c}>{c}</li>
          ))}
        </ul>
        {error && (
          <p role="alert" className="mt-3 text-sm text-destructive">
            {error}
          </p>
        )}
        <div className="mt-6 flex flex-col gap-3">
          <Button
            type="button"
            variant="outline"
            onClick={() => {
              if (!navigator.clipboard) {
                setCopied('failed')
                return
              }
              navigator.clipboard.writeText(codes.join('\n')).then(
                () => setCopied('yes'),
                () => setCopied('failed'),
              )
            }}
          >
            {copied === 'yes' ? shellText().copied : shellText().copyCodes}
          </Button>
          {copied === 'failed' && (
            <p role="alert" className="text-sm text-destructive">
              {shellText().copyFailed}
            </p>
          )}
          <Button type="button" className="bg-brand text-brand-foreground hover:bg-brand/90" disabled={busy} onClick={() => void saved()}>
            {shellText().savedThem}
          </Button>
        </div>
      </>
    )
  }

  return (
    <>
      <h1 className="text-2xl font-semibold tracking-tight">{shellText().enrollTitle}</h1>
      <p className="mt-1 text-sm text-muted-foreground">{shellText().enrollHint}</p>
      {enrollment ? (
        <div className="mt-6 flex flex-col items-center gap-3">
          {/* The server's SVG as an image, never as markup: it cannot run anything here. */}
          <img
            src={`data:image/svg+xml;charset=utf-8,${encodeURIComponent(enrollment.qr_svg)}`}
            alt={shellText().qrAlt}
            className="size-48 rounded-md bg-white p-2"
          />
          <p className="self-start text-sm text-muted-foreground">{shellText().cantScan}</p>
          <code className="self-stretch rounded-md bg-muted px-3 py-2 text-center font-mono text-sm break-all select-all">
            {enrollment.secret.replace(/(.{4})(?=.)/g, '$1 ')}
          </code>
        </div>
      ) : (
        !error && <p className="mt-6 text-sm text-muted-foreground">{shellText().loadingQr}</p>
      )}
      <form method="post" onSubmit={submit} className="mt-6 flex flex-col gap-4" noValidate>
        <CodeField label={shellText().code} error={error} />
        <Button type="submit" className="bg-brand text-brand-foreground hover:bg-brand/90" disabled={busy || !enrollment}>
          {busy ? shellText().checking : shellText().continue}
        </Button>
        <BackToSignIn restart={restart} />
      </form>
    </>
  )
}

/** Leaves the waiting sign-in (ending it) for the password again. */
function BackToSignIn({ restart }: Pick<StepProps, 'restart'>) {
  const { client } = useApi()
  return (
    <Button
      type="button"
      variant="link"
      onClick={() => {
        void client.logout().catch(() => {})
        restart()
      }}
    >
      {shellText().backToSignIn}
    </Button>
  )
}

/** A faint contour pattern behind the panel, faded out around the logo to keep its clear space: decoration only. */
function Contours() {
  const lines = [180, 210, 240, 270, 300, 330, 360]
  return (
    <svg
      aria-hidden
      viewBox="0 0 400 400"
      preserveAspectRatio="xMidYMid slice"
      className="pointer-events-none absolute inset-0 size-full stroke-current opacity-[0.09] [mask-image:radial-gradient(closest-side,transparent_55%,black)] lg:[mask-image:radial-gradient(closest-side_at_50%_45%,transparent_60%,black)]"
      fill="none"
    >
      {lines.map((y) => (
        <path key={y} d={`M-20 ${y} C80 ${y - 50} 140 ${y + 30} 240 ${y - 20} S420 ${y - 60} 440 ${y - 40}`} />
      ))}
    </svg>
  )
}
