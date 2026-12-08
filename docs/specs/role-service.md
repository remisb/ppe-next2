# Role service

Roles and the permissions they bundle. Package `internal/domain/role`, routes in
`cmd/api/role-routes.go`. The screen is Roles & permissions in Administration
(`web/apps/admin`, `/admin/roles`).

**Storage: the foundation's `access` module** (A12-2a, migration 0077). Roles, their
permissions and each user's roles live in schema `access` (`access.roles`, `role_actions`,
`grants`, `versions`: the module's tables, copied by 0077, `TestPostgresAccessSchemaIsTheModules`
keeping the copy the module's). A user's role is a tenant-wide grant. `role.NewAccess` builds the
`access.Service` (`access.go`):
- the seven built-ins (`accessBuiltins`): Administrator locked and guarded, the others `Editable`
  (their permissions seeded once, then an administrator's); those holding a permission of
  `SecondFactorPermissions` (Administrator, Personnel Documents, Employment Documents) flagged
  `RequiresMFA` (A12-5b, kept at the code's by `EnsureBuiltins`, which synced the three once);
  who needs a second factor is decided by permission, a custom role's too
  (`NeedsSecondFactor`, `docs/specs/session-service.md` "Second factor");
- PPE's granting rule (`GrantPolicy`: `identity.user.read` reads roles, `identity.user.write` gives
  them, `access.role.write` grants any);
- a recent sign-in within `API_RECENT_SIGN_IN` for step-up (`Recent`);
- a role's permissions needing their requirements (`ValidateRole`);
- `users` as its `Principals` (active, and live: `LivePrincipals`).

`role.Service` keeps its API and rules; `AccessRepository` stores through `access.Service`, as the
actor (`actorPrincipal`: the route already checked a recent sign-in, `requireSensitive`; A12-2b
passes the request's principal), and maps `access`'s answers onto this package's codes
(`translateAccess`, `TestTranslateAccess`). The user service gives roles through `role.Grants`
(`SetRolesIn` in the user's transaction). `roles`, `role_permissions` and `user_roles` (migration
0022) stayed one release, frozen, for a rollback; A12-2c's migration 0078 dropped them (its down
rebuilds them from `access`, without the roles deleted since or who changed a role, and only
unexpired tenant-wide grants).

## Permissions

A fixed catalogue in code (`permission.go`: key, group, requirements), in display order;
`web/packages/api-client/src/permissions.ts` lists the same keys in the same order
(`TestWebClientListsTheCatalogue`). A key is an action, `<module>.<resource>.<verb>` (the
foundation's grammar, `TestKeysAreActions`), names what it grants (never a role) and never
changes: a retired permission is removed by a migration that deletes its rows.
`access.role_actions` checks only a key's shape; the API drops keys the code does not know.

**The keys before A11-1** (foundation step P4) lived beside the new ones until A11-5a,
so an API, a web bundle or a published app built before the rename kept working: migration 0071
added each role's new key beside its old one, the access token carried both, `Known` and the web
read either, the vault's `requires` kept them beside its labels (A11-2b) and tile audiences until
A11-4 (0074). **A11-5a removed them** (migration 0075, 2026-12-06): it deleted each role's old
keys (every role kept exactly its access, by the new ones) and rewrote any left in an audience,
and since then `Known`, the token, App Launcher's `permissionKeys` and the web know the catalogue's
keys alone: a role or an audience naming an old key is refused (400), and a token carrying one
reads it as unknown. The vault no longer writes `requires`, and A11-5b dropped it (migration 0076), with its trigger and `labels_of`; 0076 also sweeps the old keys again, for any the API from before wrote while A11-5a deployed. A11 is finished. A role's
history in the audit log keeps the old keys for good (its events are sealed): Administration's
Audit log reads them through `LEGACY_PERMISSIONS`, which `TestWebClientListsTheCatalogue` keeps
equal to the tests' frozen copy (`keysBeforeA11`, `legacy_test.go`).

Every role keeps exactly its access, pinned by `TestRenameKeepsEveryRolesAccess` (against a
frozen copy of the built-ins before the rename) and `TestPostgresLegacyKeysGone` (0075 down and
up); `TestRoutePolicy` refuses a token holding only a key from before A11-1, and
`TestKeysBeforeA11AreUnknown` and `TestPostgresRolesStoreTheKeysAlone` pin the rest.

A permission may require others (`identity.user.write` and `access.role.write` need
`identity.user.read`); a role holding one without its requirements is refused (400, naming them).

Routes and the built-in roles' permissions: `docs/specs/user-service.md#permissions`.

## Entity

| Field | Notes |
| --- | --- |
| `id` | UUID; the built-ins have fixed ids (`role.AdminID`, `ManagerID`, `EmployeeID`, `EquipmentID`, `TestersID`, `PersonnelID`) |
| `key` | `admin`, `manager`, `employee`, `equipment`, `testers` or `personnel` on a built-in role, `null` otherwise |
| `name` | Required, ≤ 100 characters; unique among live roles, case-insensitively |
| `description` | ≤ 500 characters |
| `permissions` | Known keys, in catalogue order |
| `locked` | Derived: true on Administrator |
| `user_count` | Derived: live users holding the role |
| `second_factor` | Derived (A12-5c): its holders sign in with an authenticator app's code, access's `requires_mfa` or a permission of `SecondFactorPermissions` (as sign-in asks it, `ppeidentity.Access.RequiresMFA`); Roles shows a badge |
| `created_at`, `updated_at` | Timestamps; who changed a role is on its audit events (access keeps no actor columns) |

## Rules

- **Built-in roles** exist in every database (migration 0022; Equipment Assignments 0032,
  Testers 0042, Personnel Documents 0048, Employment Documents 0062; copied into `access` by 0077).
  The API puts missing ones back at start-up (`role.EnsureBuiltins`, which keeps Administrator's
  permissions the code's and leaves the others' as administrators set them); Postgres tests
  empty them with `roletest.Reset`, e2e's `prepareDatabase` by truncating them.
  Installed, the first three reproduce the access the three fixed roles gave (`builtin.go`;
  `TestSeededRolesKeepPolicy`, `TestPostgresBuiltinsMatchCode`), less Equipment & Furniture.
- **Splitting a permission off** keeps every role's access: the migration that adds it grants
  it to each role, custom ones too, that had what it splits from. Migration 0038 added
  `catalogue.item_set.read` (every role but Equipment Assignments, since every signed-in user saw Item
  Sets) and `catalogue.item_price.write` (every role with `catalogue.item.write`). Migration 0049 added
  `asset.sim.read` (every role but Equipment Assignments, Testers and Personnel Documents,
  since every signed-in user saw SIM cards) and `asset.sim.write` (every role with
  `asset.equipment.write`, which since changes Equipment & Furniture only). Migration 0050 added
  `employee.profile.read`/`.manage` and `employee.size.read`/`.manage` (every role but the
  three add-on roles, since every signed-in user saw and changed employees). Migration 0059
  added `workwear.data.export` (Export data: Export on every list, WARE-43/44/45) to every role but the
  three add-on roles, since every signed-in user could export any list they saw; a role added
  since has it only when ticked. Exports are built in the browser, so no route needs it: the
  apps show Export (the header button, ⋯ on a phone, select mode and the Export sheet) by
  `session.can('data.export')`. The Audit log's export stays `audit.event.export`'s.
- **Equipment Assignments** (key `equipment`, migration 0032) grants `asset.equipment.read` alone:
  seeing Equipment & Furniture and who holds each item (`docs/specs/asset-service.md`).
  No other built-in role has it, Administrator included; an administrator gives it on Users,
  to themselves too. With Manager's `asset.equipment.write` it also lets one give and return them.
- **Testers** (key `testers`, migration 0042) grants `launcher.app.preview` alone: App Launcher's apps
  in testing (`docs/specs/app-launcher.md`). Administrator does not have it either.
- **Personnel Documents** (key `personnel`, migration 0048, ADR 0007) grants
  `personnel.document.read` and `.manage`: seeing, scanning, saving and showing identity
  documents (`docs/specs/personnel-service.md`). Administrator does not have them either.
  `personnel.portrait.colorize` (AI colouring) is in no built-in role.
- **Administrator** cannot be changed or deleted (409); it holds `identity.user.write` and
  `access.role.write`, and at least one active user always holds it (user service), so someone
  can always manage users and roles. The other built-ins keep their names and descriptions
  (the apps translate them by key; 400) and cannot be deleted (400); their permissions can
  change.
- A role a live user holds is not deleted (409); `access` deletes it outright (with the grants
  of deleted users), which frees the name. The Audit log names a deleted role from its last event.
- **No escalation.** Only whoever holds `access.role.write` grants any permission. Anyone else
  adds, changes, gives or takes away only permissions they hold themselves
  (`role.MayGrant`, 403). No one takes `identity.user.write` or `access.role.write` from themselves,
  through a role they hold (400) or their own roles (user service).
- Changes reach users at once, at their next request (A12-2b): a request's permissions are its
  user's grants in `access` now, read for every request signed in by the session cookie.
  `access` caches each user's by a version every change bumps.
- Audit, in the same transaction, recorded by `access` since A12-2a: `access.role_created`,
  `access.role_updated` (when something changed), `access.role_deleted` (entity `access.role`, with
  `{name, description, actions}`), `access.builtin_synced`, and a user's roles as
  `access.grant_added`/`access.grant_removed` (entity `access.grant`). `role.created`, `role.updated`
  and `role.deleted` are the history from before.
- Concurrency: a role deleted while someone gives it answers 409 (the grant's key to the role);
  giving and taking roles runs under `access`'s guard lock.

## Access

| Route | Access | Kind |
| --- | --- | --- |
| `GET /api/v1/permissions` | `identity.user.read` | `[{key, group, requires}]` in catalogue order; labels are the apps' |
| `GET /api/v1/roles` | `identity.user.read` | live roles, built-ins first (admin, manager, employee, equipment, testers, personnel), then by name |
| `GET /api/v1/roles/{id}` | `identity.user.read` | one role, 404 on miss |
| `POST /api/v1/roles` | `access.role.write`, sensitive | body `{name, description, permissions}`; 201 with `Location` |
| `PUT /api/v1/roles/{id}` | `access.role.write`, sensitive | full replace; Administrator 409, a built-in's new name or description 400 |
| `DELETE /api/v1/roles/{id}` | `access.role.write`, sensitive | 204; Administrator or a held role 409, another built-in 400 |

`id`, `key`, `locked`, `user_count`, `second_factor`, timestamps and actors are refused in request bodies.
**Sensitive** (`requireSensitive` in `cmd/api/auth-routes.go`, also on every user change and
the other routes the session spec lists under "Recent sign-in"):
the password entered within `API_RECENT_SIGN_IN` (403 `recent sign-in required`), and the
actor's roles still granting the permission now, read from the database (403 `forbidden:
your roles no longer allow this`), so a demoted administrator is refused before their
token runs out.
