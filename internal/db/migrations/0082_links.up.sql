-- A15-2: the foundation's links (linkspg's schema "links"), for identity's
-- one-time codes alone: the code a session hands a published app on its own
-- origin (identity.LinkAppCode), exchanged at once for an app token. PPE
-- sends no invitation or reset link (ppeidentity.AppCodeLinks refuses every
-- other kind). TestPostgresLinksSchemaIsTheModules keeps the copy below
-- equal to the module's 0001. Upkeep purges used and expired codes.

CREATE SCHEMA links;

-- linkspg's 0001_tokens.up.sql
-- Links sent to people (an invitation, a password reset): one row per link,
-- the secret's SHA-256 only. A link is used up (uses_left 0) or expires; the
-- row stays until a purge, so a used link answers Gone, not Not found.
CREATE TABLE links.tokens (
    id          UUID PRIMARY KEY,
    kind        TEXT NOT NULL CHECK (kind ~ '^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$'),
    subject     TEXT NOT NULL,
    secret_hash BYTEA NOT NULL CHECK (length(secret_hash) = 32),
    expires_at  TIMESTAMPTZ NOT NULL,
    uses_left   INT NOT NULL CHECK (uses_left >= 0),
    created_by  UUID,
    created_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ
);

CREATE INDEX tokens_subject_idx ON links.tokens (kind, subject) WHERE uses_left > 0;
CREATE INDEX tokens_expires_idx ON links.tokens (expires_at);
