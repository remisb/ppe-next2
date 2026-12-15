-- The API's least-privilege role, ppe_app, and what it may do (ADR 0003,
-- migration 0026). Applied after the migrations on every run of `make migrate`
-- and deploy/migrate.sh, so it holds after a restore (pg_restore --no-acl
-- drops grants) and covers every table. Every statement is idempotent.
--
-- It reads and writes the business tables and uses their sequences; only
-- INSERTs and SELECTs the trails (audit_events, identity.auth_events, audit_seals, audit_seal_stamps,
-- audit_purges, order_lines, asset_numbers, ai_usage), which it purges only through the owner's
-- functions; only reads asset_signed_copies, frozen since signed copies moved into the vault; never deletes an asset assignment; only changes the catalogue's
-- fixed pictures (catalogue_pictures), never adds or deletes one; only reads what others write (schema_migrations, the backup
-- agent's tables); reads the statistics System shows; truncates, alters and
-- creates nothing. A new trail table belongs in the REVOKE below.

DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'ppe_app') THEN
        CREATE ROLE ppe_app NOLOGIN;
    END IF;
END;
$$;

GRANT USAGE ON SCHEMA public TO ppe_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO ppe_app;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO ppe_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO ppe_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO ppe_app;
REVOKE UPDATE, DELETE ON audit_events, audit_seals, audit_seal_stamps, audit_purges, order_lines, asset_numbers, asset_signed_copies, ai_usage FROM ppe_app;
REVOKE DELETE ON asset_assignments FROM ppe_app;
-- Signed copies live in the vault since 0065: the old table is only read (by
-- `api -vault-backfill`) until a later release drops it.
REVOKE INSERT ON asset_signed_copies FROM ppe_app;
REVOKE INSERT, DELETE ON catalogue_pictures FROM ppe_app;
REVOKE INSERT, UPDATE, DELETE ON schema_migrations, dbbackup_runs, dbbackup_agents FROM ppe_app;
REVOKE EXECUTE ON FUNCTION purge_audit_events(TIMESTAMPTZ) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION purge_audit_events(TIMESTAMPTZ) TO ppe_app;
-- The ledger's one allowed change: an employee's link cleared when their personnel file is shredded.
REVOKE EXECUTE ON FUNCTION clear_ai_usage_employee(UUID) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION clear_ai_usage_employee(UUID) TO ppe_app;
-- Personnel files (ADR 0007), in its own schema: the same DML. Its identity
-- documents and people's keys live in the vault since 0086 (ADR 0010; 0087
-- dropped the old tables), so what is left here is the kept scans.
GRANT USAGE ON SCHEMA personnel TO ppe_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA personnel TO ppe_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA personnel GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO ppe_app;
-- A kept scan (migration 0053) is written once and deleted (Remove, or once it expires); the one
-- change it gets is being saved as a document (migration 0056): its state and links, nothing sealed.
REVOKE UPDATE ON personnel.scans FROM ppe_app;
GRANT UPDATE (state, document_id, employee_id) ON personnel.scans TO ppe_app;
-- 0087 dropped the old identity tables; its down brings them back only readable, as 0086 left them.
DO $$
BEGIN
    IF to_regclass('personnel.subjects') IS NOT NULL THEN
        REVOKE INSERT, UPDATE, DELETE ON personnel.subjects, personnel.subject_keys, personnel.identity_documents,
            personnel.document_copies FROM ppe_app;
    END IF;
END;
$$;
-- Rewrapping a data key under a new master key (api -rewrap, migration 0069)
-- runs as the owner: ppe_app may not UPDATE a key, but through these functions
-- it can replace one with another blob under another key id. That gives it no
-- more than its DELETE already does: a data key opens only with the master key,
-- which ppe_app never holds, and only for its own row's context. A person's key
-- (vault.rewrap_person_key, below) is the exception: ppe_app may not DELETE it,
-- yet could replace it and so make the person's documents unreadable; trusting
-- the API with that is as trusting it with the Legal Hold (ADR 0010).
REVOKE EXECUTE ON FUNCTION personnel.rewrap_scan_key(UUID, BYTEA, SMALLINT, BYTEA) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION personnel.rewrap_scan_key(UUID, BYTEA, SMALLINT, BYTEA) TO ppe_app;
-- App Launcher (ADR 0009), in its own schema: the same DML as the business
-- tables (tiles are retired, never deleted, by the service).
GRANT USAGE ON SCHEMA launcher TO ppe_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA launcher TO ppe_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA launcher GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO ppe_app;
-- Document Vault (ADR 0008), in its own schema: the same DML, except that a
-- document's versions and files are written once and never changed or deleted.
GRANT USAGE ON SCHEMA vault TO ppe_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA vault TO ppe_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA vault GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO ppe_app;
REVOKE UPDATE, DELETE ON vault.versions, vault.files FROM ppe_app;
-- A sealed document's data key is written once and deleted by the shredding,
-- never changed in place (re-sealing under a new master key is the owner's);
-- the shredding runs as the owner.
REVOKE UPDATE ON vault.document_keys FROM ppe_app;
-- A document is deleted only by the owner's shredding (vault.shred_document,
-- vault.shred_person); identity documents are listed since A16-4 (ADR 0010).
REVOKE DELETE ON vault.documents FROM ppe_app;
REVOKE EXECUTE ON FUNCTION vault.shred_document(UUID, TIMESTAMPTZ, DATE) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION vault.shred_document(UUID, TIMESTAMPTZ, DATE) TO ppe_app;
REVOKE EXECUTE ON FUNCTION vault.rewrap_document_key(UUID, BYTEA, SMALLINT, BYTEA) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION vault.rewrap_document_key(UUID, BYTEA, SMALLINT, BYTEA) TO ppe_app;
-- Identity documents (ADR 0010, 0085): a person's data key is written once,
-- re-sealed only through vault.rewrap_person_key; a person, their documents'
-- details and their blind indexes are deleted only by vault.shred_person (the
-- owner's). ppe_app changes a person's end day and hold, a document's Add to
-- Employee Record and superseding, and frees a number when its document is
-- removed (live), nothing else.
REVOKE UPDATE, DELETE ON vault.person_keys FROM ppe_app;
REVOKE UPDATE, DELETE ON vault.people, vault.identity_details, vault.blind_indexes FROM ppe_app;
GRANT UPDATE (employment_ended_on, hold_until, hold_reason, updated_at, updated_by_user_id) ON vault.people TO ppe_app;
GRANT UPDATE (on_employee_record, superseded_at) ON vault.identity_details TO ppe_app;
GRANT UPDATE (live) ON vault.blind_indexes TO ppe_app;
REVOKE EXECUTE ON FUNCTION vault.shred_person(UUID, DATE) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION vault.shred_person(UUID, DATE) TO ppe_app;
REVOKE EXECUTE ON FUNCTION vault.rewrap_person_key(UUID, BYTEA, SMALLINT, BYTEA) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION vault.rewrap_person_key(UUID, BYTEA, SMALLINT, BYTEA) TO ppe_app;
-- The outbox (ADR 0008): jobs are inserted, claimed and finished, never
-- deleted but by the owner's purge; workers' heartbeats are written freely.
GRANT USAGE ON SCHEMA outbox TO ppe_app;
GRANT SELECT, INSERT, UPDATE ON outbox.jobs TO ppe_app;
REVOKE DELETE ON outbox.jobs FROM ppe_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON outbox.workers TO ppe_app;
REVOKE EXECUTE ON FUNCTION outbox.purge_jobs(TIMESTAMPTZ, TIMESTAMPTZ) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION outbox.purge_jobs(TIMESTAMPTZ, TIMESTAMPTZ) TO ppe_app;
-- Roles and grants (the foundation's access module, A12-2a, migration 0077),
-- in its own schema: the same DML (roles are changed and deleted, grants
-- added and revoked, versions bumped, by the service).
GRANT USAGE ON SCHEMA access TO ppe_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA access TO ppe_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA access GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO ppe_app;
-- Users, their sign-ins and the security log (the foundation's identity
-- module, A12-4b, migration 0079), in its own schema: the same DML, except
-- that its security log is only inserted and read (its trigger refuses the
-- rest too), and purged only through the owner's identity.purge_auth_events.
GRANT USAGE ON SCHEMA identity TO ppe_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA identity TO ppe_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA identity GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO ppe_app;
REVOKE UPDATE, DELETE ON identity.auth_events FROM ppe_app;
REVOKE EXECUTE ON FUNCTION identity.purge_auth_events(TIMESTAMPTZ) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION identity.purge_auth_events(TIMESTAMPTZ) TO ppe_app;
-- One-time codes for published apps (the foundation's links module, A15-2,
-- migration 0082): issued, redeemed and purged by the API.
GRANT USAGE ON SCHEMA links TO ppe_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA links TO ppe_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA links GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO ppe_app;
-- The Competence context (ADR 0011), in its own schema: the same DML; a
-- published topology version is never changed or deleted (its trigger).
GRANT USAGE ON SCHEMA competence TO ppe_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA competence TO ppe_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA competence GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO ppe_app;
-- Other sessions' state on System (connections, the oldest transaction).
GRANT pg_read_all_stats TO ppe_app;
