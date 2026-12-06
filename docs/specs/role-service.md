# Role service

Roles and the permissions they bundle. Package `internal/domain/role`, routes in
`cmd/api/role-routes.go`, tables from migration `0022_roles_permissions`. Users hold roles
through `user_roles` (the user service writes it). The screen is Roles & permissions in
Administration (`web/apps/admin`, `/admin/roles`).

## Permissions

A fixed catalogue in code (`permission.go`: key, group, requirements), in display order;
`web/packages/api-client/src/permissions.ts` lists the same keys in the same order
(`TestWebClientListsTheCatalogue`). A key is an action, `<module>.<resource>.<verb>` (the
foundation's grammar, `TestKeysAreActions`), names what it grants (never a role) and never
changes: a retired permission is removed by a migration that deletes its rows.
`role_permissions` checks only a key's shape; the API drops keys the code does not know.

**The keys before A11-1** (foundation step P4) are each permission's legacy key
(`legacy.go`; the web's `LEGACY_PERMISSIONS`, which the same test checks). For one release
they live beside the new ones, so an API, a web bundle or a published app built before the
rename keeps working, during the deploy and after a rollback with no down migration:

- `role_permissions` holds both. Migration 0071 added each role's new key beside its old one
  and deleted nothing, and `writePermissions` writes both (`WithLegacy`).
- The access token's `perms` carries both, too.
- `Known` reads either key as the permission, and so does the web's `permissionOf`.
- The vault's `requires` keeps storing the old keys beside its labels (A11-2b). App Launcher's tile audiences
  are stored by the new keys since A11-4 (migration 0074), and the registry still reads an old one.
- A role's history in the audit log keeps the old keys for good.

Every role keeps exactly its access, pinned by four tests:
- `TestRenameKeepsEveryRolesAccess`, against a frozen copy of the built-ins before the rename;
- `TestRoutePolicy`, with a token holding only the legacy key and one holding only the new key;
- `TestPostgresActionKeysMigration` and `TestPostgresEditedRoleKeepsLegacyKeys`.

A11-5 deletes the old keys from `role_permissions`, the token and `Known`, and from App Launcher's
`permissionKeys`, after rewriting any old key left in an audience (as 0074 did). It waits until
three things are done: the vault's `requires` are labels (A11-2b, done: `requires` is only written beside them, and A11-5 drops it), tile audiences are
stored by the new keys (A11-4, done: the swap to the foundation's launcher waits until after A12), and no published app's channel points at a build from before A11-1. A permission may require others (`identity.user.write` and `access.role.write` need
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
| actor + timestamp columns | Per the domain contract; NULL actors only on built-ins |

## Rules

- **Built-in roles** exist in every database (migration 0022; Equipment Assignments 0032,
  Testers 0042, Personnel Documents 0048; `role.EnsureBuiltins` puts
  them back after a test or e2e run empties the tables, and `-seed-admin` calls it).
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
- A role a live user holds is not deleted (409); deletion is soft, and frees the name.
- **No escalation.** Only whoever holds `access.role.write` grants any permission. Anyone else
  adds, changes, gives or takes away only permissions they hold themselves
  (`role.MayGrant`, 403). No one takes `identity.user.write` or `access.role.write` from themselves,
  through a role they hold (400) or their own roles (user service).
- Changes reach users at their next token refresh (minutes); the routes that manage users
  and roles also check the actor's current permissions in the database (below).
- Audit, in the same transaction: `role.created`, `role.updated` (when something changed),
  `role.deleted`, each with `{name, description, permissions}` before and after.
- Concurrency: an update or delete locks the role `FOR UPDATE` and reads its user count
  under the lock; giving a user a role locks it `FOR SHARE`, so the two serialise.

## Access

| Route | Access | Kind |
| --- | --- | --- |
| `GET /api/v1/permissions` | `identity.user.read` | `[{key, group, requires}]` in catalogue order; labels are the apps' |
| `GET /api/v1/roles` | `identity.user.read` | live roles, built-ins first (admin, manager, employee, equipment, testers, personnel), then by name |
| `GET /api/v1/roles/{id}` | `identity.user.read` | one role, 404 on miss |
| `POST /api/v1/roles` | `access.role.write`, sensitive | body `{name, description, permissions}`; 201 with `Location` |
| `PUT /api/v1/roles/{id}` | `access.role.write`, sensitive | full replace; Administrator 409, a built-in's new name or description 400 |
| `DELETE /api/v1/roles/{id}` | `access.role.write`, sensitive | 204; Administrator or a held role 409, another built-in 400 |

`id`, `key`, `locked`, `user_count`, timestamps and actors are refused in request bodies.
**Sensitive** (`requireSensitive` in `cmd/api/auth-routes.go`, also on every user change and
the other routes the session spec lists under "Recent sign-in"):
the password entered within `API_RECENT_SIGN_IN` (403 `recent sign-in required`), and the
actor's roles still granting the permission now, read from the database (403 `forbidden:
your roles no longer allow this`), so a demoted administrator is refused before their
token runs out.
