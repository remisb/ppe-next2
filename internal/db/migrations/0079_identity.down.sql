-- Back to A12-3's tables: user_sessions and auth_events were kept, frozen,
-- as they were when 0079 ran; sign-ins and log rows made in identity since
-- are lost (their browsers sign in again), and those it copied take back
-- their end and token (below). users gets back what identity
-- held of each user, those made since included, before identity goes. The
-- emails PPE kept are cleared first: one may have moved to another user
-- since, and users_email_live_idx is checked row by row.
UPDATE users SET email = NULL;
UPDATE users u SET email = i.email, password_hash = coalesce(i.password_hash, '!'), is_active = i.active,
    last_sign_in_at = i.last_sign_in_at
FROM identity.users i
WHERE i.id = u.id;

ALTER TABLE users ALTER COLUMN email SET NOT NULL, ALTER COLUMN password_hash SET NOT NULL;

-- A sign-in 0079 copied keeps what identity did to it since: ended (signed
-- out, by an administrator, by a new password) it stays ended, and its token
-- rotated (Confirm your password) the old one is no longer good. A reason
-- A12-3 does not know is signed_out.
UPDATE user_sessions o SET token_hash = s.token_hash, authenticated_at = s.authenticated_at,
    last_used_at = s.last_used_at, idle_expires_at = s.idle_expires_at, expires_at = s.expires_at,
    ended_at = s.ended_at,
    end_reason = CASE WHEN s.ended_at IS NULL THEN NULL
        WHEN s.end_reason IN ('signed_out', 'ended_elsewhere', 'ended_by_administrator', 'password_changed',
            'password_reset', 'deactivated', 'deleted', 'reused') THEN s.end_reason
        ELSE 'signed_out' END
FROM identity.sessions s
WHERE s.id = o.id AND o.ended_at IS NULL;

-- A sign-in identity does not hold stays signed out: one held by a refresh
-- token alone, which 0079 did not copy and could not be used since (its
-- browser signed in again), and one identity ended that the upkeep has
-- since deleted (30 days after it ended, while a Keep me signed in may
-- last up to 90).
UPDATE user_sessions o SET ended_at = now(), end_reason = 'signed_out'
WHERE o.ended_at IS NULL AND NOT EXISTS (SELECT 1 FROM identity.sessions s WHERE s.id = o.id);

DROP SCHEMA identity CASCADE;
