-- A12-2a: roles move into the foundation's access module (v0.13.0,
-- accesspg's schema "access"). PPE runs the module's SQL with its own
-- migrations, as it did for applauncher's launcher schema (0068);
-- TestPostgresAccessSchemaIsTheModules keeps the copy below equal to the
-- module's 0001_access.up.sql.
--
-- 1. The schema and the module's tables, copied unchanged.
-- 2. The live roles, their permissions and the live users' roles copied into
--    them: a role keeps its id, key, name and description; each user role
--    becomes a tenant-wide grant. Soft-deleted roles and deleted users' rows
--    are not copied (access deletes a role outright, and a deleted user's
--    grants would count for nothing).
-- 3. roles, role_permissions and user_roles stay one release, frozen
--    (grants.sql revokes their writes from ppe_app): a rollback to A11-7
--    reads them as they were at this deploy. A12-2c drops them.

CREATE SCHEMA access;

-- Roles, the actions they bundle, grants of a role to a principal on a
-- scope, and each principal's access version (bumped by every change to
-- what it may do, so a cache keyed by it is never stale).
CREATE TABLE access.roles (
    id            UUID PRIMARY KEY,
    key           TEXT UNIQUE,                 -- a built-in's key; NULL for a custom role
    name          TEXT NOT NULL CHECK (name <> ''),
    description   TEXT NOT NULL DEFAULT '',
    builtin       BOOLEAN NOT NULL DEFAULT false,
    requires_mfa  BOOLEAN NOT NULL DEFAULT false,
    guarded       BOOLEAN NOT NULL DEFAULT false,
    assignable_on TEXT[] NOT NULL DEFAULT '{}',
    created_at    TIMESTAMPTZ NOT NULL,
    updated_at    TIMESTAMPTZ NOT NULL,
    CHECK (builtin = (key IS NOT NULL))
);
CREATE UNIQUE INDEX roles_name_idx ON access.roles (lower(name));

CREATE TABLE access.role_actions (
    role_id UUID NOT NULL REFERENCES access.roles (id) ON DELETE CASCADE,
    action  TEXT NOT NULL CHECK (action ~ '^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$'),
    PRIMARY KEY (role_id, action)
);

CREATE TABLE access.grants (
    id             UUID PRIMARY KEY,
    principal_kind TEXT NOT NULL CHECK (principal_kind IN ('user', 'service')),
    principal_id   UUID NOT NULL,
    role_id        UUID NOT NULL REFERENCES access.roles (id),
    scope_type     TEXT NOT NULL CHECK (scope_type <> ''),
    scope_id       UUID,                        -- NULL only for scope self
    granted_by     UUID,
    granted_at     TIMESTAMPTZ NOT NULL,
    expires_at     TIMESTAMPTZ,
    reason         TEXT NOT NULL DEFAULT '',
    CHECK ((scope_type = 'self') = (scope_id IS NULL))
);
CREATE UNIQUE INDEX grants_once_idx ON access.grants
    (principal_kind, principal_id, role_id, scope_type, coalesce(scope_id, '00000000-0000-0000-0000-000000000000'));
CREATE INDEX grants_role_idx ON access.grants (role_id);

CREATE TABLE access.versions (
    principal_kind TEXT NOT NULL,
    principal_id   UUID NOT NULL,
    version        BIGINT NOT NULL,
    PRIMARY KEY (principal_kind, principal_id)
);

-- The data. Built-ins keep their keys (builtin = key IS NOT NULL);
-- Administrator is the guarded role: someone active always holds it.
INSERT INTO access.roles (id, key, name, description, builtin, requires_mfa, guarded, assignable_on, created_at, updated_at)
SELECT r.id, r.key, r.name, r.description, r.key IS NOT NULL, false, r.key IS NOT DISTINCT FROM 'admin', '{}', r.created_at, r.updated_at
FROM roles r WHERE r.deleted_at IS NULL;

INSERT INTO access.role_actions (role_id, action)
SELECT p.role_id, p.permission
FROM role_permissions p JOIN roles r ON r.id = p.role_id AND r.deleted_at IS NULL;

-- Each live user's live roles, on the tenant (kit.DefaultTenant).
INSERT INTO access.grants (id, principal_kind, principal_id, role_id, scope_type, scope_id, granted_by, granted_at, expires_at, reason)
SELECT gen_random_uuid(), 'user', ur.user_id, ur.role_id, 'tenant', '00000000-0000-0000-0000-000000000001', NULL, now(), NULL, ''
FROM user_roles ur
JOIN roles r ON r.id = ur.role_id AND r.deleted_at IS NULL
JOIN users u ON u.id = ur.user_id AND u.deleted_at IS NULL;
