-- Back to A12-4d, which ends any sign-in waiting for a second factor: every
-- authenticator and recovery code is deleted, so the people who had one sign
-- in with their password alone again (and set one up again after rolling
-- forward). The kind check is 0079's again, NOT VALID: the mfa_reset events
-- already written stay in the log.
DELETE FROM identity.recovery_codes;
DELETE FROM identity.totp;
ALTER TABLE identity.auth_events DROP CONSTRAINT auth_events_kind_check;
ALTER TABLE identity.auth_events ADD CONSTRAINT auth_events_kind_check CHECK (kind IN ('sign_in', 'sign_in_failed', 'mfa_failed',
    'signed_out', 'sessions_ended', 'mfa_enrolled', 'step_up', 'recovery_code_used', 'password_set', 'password_failed',
    'app_signed_in', 'app_signed_out', 'reauth', 'reauth_failed', 'session_ended', 'refresh_reused')) NOT VALID;
