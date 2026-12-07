-- A12-2c: the tables roles lived in before A12-2a go. 0077 copied them into
-- the foundation's access module and grants.sql froze them for one release,
-- so a rollback to A11-7 could still read them; since A12-2b access decides
-- every request and nothing reads them. Only user_roles and role_permissions
-- point at roles; nothing points at them. A rollback to before A12-2a is no
-- longer possible from here (0078's down rebuilds the tables from access, as
-- far as access remembers).
DROP TABLE user_roles, role_permissions, roles;
