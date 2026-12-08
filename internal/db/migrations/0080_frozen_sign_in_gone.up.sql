-- A12-4d: PPE's own sign-in tables and columns go. 0079 (A12-4b) copied
-- users' sign-in details, their sign-ins and the security log into the
-- foundation's identity module and grants.sql froze the old copies for one
-- release (A12-4c), for a rollback to A12-3; nothing has read or written them
-- since but the Audit log's browser and Usage's devices, for the sign-ins
-- 0079 did not copy (held by a refresh token alone, or ended before).
--
-- 1. Those sign-ins are copied into identity first, ended, so the Audit log
--    and Usage keep their browser until identity's purge removes them, 30
--    days after they ended, as it removes every sign-in. Each gets a token
--    hash no token has (a fresh random UUID's SHA-256 with its id): an ended
--    sign-in signs nothing in, and this one could not even be named.
-- 2. user_sessions, auth_events, their guard and PPE's purge function go.
-- 3. users keeps PPE's own row: its email, password_hash, is_active and
--    last_sign_in_at go (identity holds them).
--
-- A rollback goes to A12-4c: 0080's down recreates the structure, empty.
-- Going on to A12-3 (0079's down) signs every browser in again and starts
-- A12-3's security log empty; anything more needs the backup
-- (docs/deployment.md).

INSERT INTO identity.sessions (id, token_hash, user_id, keep_signed_in, created_at, authenticated_at, aal, amr,
    last_used_at, idle_expires_at, expires_at, ended_at, end_reason, user_agent, ip)
SELECT o.id, sha256(convert_to(gen_random_uuid()::text || o.id::text, 'UTF8')), o.user_id, o.keep_signed_in,
    o.created_at, o.authenticated_at, 1, '{pwd}', o.last_used_at, o.idle_expires_at, o.expires_at,
    coalesce(o.ended_at, (SELECT applied_at FROM schema_migrations WHERE filename = '0079_identity.up.sql'), now()),
    coalesce(o.end_reason, 'signed_out'), o.user_agent, o.ip
FROM user_sessions o
WHERE NOT EXISTS (SELECT 1 FROM identity.sessions s WHERE s.id = o.id);

DROP TABLE user_sessions, auth_events;
DROP FUNCTION auth_events_guard(), purge_auth_events(TIMESTAMPTZ);

DROP INDEX users_email_live_idx;
ALTER TABLE users DROP COLUMN email, DROP COLUMN password_hash, DROP COLUMN is_active, DROP COLUMN last_sign_in_at;
