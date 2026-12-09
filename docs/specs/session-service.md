# Session service

Sign-ins: one session per sign-in on one browser, which holds it as the HttpOnly session
cookie (A11-3). Since A12-4b (migration 0079) sessions are the foundation's **identity**
module's (`github.com/remisb/foundation/identity`, its schema `identity`): it checks the
password, keeps the session, limits failed attempts per email and writes the security log.
PPE keeps its routes, cookies and JSON (`cmd/api/auth-routes.go`, `cmd/api/authn.go`,
`cmd/api/identity.go`), calling identity in-process; `internal/domain/session` and PPE's
refresh tokens are gone, and since A12-4c so is the JWT access token: the session cookie is
the only way a request signs in. The user service (`docs/specs/user-service.md`) owns accounts;
identity holds their email, password and whether they may sign in.

## Why

A session is revocable, so it can last weeks; the cookie keeps it out of any script's reach,
and it ends at once when it is signed out (no token outlives it, since the JWT access token
went at A12-4c). See the
report "Staying Signed In" for the options weighed (option B with C). The foundation's
identity module is the same for every product built on it (`docs/review/11-ppe-migration.md`
in the foundation, P7).

## Entity (`identity.sessions`)

| Field | Notes |
| --- | --- |
| `id` | UUID; `GET /auth/session`'s `session_id` |
| `token_hash` | The SHA-256 of the session token the browser holds as the session cookie; never the token itself |
| `user_id` | FK to `identity.users`, whose id is PPE's user's |
| `keep_signed_in` | Keep me signed in |
| `created_at` | Sign-in |
| `authenticated_at` | When the password (or, with a second factor, its code) was last given: sign-in, or `POST /auth/reauth`; `GET /auth/session`'s `auth_time` |
| `aal`, `amr` | 1 and `{pwd}` with the password alone; 2 and `{pwd, otp}` or `{pwd, recovery}` once a second factor finished it (A12-5b) |
| `mfa_pending` | A sign-in waiting for its second factor ("Second factor" below): it lasts 10 minutes, its cookie ends with the browser, and it signs in to nothing but the code steps (identity's `Resolve` answers `ErrMFAPending`, a 401) |
| `last_used_at`, `user_agent`, `ip` | For the device list |
| `idle_expires_at`, `expires_at` | The idle and absolute limits |
| `ended_at`, `end_reason` | Set together: `signed_out`, `ended_elsewhere`, `ended_by_administrator` (also an authenticator reset), `password_changed`, `password_reset`, `deactivated`, `deleted`, `mfa_failed` (five wrong codes in a waiting sign-in) (and `reused` in rows copied from before) |

Sessions are not soft-deleted like the domain's records: they end. Migration 0079 copied
every sign-in that held a session token (its hash is the same SHA-256), so nobody signed in
by the cookie was signed out; sign-ins held by a refresh token alone were not copied, and
such a browser signs in again. PPE's `user_sessions` stayed one release, frozen, for a
rollback; 0080 (A12-4d) copied those sign-ins into identity, ended (a token hash no token has),
so the Audit log and Usage keep their browser until identity's purge, and dropped it.

## Second factor (A12-5b)

A sign-in needs a second factor, the code of an authenticator app (TOTP, RFC 6238), when the
user's roles hold any of `role.SecondFactorPermissions`: managing users or roles, or seeing or
keeping identity or employment documents (`ppeidentity.Access.RequiresMFA`: access's flag on
the built-ins Administrator, Personnel Documents and Employment Documents, or the permissions
the user holds now, so a custom role or an edited built-in counts too). It is asked at sign-in
(identity's `SignIn`); a sign-in made before A12-5b is left to end on its own. A user who has
set up an authenticator is asked its code whatever their roles. The secret is sealed under
`API_MFA_KEY` (`internal/platform/identitykeys`), the recovery codes kept as keyed hashes under a
key derived from `API_AUTH_KEY`. An authenticator is cleared by the reset command
(`api -reset-second-factor <email>`, `user.Service.ResetSecondFactorByCommand`), and at A12-5c by
an Administrator on the Users screen. Confirm your password (`reauth`) takes the password, and
from someone with an authenticator its code or a recovery code instead (identity's `StepUp`: a
password never renews a sign-in with a second factor).

## Limits

| Setting | Default | Applies to |
| --- | --- | --- |
| `API_SESSION_MAX_AGE` | 12h | without Keep me signed in: after sign-in; the cookie also ends with the browser |
| `API_SESSION_KEEP_MAX_AGE` | 720h (30 days) | with it: after sign-in (at least `API_SESSION_MAX_AGE`, at most 2160h) |
| `API_SESSION_KEEP_IDLE` | 336h (14 days) | with it: unused (at least 15m, at most the above) |
| `API_RECENT_SIGN_IN` | 12h | a sensitive action (below) needs the password entered within this (at least 5m, at most `API_SESSION_KEEP_MAX_AGE`) |

They are identity's `Config` (`identityConfig`, `cmd/api/identity.go`), with the per-email
limit (`API_LOGIN_EMAIL_FAILURES` within `API_LOGIN_EMAIL_INTERVAL`, the security service's
spec). 30 days for a password sign-in matches NIST SP 800-63B-4's AAL1 reauthentication
limit.

## Routes

| Route | Access | Notes |
| --- | --- | --- |
| `POST /api/v1/auth/login` | public, rate-limited (see the user service) | body `{email, password, keep_signed_in, second_factor}`; identity's `SignIn`; sets the session cookie, clears a refresh cookie from before A11-3a, returns `{user}` (`no-store`; no token since A12-4c), or `{next: "totp" \| "enroll_totp"}` with a waiting sign-in's cookie when a second factor is needed and `second_factor` is true; without it (an app built before A12-5b) that sign-in is ended and the answer is 403 `auth.second_factor_required`. Every refusal is a 401 (`user.ErrInvalidCredentials`), counted by reason in `ppe_sign_in_failures_total` (identity's `Refusal`); the per-email limit is a 429 with `Retry-After` |
| `POST /api/v1/auth/totp` | public (the waiting sign-in's cookie), rate-limited per address at four times login's budget (shared by the three code routes) | body `{code}` or `{recovery_code}`; identity's `VerifyTOTP`: a new cookie (Keep me signed in as chosen with the password) and `{user}`. A wrong or used code is a 400 `identity.wrong_code` (metric reason `wrong_code`); no authenticator yet a 409 |
| `POST /api/v1/auth/totp/enroll` | as above | identity's `EnrollTOTP`: `{uri, qr_svg, secret}` (`no-store`), for a sign-in waiting to set one up; one already confirmed is a 403 `auth.step_up_required` |
| `POST /api/v1/auth/totp/confirm` | as above | body `{code}`; identity's `ConfirmTOTP`: the authenticator confirmed, a new cookie and `{user, recovery_codes}` (ten, shown once; `no-store`). Wrong codes as `/auth/totp`; setting up after 10 minutes is a 410 |
| `GET /api/v1/auth/session` | any authenticated user | the request's sign-in, `{user, permissions, session_id, auth_time, second_factor, recovery_codes_left}` (`second_factor`: the user has an authenticator app, so Confirm your password asks for its code; `recovery_codes_left`, only with it, their unused recovery codes, which Account shows, A12-5c), permissions as the user's grants in `access` allow now; `no-store` |
| `POST /api/v1/auth/session` | public | the refresh exchange of browsers signed in before A11-3a went with A12-4b: always 401, clearing the refresh cookie (the session cookie is left: an app built before may call it while another tab's Confirm your password has just rotated it) |
| `POST /api/v1/auth/logout` | public (the cookie) | ends the session cookie's sign-in (identity's `SignOut`); clears both cookies; always 204 |
| `POST /api/v1/auth/reauth` | any authenticated user, rate-limited like login | body `{password}`, or `{code}` / `{recovery_code}` from someone with a second factor (identity's `StepUp`, the security log's `step_up`; their password alone is a 403 `auth.step_up_required`, and Confirm your password then asks for the code); identity's `Reconfirm` of the session cookie's sign-in, which gives it a new token and sets the cookie again; a wrong password a 400 naming `password` (not a 401, which would sign the app out), counted against the email limit; returns `{user}`, the sign-in's `auth_time` now. 401 if the session has ended |
| `GET /api/v1/auth/sessions` | any authenticated user | the user's live sessions (identity's `Sessions`), last used first, `current` marking the request's own |
| `DELETE /api/v1/auth/sessions/{id}` | any authenticated user | ends one of the user's sessions (`ended_elsewhere`); another user's, or one no longer live, is a 404 `session.not_found` |
| `DELETE /api/v1/auth/sessions` | any authenticated user | ends all the user's sessions but the request's own |

The three code routes take only a sign-in waiting for its second factor: a finished one, an
ended one or none is a 401, so a signed-in person cannot replace their authenticator there
(nothing offers that yet). Five wrong codes end the waiting sign-in (401 after); wrong codes
also count against the user across sign-ins (identity's per-user limit, a 429 with
`Retry-After`).

Login, the exchange, logout and the code routes refuse (403) a request whose `Origin` is neither the app's own
(`API_PUBLIC_BASE_URL`, `API_ALLOWED_ORIGINS`) nor the host it was sent to; browsers send
`Origin` with every POST. SameSite already keeps the cookie off other sites' requests; this
also stops another site signing a browser in to an account of its choosing. The Vite dev
proxy keeps the browser's `Host` (`changeOrigin: false`) so this holds on any port.

## Ending sessions

| Event | Ends |
| --- | --- |
| Sign out | this browser's session |
| Sign out on Account's device list | that session; Sign out all other devices: all but this one |
| Sign out on Administration's Security (`DELETE /api/v1/security/sessions/{id}`, `identity.user.write`) | that session (`ended_by_administrator`) |
| Sign out all devices on Administration's Security (`DELETE /api/v1/security/users/{id}/sessions`, `identity.user.write`) | all that user's sessions (`ended_by_administrator`) |
| Own password changed (`PUT /users/me/password`) | all but the one it was changed in |
| Password reset by an administrator | all |
| Account deactivated or deleted | all |

identity ends them, in the transaction of the change (the user repository's, for a password,
deactivation or deletion; `docs/specs/user-service.md`), and writes the security log
(`docs/specs/security-service.md`): `signed_out`, `sessions_ended` (one or all but this, from
Account), `session_ended` by an administrator (naming them), `password_set` (with `changed` or
`set_by_administrator`). A deactivation or deletion is on the audit trail as the user's event.
PPE passes identity the system principal naming the actor (`actingSystem`) once it has
checked the actor's permission and `MayManage`. The session cookie stops at once. A role change needs no ending: every request
reads the roles live.

## The session cookie (A11-3, foundation step P6)

A sign-in is held by an opaque **session token**, kept by the browser as an `HttpOnly`
cookie: `__Host-ppe_session` (`Secure`, `Path=/`) when `API_PUBLIC_BASE_URL` is https,
`ppe_session` over plain http; `SameSite=Strict`; `Max-Age` only with Keep me signed in. Only
its SHA-256 is stored. Login sets it, Confirm your password rotates it, logout and every
refusal clear it. One rule (`sessionCookie`, `cmd/api/authn.go`) sets, reads and clears it.

`requestContext` resolves every request's sign-in once (`authn`) **by its session cookie**
(identity's `Resolve`: the sign-in live and its user active; its use recorded at most once a
minute, moving a kept session's idle limit on). It also gives the request to the foundation's
modules (`kit.WithRequest`: its ID, address, browser and app), which identity records with
every sign-in and security event. An `Authorization` header is not read (A12-4c): it signs
nothing in, and beside a cookie the cookie alone decides. **Its permissions are the user's grants now**, as
the foundation's `access` holds them (A12-2b, `resolver.held`: `access.Held`, those the
catalogue knows): `access` caches each user's by a version every change to their roles bumps,
so a role given or taken reaches their next request. `access` is the API's `kit.Authorizer` too: the
route gate reads the request's permissions, the domains ask it (`Check`, `Filter`, `Mask`),
and the role and user services' writes act as the request's principal (`kit.WithPrincipal`,
set by the gate). A signed-in request with an unsafe method needs the header
`X-Requested-With` (403 `auth.csrf_header_missing`); a public route does not.

The apps use the session cookie (since A11-3b). The JWT access token, which login and reauth
returned for clients that are not browsers (the Go tests sign in by the cookie now), and its
live check went at A12-4c; `POST /auth/refresh` is gone since A11-3c (a 404). A client that is
no browser will use identity's API tokens, a step of its own once one needs it.

## Recent sign-in

The sensitive routes answer 403 `recent sign-in required` when the sign-in's password was
entered (`authenticated_at`) longer ago than `API_RECENT_SIGN_IN` (`requireRecentSignIn`, inside `requireSensitive`; a user whose
roles no longer grant the route's permission is refused by the route itself, 403, since the
request's permissions are live):

- `POST`/`PUT`/`DELETE` on `/api/v1/users` and `/api/v1/roles`: adding, editing, resetting
  the password of and deleting users; adding, changing and deleting roles;
- `DELETE /api/v1/security/sessions/{id}` and `DELETE /api/v1/security/users/{id}/sessions`:
  signing a user's devices out on Administration's Security;
- Show Document and its copy (`cmd/api/personnel-routes.go`);
- `PUT` and `DELETE /api/v1/settings/ai/key`: the company's OpenAI key.

identity registers `identity.user.write` with a step-up (a recent sign-in, `access`'s
`Config.Recent` = `API_RECENT_SIGN_IN`) and implying `identity.user.read`; PPE's catalogue
holds both keys and leaves their registration to identity (`role.Actions`). The web app's
client recognises the message, asks for the password (Confirm your password), calls
`POST /auth/reauth` and sends the request again; cancelling leaves the 403, which the screen
reports as "nothing was changed". Changing one's own password needs the current one anyway.

## App tokens for published apps (A15-2)

A published app on its own origin (`API_APPS_URL`, such as `https://apps.gavort.nl`, written
as a browser sends `Origin`: lower case, no default port; D-13)
holds no session cookie. Its user's session hands it an **app token**, identity's, by a PKCE
hand-over, and the app sends it as `Authorization: Bearer`. Empty `API_APPS_URL` hands none
(`identity.apps_off`, 404). Since A15-3c the apps are served there (`docs/specs/app-launcher.md`), and each signs
in so.

| Route | Access | Notes |
| --- | --- | --- |
| `GET /api/v1/apps/authorize` | public (the session cookie) | query `app`, `challenge` (S256), `state`, `return`; identity's `AuthorizeApp`: a 303 to `return` with `code` and `state` in its fragment (`no-store`, `Referrer-Policy: no-referrer`). `return` must be under `<API_APPS_URL>/<app>/` (else 400 `identity.app_return_invalid`); an app the user's tiles do not show (its audience, or a POC for a non-tester), or no published app the code declares, is a 303 to App Launcher (`/apps/`), which shows the apps they have (A15-3c; a 404 `apps.not_found` before). Not signed in by the cookie: the same, App Launcher asking them to sign in, whose tile opens the app again |
| `POST /api/v1/apps/token` | public, 20 a minute per address | body `{app, code, verifier}`; identity's `ExchangeAppCode`: `{token, expires_at, app}` (`no-store`). A code works once, a minute; a wrong verifier spends it (401) |
| `GET /api/v1/apps/me` | an app token | `{user: {id, email, name, locale}, app, actions}`: the app's actions its user holds now |
| `POST /api/v1/apps/token/refresh` | an app token | a new token in place of the old, while the session lives and its user may still open the app |
| `DELETE /api/v1/apps/token` | an app token | ends the token (204); its session stays |

The rules (`cmd/api/authn.go`, `router.go`, `apps-routes.go`):

- **Where it signs in.** A request whose `Origin` is `API_APPS_URL` is signed in by its
  Bearer app token alone, never by the session cookie. The apps origin is the same site, so
  SameSite would not keep the cookie off it (and the hand-over needs it to be: the cookie is
  SameSite=Strict, sent to `/apps/authorize` only from a page of the same site). A Bearer
  header from anywhere else is ignored, as since A12-4c. The answers to that origin carry
  CORS headers, without credentials, exposing `Content-Disposition` and `X-Request-ID`
  (`appsCORS`); other origins are left as they were.
- **What it may do.** The token's principal is identity's (`kit.PrincipalAppToken`): its
  user's grants, capped to the actions the app's tile declares (`launcherSpecs`' `Actions`
  in `cmd/api/launcher.go`, the launcher's `AppFor`; its build's `app.json` names the same). It lasts an hour at most and ends with its session. It reaches a
  route whose permission the cap allows, the three routes for apps above, and the reads the
  apps need with no permission of their own (A15-3b): `GET /api/v1/settings`, `GET
  /api/v1/assets/by-number/{q}`, `GET /api/v1/employees/by-name/{q}`, `GET
  /api/v1/employees/{id}`, `POST /api/v1/client-errors` and `GET /api/v1/launcher/app` (its
  frame's view of the launcher, A15-3c) (all `rt.forApps`; each handler
  checks the request's principal, whose cap hides what the app may not see, such as an
  employee's profile and sizes). Any other route any signed-in user may call is refused
  with 403 `auth.app_not_allowed`: these are the session's own screens, such as Account,
  sessions and Confirm your password.
- **No CSRF header.** An app token's request needs none, as no cookie signs it in. The apps origin's CORS does
  not allow it, so the app's client sends none (`csrfHeader: false`, `@ppe/app-shell`'s
  `TokenApiProvider`).
- **No step-up.** An app token never passes a recent sign-in (403). No route a published app
  calls needs one: Show PIN and PUK needs `asset.sim.read` alone since WARE-37, so Scan SIMs
  shows the codes by its token (A15-4, `TestPostgresScanSIMsHTTP`).
- **Audit and the log.** Its requests are audited under the token's app as the source,
  whatever `X-PPE-App` says. The build's version (`X-PPE-App-Version`) counts only when that
  header names no app or the token's own. A role change made with it is made as the token,
  capped (`role.principalFor`). The security log records `app_signed_in` and
  `app_signed_out`, with the app as the reason.
- **The hand-over's code** is a one-time link in schema `links` (migration 0082, the
  foundation's `linkspg`). `ppeidentity.AppCodeLinks` issues only that kind. The upkeep
  purges used and expired codes after a day.

## Web app

`@ppe/app-shell` (`web/packages/app-shell/src/api.tsx`, its rules in `session.ts`), which
every app signs in through. The apps hold no token: the session cookie signs every request
in, and every request sends `X-Requested-With: fetch` (`@ppe/api-client`'s `CSRF_HEADER`). At
start-up the app asks `GET /auth/session` who is signed in (Checking your sign-in…; the server
unreachable shows a Retry that also fires when the device is back online). Refused, it asks
once more under a Web Lock (`withRefreshLock`), since another tab's Confirm your password may
have rotated the token meanwhile (`readSession`); since A12-4b it no longer tries the refresh
exchange, so a browser holding only a refresh cookie from before A11-3a signs in again. Sign
in reads the sign-in as start-up does after `login`; none at all means the browser kept no
cookie, which Sign in says (not "wrong password"). The sign-in the login made is left to
expire unused (since A12-4c the app cannot end it: no token is answered), listed meanwhile among
the user's devices, where Account on another device can sign it out. Confirm your password sends the waiting request again at once after
`reauth` and reads the new `auth_time` after it. The open app reads the sign-in again every 5
minutes, when the tab is shown and when the device is back online, so a changed role shows its
controls and an ended sign-in signs out; a request refused with 401 reads it once
(`readSession`) and is sent again. The session's permissions are the answer's, a key the
client does not know left out. Sign out tells the browser's other tabs over a
BroadcastChannel, and so does Sign in, so a tab still open for someone else reads at once who
it now acts for; a tab that finds another user signed in reloads, so nothing its screen held
for the previous one is kept under the new one. Keep me signed in starts ticked unless it was
unticked at the last sign-in on that device (`workwear.keepSignedIn` in localStorage).
