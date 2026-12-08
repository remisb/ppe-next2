-- A12-4b: users, sessions and the security log move into the foundation's
-- identity module (v0.17.0, identitypg's schema "identity"). PPE runs the
-- module's SQL with its own migrations, as it did for access (0077);
-- TestPostgresIdentitySchemaIsTheModules keeps the copy below equal to the
-- module's 0001 to 0005, functions and triggers included.
--
-- 1. The schema and the module's tables, copied unchanged.
-- 2. The data copied:
--    - every user, deleted ones too (their ids stay referenced): the email
--      trimmed and lower-cased, language as locale, a hash of '!' (no
--      password, the sync user) as none, is_active as active;
--    - every sign-in that holds a session token (A11-3) with its token's
--      hash, at AAL1 by password, so no browser signed in by its cookie is
--      signed out; sign-ins held by a refresh token alone are not copied
--      (the refresh exchange goes with A12-4b: such a browser signs in once
--      more);
--    - the security log, as it is (occurred_at as at, email_hash as
--      email_index); its email index stays PPE's email hash, which PPE's
--      key adapter gives identity (internal/platform/identitykeys).
-- 3. users keeps PPE's own row (name, language, the actor keys) and the
--    keys 80-odd tables hold; its email and password_hash may be NULL from
--    now on, as PPE no longer writes them, is_active or last_sign_in_at.
--    user_sessions and auth_events stay one release, frozen (grants.sql
--    revokes their writes from ppe_app): a rollback to A12-3 reads them as
--    they were at this deploy. A12-4d drops them and those columns.

CREATE SCHEMA identity;

-- identitypg's 0001_identity.up.sql
-- Users, their sign-ins (opaque sessions: only the token's SHA-256), their
-- authenticator (the secret sealed by package keys, purpose identity.totp),
-- recovery codes (keyed hashes) and the security log.
CREATE TABLE identity.users (
    id              UUID PRIMARY KEY,
    email           TEXT NOT NULL CHECK (email <> '' AND email = lower(email)),
    name            TEXT NOT NULL CHECK (name <> ''),
    locale          TEXT NOT NULL DEFAULT '',
    password_hash   TEXT,
    active          BOOLEAN NOT NULL DEFAULT true,
    created_at      TIMESTAMPTZ NOT NULL,
    updated_at      TIMESTAMPTZ NOT NULL,
    password_set_at TIMESTAMPTZ,
    last_sign_in_at TIMESTAMPTZ,
    deleted_at      TIMESTAMPTZ
);
CREATE UNIQUE INDEX users_email_live_idx ON identity.users (email) WHERE deleted_at IS NULL;

CREATE TABLE identity.sessions (
    id               UUID PRIMARY KEY,
    token_hash       BYTEA NOT NULL UNIQUE CHECK (length(token_hash) = 32),
    user_id          UUID NOT NULL REFERENCES identity.users (id),
    keep_signed_in   BOOLEAN NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL,
    authenticated_at TIMESTAMPTZ NOT NULL,
    aal              SMALLINT NOT NULL CHECK (aal IN (1, 2)),
    amr              TEXT[] NOT NULL DEFAULT '{}',
    mfa_pending      BOOLEAN NOT NULL DEFAULT false,
    mfa_failures     INT NOT NULL DEFAULT 0,
    last_used_at     TIMESTAMPTZ NOT NULL,
    idle_expires_at  TIMESTAMPTZ NOT NULL,
    expires_at       TIMESTAMPTZ NOT NULL,
    ended_at         TIMESTAMPTZ,
    end_reason       TEXT,
    user_agent       TEXT NOT NULL DEFAULT '',
    ip               TEXT NOT NULL DEFAULT '',
    CHECK ((ended_at IS NULL) = (end_reason IS NULL))
);
CREATE INDEX sessions_user_live_idx ON identity.sessions (user_id) WHERE ended_at IS NULL;

CREATE TABLE identity.totp (
    user_id        UUID PRIMARY KEY REFERENCES identity.users (id),
    sealed         BYTEA,
    confirmed_at   TIMESTAMPTZ,
    last_step      BIGINT NOT NULL DEFAULT 0,
    pending_sealed BYTEA,
    pending_at     TIMESTAMPTZ,
    CHECK ((sealed IS NULL) = (confirmed_at IS NULL))
);

CREATE TABLE identity.recovery_codes (
    user_id    UUID NOT NULL REFERENCES identity.users (id),
    code_hash  BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    used_at    TIMESTAMPTZ,
    PRIMARY KEY (user_id, code_hash)
);

-- The security log: append-only, apart from the audit trail.
CREATE TABLE identity.auth_events (
    id          UUID PRIMARY KEY,
    at          TIMESTAMPTZ NOT NULL,
    kind        TEXT NOT NULL CHECK (kind IN ('sign_in', 'sign_in_failed', 'mfa_failed', 'signed_out', 'sessions_ended',
                    'mfa_enrolled', 'step_up', 'recovery_code_used', 'password_set', 'password_failed')),
    user_id     UUID,
    email_index BYTEA,
    session_id  UUID,
    reason      TEXT NOT NULL DEFAULT '',
    ip          TEXT NOT NULL DEFAULT '',
    user_agent  TEXT NOT NULL DEFAULT '',
    request_id  TEXT NOT NULL DEFAULT ''
);
CREATE INDEX auth_events_email_idx ON identity.auth_events (email_index, at) WHERE email_index IS NOT NULL;
CREATE INDEX auth_events_user_idx ON identity.auth_events (user_id, kind, at) WHERE user_id IS NOT NULL;

CREATE FUNCTION identity.refuse_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'identity.auth_events is append-only' USING ERRCODE = 'insufficient_privilege';
END $$;
CREATE TRIGGER auth_events_append_only BEFORE UPDATE OR DELETE ON identity.auth_events
    FOR EACH ROW EXECUTE FUNCTION identity.refuse_change();
CREATE TRIGGER auth_events_no_truncate BEFORE TRUNCATE ON identity.auth_events
    FOR EACH STATEMENT EXECUTE FUNCTION identity.refuse_change();

-- identitypg's 0002_app_tokens.up.sql
-- App tokens (ADR 0006): a published app on its own origin, handed over by
-- a session with PKCE, acts for its user within the actions its host
-- declares for it. A token is stored by the hash of its secret and ends
-- with its session (checked on every use), after an hour, on a refresh
-- (replaced_by) or when the app signs out.
CREATE TABLE identity.app_tokens (
    id          UUID PRIMARY KEY,
    token_hash  BYTEA NOT NULL UNIQUE CHECK (length(token_hash) = 32),
    session_id  UUID NOT NULL REFERENCES identity.sessions (id),
    user_id     UUID NOT NULL REFERENCES identity.users (id),
    app         TEXT NOT NULL CHECK (app ~ '^[a-z][a-z0-9-]{1,30}$'),
    actions     TEXT[] NOT NULL CHECK (cardinality(actions) > 0),
    created_at  TIMESTAMPTZ NOT NULL,
    expires_at  TIMESTAMPTZ NOT NULL,
    revoked_at  TIMESTAMPTZ,
    replaced_by UUID REFERENCES identity.app_tokens (id),
    CHECK (expires_at > created_at),
    CHECK (replaced_by IS NULL OR revoked_at IS NOT NULL)
);
CREATE INDEX app_tokens_session_idx ON identity.app_tokens (session_id);

ALTER TABLE identity.auth_events DROP CONSTRAINT auth_events_kind_check;
ALTER TABLE identity.auth_events ADD CONSTRAINT auth_events_kind_check CHECK (kind IN ('sign_in', 'sign_in_failed', 'mfa_failed',
    'signed_out', 'sessions_ended', 'mfa_enrolled', 'step_up', 'recovery_code_used', 'password_set', 'password_failed',
    'app_signed_in', 'app_signed_out'));

-- identitypg's 0003_ppe_needs.up.sql
-- What a host moving its own sign-in into identity needs of the security log
-- (A12-3): who acted for someone else (an administrator ending their
-- sessions) and through which app, the kinds a password re-confirmation and
-- an administrator's ending add, the kind an imported log may carry
-- (refresh_reused), reading it newest first, and a purge of rows older than
-- 30 days. The log stays append-only otherwise: a row younger than 30 days
-- is never deleted, whoever asks.
ALTER TABLE identity.auth_events
    ADD COLUMN actor_user_id UUID,
    ADD COLUMN source TEXT NOT NULL DEFAULT '';
ALTER TABLE identity.auth_events DROP CONSTRAINT auth_events_kind_check;
ALTER TABLE identity.auth_events ADD CONSTRAINT auth_events_kind_check CHECK (kind IN ('sign_in', 'sign_in_failed', 'mfa_failed',
    'signed_out', 'sessions_ended', 'mfa_enrolled', 'step_up', 'recovery_code_used', 'password_set', 'password_failed',
    'app_signed_in', 'app_signed_out', 'reauth', 'reauth_failed', 'session_ended', 'refresh_reused'));
CREATE INDEX auth_events_at_idx ON identity.auth_events (at, id);
CREATE INDEX auth_events_actor_idx ON identity.auth_events (actor_user_id, at) WHERE actor_user_id IS NOT NULL;

-- A delete passes only inside purge_auth_events (its flag) and only for a
-- row older than 30 days; updates and TRUNCATE are refused as before.
CREATE OR REPLACE FUNCTION identity.refuse_change() RETURNS trigger
    LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    IF TG_OP = 'DELETE' AND current_setting('identity.purging', true) = 'on' AND OLD.at < now() - interval '30 days' THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'identity.auth_events is append-only' USING ERRCODE = 'insufficient_privilege';
END $$;

-- purge_auth_events deletes the log's rows older than before, which must be
-- at least 30 days ago, and says how many. It runs as its owner, so a
-- host's application role needs only EXECUTE (granted by the host).
CREATE FUNCTION identity.purge_auth_events(before TIMESTAMPTZ) RETURNS BIGINT
    LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    n BIGINT;
BEGIN
    IF before IS NULL OR before > now() - interval '30 days' THEN
        RAISE EXCEPTION 'identity.auth_events keeps 30 days at least' USING ERRCODE = 'invalid_parameter_value';
    END IF;
    PERFORM set_config('identity.purging', 'on', true);
    DELETE FROM identity.auth_events WHERE at < before;
    GET DIAGNOSTICS n = ROW_COUNT;
    PERFORM set_config('identity.purging', 'off', true);
    RETURN n;
END $$;
REVOKE ALL ON FUNCTION identity.purge_auth_events(TIMESTAMPTZ) FROM PUBLIC;

-- identitypg's 0004_api_tokens.up.sql
-- API tokens (A12-3): a user's credential for a client that is no browser
-- (a script, a mobile app), apt_<id>.<secret>, stored by the SHA-256 of the
-- whole token and shown once. It acts through its owner's grants, capped by
-- its capabilities (read, write or full); it always expires, and ends when
-- revoked or when its owner is deactivated or deleted (checked on every
-- use).
CREATE TABLE identity.api_tokens (
    id           UUID PRIMARY KEY,
    secret_hash  BYTEA NOT NULL UNIQUE CHECK (length(secret_hash) = 32),
    user_id      UUID NOT NULL REFERENCES identity.users (id),
    name         TEXT NOT NULL CHECK (name <> '' AND length(name) <= 100),
    last4        TEXT NOT NULL CHECK (length(last4) = 4),
    caps         TEXT NOT NULL CHECK (caps IN ('read', 'write', 'full')),
    created_at   TIMESTAMPTZ NOT NULL,
    expires_at   TIMESTAMPTZ NOT NULL,
    last_used_at TIMESTAMPTZ,
    revoked_at   TIMESTAMPTZ,
    revoked_by   UUID,
    CHECK (expires_at > created_at),
    CHECK ((revoked_at IS NULL) = (revoked_by IS NULL))
);
CREATE INDEX api_tokens_user_idx ON identity.api_tokens (user_id);

-- identitypg's 0005_truncate_flag.up.sql
-- A host's test resets empty the security log with everything else (A12-4a):
-- TRUNCATE passes in a transaction that sets identity.allow_truncate = on,
-- as PPE's own logs do with ppe.allow_truncate. Rows are still never
-- updated, and deleted one by one only by purge_auth_events.
CREATE OR REPLACE FUNCTION identity.refuse_change() RETURNS trigger
    LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    IF TG_OP = 'DELETE' AND current_setting('identity.purging', true) = 'on' AND OLD.at < now() - interval '30 days' THEN
        RETURN OLD;
    END IF;
    IF TG_OP = 'TRUNCATE' AND current_setting('identity.allow_truncate', true) = 'on' THEN
        RETURN NULL;
    END IF;
    RAISE EXCEPTION 'identity.auth_events is append-only' USING ERRCODE = 'insufficient_privilege';
END $$;

-- The data.
INSERT INTO identity.users (id, email, name, locale, password_hash, active, created_at, updated_at, last_sign_in_at, deleted_at)
SELECT id, lower(btrim(email)), name, language, NULLIF(password_hash, '!'), is_active, created_at, updated_at, last_sign_in_at, deleted_at
FROM users;

INSERT INTO identity.sessions (id, token_hash, user_id, keep_signed_in, created_at, authenticated_at, aal, amr,
    last_used_at, idle_expires_at, expires_at, ended_at, end_reason, user_agent, ip)
SELECT id, token_hash, user_id, keep_signed_in, created_at, authenticated_at, 1, '{pwd}',
    last_used_at, idle_expires_at, expires_at, ended_at,
    CASE WHEN ended_at IS NOT NULL THEN coalesce(end_reason, 'signed_out') END, user_agent, ip
FROM user_sessions
WHERE token_hash IS NOT NULL;

-- Rows the log's trigger lets in, as an INSERT (no UPDATE or DELETE).
INSERT INTO identity.auth_events (id, at, kind, user_id, email_index, session_id, reason, ip, user_agent, request_id,
    actor_user_id, source)
SELECT id, occurred_at, kind, user_id, email_hash, session_id, coalesce(reason, ''), coalesce(ip, ''),
    coalesce(user_agent, ''), coalesce(request_id, ''), actor_user_id, coalesce(source, '')
FROM auth_events;

ALTER TABLE users ALTER COLUMN email DROP NOT NULL, ALTER COLUMN password_hash DROP NOT NULL;
