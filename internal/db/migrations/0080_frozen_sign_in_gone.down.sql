-- 0080's down recreates, empty, what 0080 dropped, as 0001, 0020, 0024, 0026,
-- 0042, 0073 and 0079 had left it: enough for A12-4c's code and for 0079's
-- down after it. It refills nothing: users' sign-in details, sign-ins and the
-- security log stay identity's (0079's down copies users' back; sign-ins and
-- events before it are lost to A12-3). The sign-ins 0080 copied into identity,
-- all ended, stay there.

ALTER TABLE users
    ADD COLUMN email TEXT,
    ADD COLUMN password_hash TEXT,
    ADD COLUMN is_active BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN last_sign_in_at TIMESTAMPTZ;
CREATE UNIQUE INDEX users_email_live_idx ON users (lower(email)) WHERE deleted_at IS NULL;

CREATE TABLE user_sessions (
    id               UUID PRIMARY KEY,
    user_id          UUID NOT NULL REFERENCES users (id),
    seed             BYTEA NOT NULL,
    generation       INTEGER NOT NULL CHECK (generation >= 1),
    rotated_at       TIMESTAMPTZ NOT NULL,
    keep_signed_in   BOOLEAN NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL,
    authenticated_at TIMESTAMPTZ NOT NULL,
    last_used_at     TIMESTAMPTZ NOT NULL,
    idle_expires_at  TIMESTAMPTZ NOT NULL,
    expires_at       TIMESTAMPTZ NOT NULL,
    ended_at         TIMESTAMPTZ,
    end_reason       TEXT,
    user_agent       TEXT NOT NULL,
    ip               TEXT NOT NULL,
    token_hash       BYTEA UNIQUE CONSTRAINT user_sessions_token_hash_check CHECK (token_hash IS NULL OR octet_length(token_hash) = 32),

    CONSTRAINT user_sessions_end_pair CHECK ((ended_at IS NULL) = (end_reason IS NULL)),
    CONSTRAINT user_sessions_end_reason_known CHECK (end_reason IN (
        'signed_out', 'ended_elsewhere', 'ended_by_administrator', 'password_changed', 'password_reset',
        'deactivated', 'deleted', 'reused'
    ))
);
CREATE INDEX user_sessions_user_live_idx ON user_sessions (user_id) WHERE ended_at IS NULL;

CREATE TABLE auth_events (
    id            UUID PRIMARY KEY,
    occurred_at   TIMESTAMPTZ NOT NULL,
    kind          TEXT NOT NULL CHECK (kind IN (
        'sign_in', 'sign_in_failed', 'reauth', 'reauth_failed',
        'signed_out', 'session_ended', 'refresh_reused'
    )),
    user_id       UUID REFERENCES users (id),
    actor_user_id UUID REFERENCES users (id),
    email_hash    BYTEA CHECK (length(email_hash) = 32),
    session_id    UUID,
    reason        TEXT CHECK (reason IN (
        'unknown_email', 'bad_password', 'inactive', 'too_many_attempts',
        'signed_out', 'ended_elsewhere', 'ended_by_administrator', 'password_changed', 'password_reset',
        'deactivated', 'deleted', 'reused'
    )),
    ip            TEXT,
    user_agent    TEXT,
    request_id    TEXT CHECK (request_id <> '' AND length(request_id) <= 64),
    source        TEXT CONSTRAINT auth_events_source_check CHECK (source ~ '^[a-z][a-z0-9_-]{1,30}$')
);
CREATE INDEX auth_events_time_idx  ON auth_events (occurred_at DESC, id DESC);
CREATE INDEX auth_events_user_idx  ON auth_events (user_id, occurred_at DESC, id DESC) WHERE user_id IS NOT NULL;
CREATE INDEX auth_events_email_idx ON auth_events (email_hash, occurred_at DESC) WHERE email_hash IS NOT NULL;

CREATE FUNCTION auth_events_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' AND current_setting('ppe.purge_auth_events', true) = 'on'
            AND OLD.occurred_at < now() - interval '30 days' THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'auth_events is append-only; only the purge deletes rows older than its retention';
END;
$$;
CREATE TRIGGER auth_events_guard
    BEFORE UPDATE OR DELETE ON auth_events
    FOR EACH ROW EXECUTE FUNCTION auth_events_guard();
CREATE TRIGGER auth_events_no_truncate BEFORE TRUNCATE ON auth_events FOR EACH STATEMENT EXECUTE FUNCTION refuse_truncate();

CREATE FUNCTION purge_auth_events(boundary TIMESTAMPTZ) RETURNS BIGINT
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
DECLARE n BIGINT;
BEGIN
    IF boundary > now() - interval '30 days' THEN
        RAISE EXCEPTION 'security events are kept at least 30 days';
    END IF;
    PERFORM set_config('ppe.purge_auth_events', 'on', true);
    DELETE FROM auth_events WHERE occurred_at < boundary;
    GET DIAGNOSTICS n = ROW_COUNT;
    PERFORM set_config('ppe.purge_auth_events', 'off', true);
    RETURN n;
END;
$$;
REVOKE EXECUTE ON FUNCTION purge_auth_events(TIMESTAMPTZ) FROM PUBLIC;
