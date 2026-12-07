-- Back to the tables as 0077 froze them, in their last shape (0022 to
-- 0076) but for two CHECKs widened to what access accepts (any built-in key,
-- digits in an action; roles_key_known keeps its name, which older downs
-- drop it by), filled from access: every role with its actions, every user's
-- unexpired tenant-wide grants. What access does not keep cannot come back:
-- roles deleted since 0077, and who made or last changed a role. A custom
-- role's created_by_user_id and updated_by_user_id, which a CHECK requires,
-- are the longest-standing live Administrator's (else the first live user's,
-- else the first user's, deleted or not).
CREATE TABLE roles (
    id                 UUID PRIMARY KEY,
    key                TEXT UNIQUE,
    name               TEXT NOT NULL,
    description        TEXT NOT NULL DEFAULT '',
    created_at         TIMESTAMPTZ NOT NULL,
    updated_at         TIMESTAMPTZ NOT NULL,
    deleted_at         TIMESTAMPTZ,
    created_by_user_id UUID REFERENCES users (id),
    updated_by_user_id UUID REFERENCES users (id),
    deleted_by_user_id UUID REFERENCES users (id),
    CONSTRAINT roles_key_known CHECK (key IS NULL OR key <> ''),
    CONSTRAINT roles_actor_required CHECK (key IS NOT NULL OR (created_by_user_id IS NOT NULL AND updated_by_user_id IS NOT NULL)),
    CONSTRAINT roles_builtin_live CHECK (key IS NULL OR deleted_at IS NULL),
    CONSTRAINT roles_deletion_pair CHECK ((deleted_at IS NULL) = (deleted_by_user_id IS NULL))
);
CREATE UNIQUE INDEX roles_name_live_idx ON roles (lower(name)) WHERE deleted_at IS NULL;

CREATE TABLE role_permissions (
    role_id    UUID NOT NULL REFERENCES roles (id),
    permission TEXT NOT NULL,
    PRIMARY KEY (role_id, permission),
    CONSTRAINT role_permissions_permission_format CHECK (permission ~ '^[a-z0-9_]+(\.[a-z0-9_]+)+$')
);

CREATE TABLE user_roles (
    user_id UUID NOT NULL REFERENCES users (id),
    role_id UUID NOT NULL REFERENCES roles (id),
    PRIMARY KEY (user_id, role_id)
);
CREATE INDEX user_roles_role_idx ON user_roles (role_id);

WITH actor AS (
    SELECT coalesce(
        (SELECT u.id FROM access.grants g JOIN users u ON u.id = g.principal_id AND u.deleted_at IS NULL
         WHERE g.principal_kind = 'user' AND g.role_id = 'a0e1d000-0000-4000-8000-000000000001'
             AND g.scope_type = 'tenant' AND (g.expires_at IS NULL OR g.expires_at > now())
         ORDER BY u.created_at, u.id LIMIT 1),
        (SELECT u.id FROM users u ORDER BY u.deleted_at IS NOT NULL, u.created_at, u.id LIMIT 1)) AS id
)
INSERT INTO roles (id, key, name, description, created_at, updated_at, created_by_user_id, updated_by_user_id)
SELECT r.id, r.key, r.name, r.description, r.created_at, r.updated_at,
    CASE WHEN r.key IS NULL THEN actor.id END, CASE WHEN r.key IS NULL THEN actor.id END
FROM access.roles r, actor;

INSERT INTO role_permissions (role_id, permission)
SELECT a.role_id, a.action FROM access.role_actions a;

INSERT INTO user_roles (user_id, role_id)
SELECT DISTINCT g.principal_id, g.role_id FROM access.grants g
JOIN users u ON u.id = g.principal_id
WHERE g.principal_kind = 'user' AND g.scope_type = 'tenant'
    AND (g.expires_at IS NULL OR g.expires_at > now());
