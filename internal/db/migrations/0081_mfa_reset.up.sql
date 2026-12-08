-- A second factor for the sensitive roles (A12-5b): identity's security log
-- gains mfa_reset, an authenticator cleared by an administrator or by the
-- reset command, as the foundation's identitypg 0006 (v0.18.0) adds it.
-- TestPostgresIdentitySchemaIsTheModules keeps this schema the module's.
ALTER TABLE identity.auth_events DROP CONSTRAINT auth_events_kind_check;
ALTER TABLE identity.auth_events ADD CONSTRAINT auth_events_kind_check CHECK (kind IN ('sign_in', 'sign_in_failed', 'mfa_failed',
    'signed_out', 'sessions_ended', 'mfa_enrolled', 'step_up', 'recovery_code_used', 'password_set', 'password_failed',
    'app_signed_in', 'app_signed_out', 'reauth', 'reauth_failed', 'session_ended', 'refresh_reused', 'mfa_reset'));
