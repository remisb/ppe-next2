# Session service

Sign-ins: one session per sign-in on one browser, which holds it as the HttpOnly session
cookie (A11-3); the refresh cookie remains only for the exchange of sign-ins made before. Package `internal/domain/session`, routes in `cmd/api/auth-routes.go` and
`cmd/api/auth-cookie.go`, table from migration `0020_user_sessions`. The user service
(`docs/specs/user-service.md`) owns accounts and passwords; this one owns how long a
sign-in lasts and how it ends.

## Why

The access token is a 15-minute JWT, and each one names its session (`sid`); since 2026-11
it works only while that session is live ("Access tokens need a live session" below). Before sessions it lived in the
tab's sessionStorage and was renewed only while the tab was open, so closing the tab or
letting the device sleep for a quarter of an hour meant signing in again, and a password
reset left existing sign-ins running. A session is revocable, so it can last weeks; the
cookie keeps it out of any script's reach. See the report "Staying Signed In" for the
options weighed (option B with C).

## Entity (`user_sessions`)

| Field | Notes |
| --- | --- |
| `id` | UUID; the access token's `sid` claim |
| `user_id` | FK to `users`; `TRUNCATE users CASCADE` empties sessions too |
| `seed`, `generation` | The refresh token is derived from them (below); never the token itself |
| `rotated_at` | When `generation` last moved |
| `keep_signed_in` | Keep me signed in |
| `created_at` | Sign-in |
| `authenticated_at` | When the password was last entered: sign-in, or `POST /auth/reauth`; the access token's `auth_time` |
| `last_used_at`, `user_agent`, `ip` | From the last refresh, for the device list (the User-Agent is cut to 400 bytes) |
| `idle_expires_at`, `expires_at` | The idle and absolute limits |
| `token_hash` | The SHA-256 of the session token the browser holds as the session cookie (A11-3, migration 0073); null for a sign-in held by refresh tokens alone; never the token itself |
| `ended_at`, `end_reason` | Set together; `signed_out`, `ended_elsewhere`, `ended_by_administrator` (migration 0024), `password_changed`, `password_reset`, `deactivated`, `deleted` or `reused` |

Sessions are not soft-deleted like the domain's records: they end. Ended and expired rows
stay 30 days for tracing and are deleted at the same user's next sign-in.

## Refresh tokens

`<session id>.<generation>.<mac>`, the mac an HMAC-SHA256 of the id, the seed and the
generation under the refresh key (`authKeys`, `cmd/api/main.go`). The server recomputes the
mac to check a token and can send the current one again; a copy of the table cannot make one.

The refresh key is derived from `API_AUTH_KEY` when it is set, else from `API_JWT_SECRET` as
before it existed (`sessionKey`). With `API_AUTH_KEY` the JWT-derived key stays a **previous
key** (`session.WithPreviousKeys`): a token made under it still refreshes, and the one it is
replaced by is made under the new key, so setting `API_AUTH_KEY` signs no one out and every
live session moves to it at its next refresh. It goes with `API_AUTH_LEGACY_REFRESH=off` (on by default; off needs
`API_AUTH_KEY`) once the longest session has passed (`API_SESSION_KEEP_MAX_AGE`, 30 days). A new `API_JWT_SECRET` now signs everyone out
only without `API_AUTH_KEY`.

Since A11-3c the exchange (`POST /auth/session`) is the only route that refreshes
(`Service.Refresh` stays, for the tests and a later step). Each refresh moves the generation
on and the browser gets the next token (rotation). The
token just replaced, used within `RotationGrace` (2 minutes), does not end the sign-in (a
second tab that refreshed at the same moment, or a reply lost on a phone's network):
`Service.Refresh` answers it with the current one, unchanged, and the exchange refuses it
without ending anything, since a copy traded for a session cookie would never meet the reuse
check; the app's tabs take turns, so they do not meet it either. Any other token with a valid mac is a copy used
after it was replaced, so the session ends (`reused`), for the holder of the current token
too (RFC 9700 §4.14: refresh token rotation with reuse detection).

## Limits

| Setting | Default | Applies to |
| --- | --- | --- |
| `API_SESSION_MAX_AGE` | 12h | without Keep me signed in: after sign-in; the cookie also ends with the browser |
| `API_SESSION_KEEP_MAX_AGE` | 720h (30 days) | with it: after sign-in (at least `API_SESSION_MAX_AGE`, at most 2160h) |
| `API_SESSION_KEEP_IDLE` | 336h (14 days) | with it: unused (at least `API_JWT_TTL`, at most the above) |
| `API_RECENT_SIGN_IN` | 12h | a sensitive action (below) needs the password entered within this (at least 5m, at most `API_SESSION_KEEP_MAX_AGE`) |

30 days for a password sign-in matches NIST SP 800-63B-4's AAL1 reauthentication limit.

## Routes

| Route | Access | Notes |
| --- | --- | --- |
| `POST /api/v1/auth/login` | public, rate-limited (see the user service) | body `{email, password, keep_signed_in}`; sets the refresh cookie and the session cookie, returns the access token and user |
| `GET /api/v1/auth/session` | any authenticated user | the request's sign-in, `{user, permissions, session_id, auth_time}`, permissions as the user's grants in `access` allow now; `no-store` |
| `POST /api/v1/auth/session` | public (the refresh cookie) | the exchange: a sign-in held by its refresh cookie gets a session cookie, answered as `GET`. It is a refresh (reuse detection unchanged): both cookies are set again, and the refresh token it replaced, used after the grace, ends the sign-in, session cookie included; within the grace it is refused without ending it. It reads the account again (new roles apply, a deactivated or deleted user is refused). Every refusal is a 401 that clears both cookies |
| `POST /api/v1/auth/logout` | public (the cookies) | ends the session the refresh cookie, else the session cookie, belongs to; clears both; always 204 |
| `POST /api/v1/auth/reauth` | any authenticated user, rate-limited like login | body `{password}`; a wrong one is a 400 naming `password` (not a 401, which would sign the app out) and counts against the email limit; returns an access token with `auth_time` now, and gives the session cookie a new token. 401 if the session has ended |
| `GET /api/v1/auth/sessions` | any authenticated user | the user's live sessions, last used first, `current` marking the token's own |
| `DELETE /api/v1/auth/sessions/{id}` | any authenticated user | ends one of the user's sessions (`ended_elsewhere`); another user's is a 404 |
| `DELETE /api/v1/auth/sessions` | any authenticated user | ends all the user's sessions but the token's own |

The cookie `ppe_refresh` is `HttpOnly`, `SameSite=Strict`, `Path=/api/v1/auth`, and
`Secure` when `API_PUBLIC_BASE_URL` is https (a plain-http development address leaves it off
so every browser keeps it on localhost). With Keep me signed in it carries `Max-Age` up to
the absolute limit; without, none, so it ends with the browser.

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
| A replaced refresh token used after the grace | that session |

Every start and end is recorded in the security log in the same transaction: the
repository's `Mutation` returns the session and its `security.Event`, `Create` also writes
the `sign_in` event and `users.last_sign_in_at`, and `EndAll` writes one `session_ended`
per session it ends (`docs/specs/security-service.md`). A refresh that only rotates writes
nothing; a reused token writes `refresh_reused`.

The user service calls `user.Sessions.EndAll` (answered by the session
service itself, `cmd/api/main.go`) after the change is written. An access token already issued
stops within seconds (below), and so does the session cookie. A role change needs no ending: a
request signed in by the session cookie reads the roles live; an access token keeps its own
until it expires or a new one is issued.

## The session cookie (A11-3, foundation step P6)

A sign-in may also be held by an opaque **session token**, kept by the browser as an
`HttpOnly` cookie: `__Host-ppe_session` (`Secure`, `Path=/`) when `API_PUBLIC_BASE_URL` is
https, `ppe_session` over plain http; `SameSite=Strict`; `Max-Age` only with Keep me signed in.
Only its SHA-256 is stored (`token_hash`). Login sets it, Confirm your password rotates it, the
exchange (`POST /auth/session`) gives it to a sign-in made before, logout and every refusal clear
it. One rule (`sessionCookie`, `cmd/api/authn.go`) sets, reads and clears it.

`requestContext` resolves every request's sign-in once (`authn`): **by its access token when it
sends an `Authorization` header** (that alone decides), **else by the session cookie** (`Service.ByToken`: the sign-in live,
live). Either way **its permissions are the user's grants now**, as the foundation's `access`
holds them (A12-2b, `resolver.held`: `access.Held`, those the catalogue knows): `access` caches
each user's by a version every change to their roles bumps, so a role given or taken reaches
their next request, an access token's too. The token's `perms` claim is information only, never
read. `access` is the API's `kit.Authorizer` too: the route gate reads the request's permissions,
the domains ask it (`Check`, `Filter`, `Mask`), and the role and user services' writes act as
the request's principal (`kit.WithPrincipal`, set by the gate). A session used by its cookie slides: used again a minute or
more later, its `last_used_at` and idle limit move to now, as a refresh moved them. A request
signed in by the cookie with an unsafe method needs the header `X-Requested-With` (403
`auth.csrf_header_missing`); one with an access token, and every public route, does not.

Since A11-3c the two ways have separate users. The apps use the session cookie (since A11-3b).
The access token, sent as `Authorization: Bearer`, is for clients that are not browsers: the Go
tests, and a possible mobile app, which will get a refresh of its own with the refresh token in
the body rather than a cookie. Only login and reauth issue one, both on the password; **a
browser's cookie never yields an access token**: `POST /auth/refresh`, which traded the refresh
cookie for one, is gone (a 404), so a script running in a page cannot carry a token off to use
elsewhere. The refresh cookie stays only for the exchange, for browsers signed in before A11-3a,
until the longest session from then has passed (about 2027-01-01).

App builds from before A11-3b (2026-12-02) renewed their access token through
`/auth/refresh`: after A11-3c such a build signs its user out 15 minutes after each sign-in.
App Launcher must not offer one on any channel ("Channels" in `docs/specs/app-launcher.md`).

## Access tokens need a live session

Every authenticated route's verifier (`liveTokens`, `cmd/api/auth.go`) checks, besides the
signature and expiry, that the token's `sid` names a live session of the token's user
(`Service.Live`). A session found live is trusted for `liveCheckEvery` (5 s) per API process,
so Sign out, a device signed out elsewhere or by an administrator, deactivation, a password
reset or change, and deletion stop the access token within 5 seconds instead of at its expiry
(up to `API_JWT_TTL`). A token without `sid`, or whose session is ended, expired, unknown or
another user's, is a 401, so its client signs in again. A database error other than "not found" lets the signed token through, logged
("access token accepted without its session checked"): the handler needs the database anyway,
and a 401 would sign everyone out in a database blip. Permissions still come from the token: a
role change reaches it with the next token (login or reauth), and the sensitive routes read the
roles again (below); a request signed in by the session cookie reads them live (above).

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

The web app's client recognises the
message, asks for the password (Confirm your password), calls `POST /auth/reauth` and sends
the request again; cancelling leaves the 403, which the screen reports as "nothing was
changed". Changing one's own password needs the current one anyway.

## Web app

`@ppe/app-shell` (`web/packages/app-shell/src/api.tsx`, its rules in `session.ts`), which
every app signs in through. Since A11-3b the apps hold no token: the session cookie signs
every request in, and every request sends `X-Requested-With: fetch` (`@ppe/api-client`'s
`CSRF_HEADER`). At start-up the app asks `GET /auth/session` who is signed in (Checking your
sign-in…; the server unreachable shows a Retry that also fires when the device is back
online). Without a session cookie (a sign-in from before A11-3a, or one rotated by another
tab's Confirm your password) it trades the refresh cookie for one (`POST /auth/session`), so
no one signs in again (`readSession`). Tabs take turns at that under a Web Lock
(`withRefreshLock`, the name `workwear.refresh` that older builds' refresh took): each asks
`GET` again first, since the tab before may have got the cookie, so no two tabs spend the
same refresh cookie. Sign in reads the sign-in as start-up does after `login` (the access
token it also answers with is for clients that are not browsers, and used only as follows); none at all means the browser kept no
cookie, which Sign in says (not "wrong password"), after ending the sign-in the login made
with the access token it answered with (`DELETE /auth/sessions/{id}`), so it is not left
among the user's devices; that route records it as `ended_elsewhere`, which the security log
shows beside the sign-in it ends a moment after. Confirm your password sends the waiting
request again at once after `reauth` and reads the new `auth_time` after it. The open app
reads the sign-in again every 5 minutes, when the tab is shown and when the device is back
online, so a changed role shows its controls and an ended sign-in signs out; a request
refused with 401 reads it once (`readSession`) and is sent again. The session's
permissions are the answer's, a key the client does not know left out. Sign out tells
the browser's other tabs over a BroadcastChannel, and so does Sign in, so a tab still open
for someone else reads at once who it now acts for; a tab that finds another user signed in
reloads, so nothing its screen held for the previous one is kept under the new one. Keep me signed in starts ticked
unless it was unticked at the last sign-in on that device (`workwear.keepSignedIn` in
localStorage). The legacy sessionStorage token is removed at start-up; after this change
everyone signs in once.
