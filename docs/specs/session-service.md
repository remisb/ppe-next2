# Session service

Sign-ins: one session per sign-in on one browser, which holds it as the HttpOnly session
cookie (A11-3). Since A12-4b (migration 0079) sessions are the foundation's **identity**
module's (`github.com/remisb/foundation/identity`, its schema `identity`): it checks the
password, keeps the session, limits failed attempts per email and writes the security log.
PPE keeps its routes, cookies and JSON (`cmd/api/auth-routes.go`, `cmd/api/authn.go`,
`cmd/api/identity.go`), calling identity in-process; `internal/domain/session` and PPE's
refresh tokens are gone. The user service (`docs/specs/user-service.md`) owns accounts;
identity holds their email, password and whether they may sign in.

## Why

The access token is a 15-minute JWT, and each one names its session (`sid`); it works only
while that session is live ("Access tokens need a live session" below). A session is
revocable, so it can last weeks; the cookie keeps it out of any script's reach. See the
report "Staying Signed In" for the options weighed (option B with C). The foundation's
identity module is the same for every product built on it (`docs/review/11-ppe-migration.md`
in the foundation, P7).

## Entity (`identity.sessions`)

| Field | Notes |
| --- | --- |
| `id` | UUID; the access token's `sid` claim |
| `token_hash` | The SHA-256 of the session token the browser holds as the session cookie; never the token itself |
| `user_id` | FK to `identity.users`, whose id is PPE's user's |
| `keep_signed_in` | Keep me signed in |
| `created_at` | Sign-in |
| `authenticated_at` | When the password was last entered: sign-in, or `POST /auth/reauth`; the access token's `auth_time` |
| `aal`, `amr` | 1 and `{pwd}`: PPE has no second factor before A12-5 |
| `mfa_pending` | Never set in PPE: no role asks a second factor (`TestRegistryHasIdentitysActionsAndNoBuiltinNeedsMFA`); a sign-in that waited for one would be ended at once |
| `last_used_at`, `user_agent`, `ip` | For the device list |
| `idle_expires_at`, `expires_at` | The idle and absolute limits |
| `ended_at`, `end_reason` | Set together: `signed_out`, `ended_elsewhere`, `ended_by_administrator`, `password_changed`, `password_reset`, `deactivated`, `deleted` (and `reused` in rows copied from before) |

Sessions are not soft-deleted like the domain's records: they end. Migration 0079 copied
every sign-in that held a session token (its hash is the same SHA-256), so nobody signed in
by the cookie was signed out; sign-ins held by a refresh token alone were not copied, and
such a browser signs in again. PPE's `user_sessions` stays one release, frozen
(`grants.sql`), for a rollback; A12-4d drops it.

## Limits

| Setting | Default | Applies to |
| --- | --- | --- |
| `API_SESSION_MAX_AGE` | 12h | without Keep me signed in: after sign-in; the cookie also ends with the browser |
| `API_SESSION_KEEP_MAX_AGE` | 720h (30 days) | with it: after sign-in (at least `API_SESSION_MAX_AGE`, at most 2160h) |
| `API_SESSION_KEEP_IDLE` | 336h (14 days) | with it: unused (at least `API_JWT_TTL`, at most the above) |
| `API_RECENT_SIGN_IN` | 12h | a sensitive action (below) needs the password entered within this (at least 5m, at most `API_SESSION_KEEP_MAX_AGE`) |

They are identity's `Config` (`identityConfig`, `cmd/api/identity.go`), with the per-email
limit (`API_LOGIN_EMAIL_FAILURES` within `API_LOGIN_EMAIL_INTERVAL`, the security service's
spec). 30 days for a password sign-in matches NIST SP 800-63B-4's AAL1 reauthentication
limit.

## Routes

| Route | Access | Notes |
| --- | --- | --- |
| `POST /api/v1/auth/login` | public, rate-limited (see the user service) | body `{email, password, keep_signed_in}`; identity's `SignIn`; sets the session cookie, clears a refresh cookie from before A11-3a, returns the access token and user. Every refusal is a 401 (`user.ErrInvalidCredentials`), counted by reason in `ppe_sign_in_failures_total` (identity's `Refusal`); the per-email limit is a 429 with `Retry-After` |
| `GET /api/v1/auth/session` | any authenticated user | the request's sign-in, `{user, permissions, session_id, auth_time}`, permissions as the user's grants in `access` allow now; `no-store` |
| `POST /api/v1/auth/session` | public | the refresh exchange of browsers signed in before A11-3a went with A12-4b: always 401, clearing the refresh cookie (the session cookie is left: an app built before may call it while another tab's Confirm your password has just rotated it) |
| `POST /api/v1/auth/logout` | public (the cookie) | ends the session cookie's sign-in (identity's `SignOut`); clears both cookies; always 204 |
| `POST /api/v1/auth/reauth` | any authenticated user, rate-limited like login | body `{password}`; identity's `Reconfirm` of the session cookie's sign-in, which gives it a new token. Without the session cookie (a client with an access token alone) 400 `auth.session_cookie_required`; a wrong password a 400 naming `password` (not a 401, which would sign the app out), counted against the email limit; returns an access token with `auth_time` now. 401 if the session has ended |
| `GET /api/v1/auth/sessions` | any authenticated user | the user's live sessions (identity's `Sessions`), last used first, `current` marking the request's own |
| `DELETE /api/v1/auth/sessions/{id}` | any authenticated user | ends one of the user's sessions (`ended_elsewhere`); another user's, or one no longer live, is a 404 `session.not_found` |
| `DELETE /api/v1/auth/sessions` | any authenticated user | ends all the user's sessions but the request's own |

Login, the exchange and logout refuse (403) a request whose `Origin` is neither the app's own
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
checked the actor's permission and `MayManage`. An access token already issued stops within
seconds (below), and so does the session cookie. A role change needs no ending: every request
reads the roles live.

## The session cookie (A11-3, foundation step P6)

A sign-in is held by an opaque **session token**, kept by the browser as an `HttpOnly`
cookie: `__Host-ppe_session` (`Secure`, `Path=/`) when `API_PUBLIC_BASE_URL` is https,
`ppe_session` over plain http; `SameSite=Strict`; `Max-Age` only with Keep me signed in. Only
its SHA-256 is stored. Login sets it, Confirm your password rotates it, logout and every
refusal clear it. One rule (`sessionCookie`, `cmd/api/authn.go`) sets, reads and clears it.

`requestContext` resolves every request's sign-in once (`authn`): **by its access token when it
sends an `Authorization` header** (that alone decides), **else by the session cookie**
(identity's `Resolve`: the sign-in live and its user active; its use recorded at most once a
minute, moving a kept session's idle limit on). It also gives the request to the foundation's
modules (`kit.WithRequest`: its ID, address, browser and app), which identity records with
every sign-in and security event. Either way **its permissions are the user's grants now**, as
the foundation's `access` holds them (A12-2b, `resolver.held`: `access.Held`, those the
catalogue knows): `access` caches each user's by a version every change to their roles bumps,
so a role given or taken reaches their next request, an access token's too. The token's
`perms` claim is information only, never read. `access` is the API's `kit.Authorizer` too: the
route gate reads the request's permissions, the domains ask it (`Check`, `Filter`, `Mask`),
and the role and user services' writes act as the request's principal (`kit.WithPrincipal`,
set by the gate). A request signed in by the cookie with an unsafe method needs the header
`X-Requested-With` (403 `auth.csrf_header_missing`); one with an access token, and every public
route, does not.

The apps use the session cookie (since A11-3b). The access token, sent as
`Authorization: Bearer`, is for clients that are not browsers: the Go tests, and a possible
mobile app. Only login and reauth issue one, both on the password; **a browser's cookie never
yields an access token** (`POST /auth/refresh` is gone, a 404). The JWT and its live check go
at A12-4c.

## Access tokens need a live session

Every authenticated route's verifier (`liveTokens`, `cmd/api/auth.go`) checks, besides the
signature and expiry, that the token's `sid` names a live session of the token's user
(identity's `LiveSession`: not ended, expired or idle, its user active and not deleted, not
waiting for a second factor; its use recorded as `Resolve` records it). A session found live
is trusted for `liveCheckEvery` (5 s) per API process, so Sign out, a device signed out
elsewhere or by an administrator, deactivation, a password reset or change, and deletion stop
the access token within 5 seconds instead of at its expiry (up to `API_JWT_TTL`). A token
without `sid`, or whose session is not live or another user's, is a 401, so its client signs
in again. A database error other than "not found" lets the signed token through, logged
("access token accepted without its session checked"): the handler needs the database anyway,
and a 401 would sign everyone out in a database blip.

## Recent sign-in

The sensitive routes answer 403 `recent sign-in required` when the token's `auth_time` is
older than `API_RECENT_SIGN_IN` (`requireRecentSignIn`, inside `requireSensitive`; a user whose
roles no longer grant the route's permission is refused by the route itself, 403, since the
request's permissions are live):

- `POST`/`PUT`/`DELETE` on `/api/v1/users` and `/api/v1/roles`: adding, editing, resetting
  the password of and deleting users; adding, changing and deleting roles;
- `DELETE /api/v1/security/sessions/{id}` and `DELETE /api/v1/security/users/{id}/sessions`:
  signing a user's devices out on Administration's Security;
- `POST /api/v1/assets/{id}/sim-codes/show`: Show PIN and PUK;
- Show Document and its copy (`cmd/api/personnel-routes.go`);
- `PUT` and `DELETE /api/v1/settings/ai/key`: the company's OpenAI key.

identity registers `identity.user.write` with a step-up (a recent sign-in, `access`'s
`Config.Recent` = `API_RECENT_SIGN_IN`) and implying `identity.user.read`; PPE's catalogue
holds both keys and leaves their registration to identity (`role.Actions`). The web app's
client recognises the message, asks for the password (Confirm your password), calls
`POST /auth/reauth` and sends the request again; cancelling leaves the 403, which the screen
reports as "nothing was changed". Changing one's own password needs the current one anyway.

## Web app

`@ppe/app-shell` (`web/packages/app-shell/src/api.tsx`, its rules in `session.ts`), which
every app signs in through. The apps hold no token: the session cookie signs every request
in, and every request sends `X-Requested-With: fetch` (`@ppe/api-client`'s `CSRF_HEADER`). At
start-up the app asks `GET /auth/session` who is signed in (Checking your sign-in…; the server
unreachable shows a Retry that also fires when the device is back online). Refused, it asks
once more under a Web Lock (`withRefreshLock`), since another tab's Confirm your password may
have rotated the token meanwhile (`readSession`); since A12-4b it no longer tries the refresh
exchange, so a browser holding only a refresh cookie from before A11-3a signs in again. Sign
in reads the sign-in as start-up does after `login` (the access token it also answers with is
for clients that are not browsers, and used only as follows); none at all means the browser
kept no cookie, which Sign in says (not "wrong password"), after ending the sign-in the login
made with the access token it answered with (`DELETE /auth/sessions/{id}`), so it is not left
among the user's devices. Confirm your password sends the waiting request again at once after
`reauth` and reads the new `auth_time` after it. The open app reads the sign-in again every 5
minutes, when the tab is shown and when the device is back online, so a changed role shows its
controls and an ended sign-in signs out; a request refused with 401 reads it once
(`readSession`) and is sent again. The session's permissions are the answer's, a key the
client does not know left out. Sign out tells the browser's other tabs over a
BroadcastChannel, and so does Sign in, so a tab still open for someone else reads at once who
it now acts for; a tab that finds another user signed in reloads, so nothing its screen held
for the previous one is kept under the new one. Keep me signed in starts ticked unless it was
unticked at the last sign-in on that device (`workwear.keepSignedIn` in localStorage).
