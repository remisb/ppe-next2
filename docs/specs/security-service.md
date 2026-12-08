# Security service

The security log of sign-ins, and Administration's **Security** screen (`workwear.security_log.read`).
The screen has three tabs: sign-ins and failed attempts, every user's signed-in devices, and
the access review. This is phase 2 of
[admin/audit-analytics-monitoring.md](../admin/audit-analytics-monitoring.md). The decisions
are [ADR 0003](../architecture/adr/0003-audit-integrity-and-retention.md).

## What is recorded

Since A12-4b (migration 0079) the foundation's **identity** module writes the log, in its
schema (`identity.auth_events`), in the transaction of the change it records, with the
request's ID, address, browser and app (`kit.Request`, which `requestContext` sets). PPE's
`internal/security` reads it for the Security screen and the Overview, and purges it. PPE's
own `auth_events` (migration 0024) stayed one release, frozen, for a rollback; 0079 copied
every row into identity's (`occurred_at` as `at`, `email_hash` as `email_index`, NULLs as
`''`), and 0080 (A12-4d) dropped it with its guard and `purge_auth_events`.

Table `identity.auth_events` (identity's migrations 0001–0005, copied by 0079):

| Column | Notes |
| --- | --- |
| `kind` | Those PPE writes: `sign_in`, `sign_in_failed`, `mfa_failed`, `recovery_code_used`, `reauth`, `reauth_failed`, `signed_out`, `sessions_ended`, `session_ended`, `password_set`, `password_failed`, `step_up`, `mfa_enrolled`, `mfa_reset` (A12-5b; 0081 adds `mfa_reset` to the check), `app_signed_in`, `app_signed_out` (A15-2: a published app's token handed over and ended, the app as the reason); `refresh_reused` in rows from before A12-4b. The list is `security.Kinds()`, mirrored by `@ppe/api-client`'s `SECURITY_KINDS` |
| `user_id` | The account. NULL for an attempt at an email nobody has. No FK: `TRUNCATE identity.users CASCADE` does not empty it, so test resets name it (with `identity.allow_truncate`) |
| `actor_user_id` | Who acted when not the user: an administrator ending a session or setting a password |
| `email_index` | The email typed (trimmed, lower-cased), as PPE's HMAC-SHA256 email hash under the email-hash key (`emailKey`: from `API_AUTH_KEY` when set, else from `API_JWT_SECRET`), which PPE gives identity as its `identity.email` index (`internal/platform/identitykeys`). Never the email itself. A new key forgets, once, the per-email failures of the last `API_LOGIN_EMAIL_INTERVAL` |
| `session_id` | The session concerned. No FK |
| `reason` | `''` for none. Failures: `unknown_email`, `no_password`, `bad_password`, `inactive`, `too_many_attempts`. `session_ended`: the session's end reason (`ended_by_administrator`, and in rows from before `ended_elsewhere`, `password_changed`, `password_reset`, `deactivated`, `deleted`, `reused`). `sessions_ended`: `one` or `all_but_this`. `password_set`: `changed` or `set_by_administrator`. `sign_in`: `mfa_pending` when the password was right and the sign-in waits for its second factor, `otp` or `recovery` when the second factor finished it |
| `ip`, `user_agent`, `request_id`, `source` | The request's; `''` for work without a request |

Each case records the following:

| When | Kind |
| --- | --- |
| Sign-in succeeds | `sign_in` with the email's index, plus identity's `users.last_sign_in_at` |
| Wrong password, unknown email, no password, inactive account | `sign_in_failed` with the reason |
| The per-email limit refuses | `sign_in_failed`, `reauth_failed` or `password_failed`, reason `too_many_attempts` (not counted by the limit) |
| Password confirmed (reauth) | `reauth` with the email's index |
| Wrong password at reauth | `reauth_failed`, `bad_password` |
| Sign out | `signed_out` |
| The user signs out another device or all but this one (Account) | `sessions_ended`, `one` or `all_but_this` |
| An administrator signs a device, or every device, out (Security) | `session_ended`, `ended_by_administrator`, one per session, naming them |
| The user changes their password, or an administrator sets one | `password_set`, `changed` or `set_by_administrator` (naming them); the other sign-ins end with it |
| Wrong current password at a password change | `password_failed`, `bad_password` |
| The password right, a second factor needed (A12-5b) | `sign_in`, `mfa_pending`; then `sign_in`, `otp` or `recovery` once it is given |
| A wrong authenticator or recovery code | `mfa_failed`; five end the waiting sign-in, and they count against the user's codes |
| A recovery code used | `recovery_code_used` |
| Confirm your password with the authenticator code or a recovery code | `step_up`, `otp` or `recovery` |
| An authenticator app set up | `mfa_enrolled` |
| An authenticator cleared (the reset command; A12-5c: an administrator) | `mfa_reset`, naming the administrator, none for the command; the user's sign-ins end with it |

A deactivation or deletion ends the user's sign-ins without an event per session: the audit
trail records `user.deactivated` and `user.deleted`.

A trigger refuses every UPDATE, and a DELETE but through the owner's
`identity.purge_auth_events`, which refuses a row younger than 30 days; TRUNCATE passes only
where the transaction sets `identity.allow_truncate` (test resets).

## The per-email sign-in limit

identity's (`Config.FailureLimit` = `API_LOGIN_EMAIL_FAILURES`, `FailureWindow` =
`API_LOGIN_EMAIL_INTERVAL`): it counts the email's `sign_in_failed`, `reauth_failed` and
`password_failed` (but `too_many_attempts`) within the interval and after its last
`sign_in`, `reauth` or `password_set`. When there are that many, the email is refused until
the earliest of them leaves the interval: a 429 with `Retry-After`, recorded as
`too_many_attempts`. Login, reauth and the password change share the count (reauth and the
change use the user's own email). The per-address limit is middleware and stays in memory.

## Retention

- `API_AUTH_EVENTS_RETENTION`: default `4320h` (180 days), from `720h` to `26280h`.
- The upkeep (`cmd/api/jobs.go`) deletes older rows when the API starts and then hourly.
  - It holds `pg_try_advisory_xact_lock(hashtext('ppe.purge_auth_events'))`, so with
    several instances one purges.
  - It deletes through `identity.purge_auth_events(boundary)`, a `SECURITY DEFINER`
    function owned by the owner, because the API's role `ppe_app` has no DELETE here. The
    function refuses a boundary under 30 days old.
- identity's `users.last_sign_in_at` outlives the events.

## API

| Route | Permission | Notes |
| --- | --- | --- |
| `GET /api/v1/security/events` | `workwear.security_log.read` | The log, newest first, a page at a time |
| `GET /api/v1/security/sessions` | `workwear.security_log.read` | Every live user's live sessions, last used first |
| `DELETE /api/v1/security/sessions/{id}` | `identity.user.write` + recent sign-in | Ends a live session (identity's `EndUserSessions`, the system naming the actor). The actor must be allowed to manage its user (`user.Service.MayManage`), as on Users, so 403 otherwise. 404 `session.not_found` when it is not live |
| `DELETE /api/v1/security/users/{id}/sessions` | `identity.user.write` + recent sign-in | Ends every live session of the user, each recorded as `ended_by_administrator`, with the same check (`MayManage`; 404 for an unknown user). 204 also when there were none |
| `GET /api/v1/security/access-review` | `workwear.security_log.read` | The review |
| `POST /api/v1/security/access-review` | `workwear.security_log.read` | Mark as reviewed: records `access_review.completed` on the audit trail and returns the review. It changes no access, so reading is enough |

**List:** `GET /api/v1/security/events?kind=&user=&from=&to=&after=&page_size=`.
- Its rules are the Audit log's: query parameters that combine.
- An unknown parameter, a repeated one, a malformed id or an unknown kind is 400.
- `from` and `to` are inclusive days in `API_ORG_TIMEZONE`.
- `page_size` is 1–200, default 50.
- Paging is keyset on identity's `(at, id)` with the Audit log's cursor.
- An entry adds the account's and the actor's current name and email.
- `email_ref`, the first 8 hex digits of the email hash, tells attempts at different unknown
  emails apart.

**Access review:**
- One row per live user: name, email, active, created, last sign-in, live sessions, roles
  (id, key, name) and their permissions together (sorted).
- Flags:
  - `administrator`: holds the built-in Administrator.
  - `no_sign_in`: none recorded.
  - `dormant`: active, with no sign-in for `security.DormantAfter` (90 days). An account
    older than that with none recorded is dormant too.
- Also: `unused_roles`, the live roles no live user holds; `last_review` (when, by whom, and
  the audit event's id); `dormant_after_days`.
- Mark as reviewed records a summary of how many accounts carried each flag (`users`,
  `active_users`, `administrators`, `dormant`, `no_sign_in`). Area `security`, entity type
  `access_review`, with a fresh entity id for each review.

## Screen

**Administration → Security** (`/admin/security`, `web/apps/admin/src/routes/security.tsx`).
Each tab is its own address.

- **Sign-ins** (`/security?kind=&user=&from=&to=`):
  - Filters for event, person (with `identity.user.read`), from and to.
  - The list shows when, the event and why, the account (or "Unknown account (ref)") and
    "by" whoever else did it, and where from: device, address and app.
  - A copied sign-in in view raises a warning that says what to do.
  - Older sign-ins load with Show older sign-ins.
- **Signed-in devices** (`/security/devices`):
  - Every live sign-in: who, device, address, Keep me signed in, last used and signed in.
  - **This device** is marked, by the token's `sid`.
  - Whoever holds `identity.user.write` has Sign out on the others, which asks for the password
    when the sign-in is not recent.
  - A person filter, each person's devices together (the person last seen first); with a
    person chosen, Sign out on all asks first and ends every one of their sign-ins (not
    offered for your own: Account signs out your other devices).
- **Access review** (`/security/review`):
  - The last review, linking to its change on the Audit log, with Mark as reviewed, and
    Open Users for whoever manages users.
  - The users with their roles, their permissions (folded), last sign-in and "Not used for
    90 days", under tabs with counts: All, Marked, and one per mark (Administrators, No
    sign-in, Not used for 90 days).
  - Each row has Edit (the user's account, as on Users, for whoever manages users) and,
    under ⋯, the person's Sign-ins and the Changes they made.
  - The roles no one holds.

On a phone, Security is in the bar, and Roles & permissions and Settings move under More.

## Administration's Overview

`Service.Summary` gives the Overview (`GET /api/v1/overview`, for `workwear.security_log.read`) the log's
recent figures: copied sign-ins (`refresh_reused`) in the last 7 days, failed sign-ins, wrong
authenticator or recovery codes (`mfa_failed`) and failed password confirmations in the last
hour and the most at one email among them, sign-ins and failed sign-ins (wrong codes
included) since midnight (`API_ORG_TIMEZONE`), the people signed in and their devices,
and the last review. From them `internal/overview` raises `copied_sign_in` (critical, any in
the week), `failed_sign_ins` (more than 20 in the hour, or more than 5 at one email) and
`review_overdue` (never reviewed, or over 90 days ago).

Seals, the least-privilege role `ppe_app`, the TRUNCATE guard and export are the Audit log's
([audit-service.md](audit-service.md)).

## Not here yet

- The per-address limit in Postgres. It only slows one client, so it can stay per instance.
