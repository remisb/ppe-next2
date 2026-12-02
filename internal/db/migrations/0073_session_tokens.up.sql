-- A11-3 (foundation step P6): a sign-in may also be held by an opaque cookie,
-- the browser's session token, instead of a JWT renewed by the refresh token.
-- Only the token's SHA-256 is kept; a sign-in made before, refresh-only, has
-- none until the browser exchanges its refresh token for one.
ALTER TABLE user_sessions ADD COLUMN token_hash BYTEA UNIQUE
    CHECK (token_hash IS NULL OR octet_length(token_hash) = 32);
