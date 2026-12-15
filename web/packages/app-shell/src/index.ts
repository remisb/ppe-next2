/**
 * What every staff app on this origin shares: the sign-in (two HttpOnly cookies,
 * the session and refresh cookies, no token in the page), the session and its
 * permissions, Sign in and Confirm your password, theme, density and the sidebar's width, password
 * rules, the address router, and the home-screen app (its manifest's language,
 * Install app, the offline screen and the notice that a newer build is deployed).
 * A published app's build on the apps origin (A15; the page's app-api meta tag)
 * signs in by the foundation's hand-over instead, with an app token
 * (TokenApiProvider, chosen by ApiProvider).
 */
export { ApiProvider, type ApiProviderProps, type PasswordPrompt, useApi, useSession } from './api.tsx'
export { TokenApiProvider, type TokenApiProviderProps } from './token-api.tsx'
export { AppUpdateNotice } from './app-update-notice.tsx'
export { ConfirmPassword } from './confirm-password.tsx'
export { type Density, applyDensity, loadDensity, saveDensity, useDensity } from './density.ts'
export { CheckingSignIn, Offline } from './gate.tsx'
export { type InstallState, isIOS, manifestHref, runsFromHomeScreen, useInstallState } from './home-screen.ts'
export { InstallApp } from './install-app.tsx'
export { type NavWidth, applyNavWidth, loadNavWidth, saveNavWidth, useNavWidth } from './nav-width.ts'
export {
  MAX_PASSWORD_BYTES,
  MIN_PASSWORD_LENGTH,
  type PasswordChange,
  type PasswordErrors,
  passwordProblem,
  validatePasswordChange,
} from './password.ts'
export { type Addresses, type NavigateOptions, type Router, cameFrom, canGoBack, kept, linkWith, useAddressRouter } from './router.ts'
export { ADMINISTRATION_PERMISSIONS, type Session, canAdminister, keepSignedInChoice, readSession, sessionFrom, sessionFromApp } from './session.ts'
export { SignIn } from './sign-in.tsx'
export { type Theme, applyTheme, loadTheme, saveTheme, themes, useTheme } from './theme.ts'
