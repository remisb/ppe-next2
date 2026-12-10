-- Reverts 0086: the identity documents go back into personnel.*, as they
-- stand in the vault now (saved, changed, removed or held since, and without
-- the people shredded since), byte for byte, and the vault's identity tables
-- are emptied, as 0085 found them. The kept scans point at personnel's rows
-- again, and ppe_app may write the four tables as before.

SET LOCAL lock_timeout = '10s';
LOCK TABLE vault.people, vault.person_keys, vault.blind_indexes, vault.identity_details, vault.documents,
    personnel.subjects, personnel.subject_keys, personnel.identity_documents, personnel.document_copies,
    personnel.scans IN EXCLUSIVE MODE;

INSERT INTO personnel.subjects (employee_id, personal_index, employment_ended_on, hold_until, hold_reason, created_at,
    updated_at, updated_by_user_id)
SELECT p.employee_id,
    (SELECT b.digest FROM vault.blind_indexes b WHERE b.purpose = 'person.personal_code' AND b.employee_id = p.employee_id),
    p.employment_ended_on, p.hold_until, p.hold_reason, p.created_at, p.updated_at, p.updated_by_user_id
FROM vault.people p;

INSERT INTO personnel.subject_keys (employee_id, sealed_key, key_id, created_at)
SELECT employee_id, sealed_key, key_id, created_at FROM vault.person_keys;

INSERT INTO personnel.identity_documents (id, employee_id, kind, issuing_state, issued_on, expires_on, on_employee_record,
    sealed, number_index, superseded_at, created_at, created_by_user_id, updated_at, updated_by_user_id, deleted_at,
    deleted_by_user_id)
SELECT d.id, d.person_id, substr(d.type, 10), i.issuing_state, d.valid_from, d.valid_until, i.on_employee_record,
    i.fields_sealed, b.digest, i.superseded_at, d.created_at, d.created_by_user_id, d.updated_at, d.updated_by_user_id,
    d.deleted_at, d.deleted_by_user_id
FROM vault.documents d
JOIN vault.identity_details i ON i.document_id = d.id
JOIN vault.blind_indexes b ON b.document_id = d.id
WHERE d.person_id IS NOT NULL;

INSERT INTO personnel.document_copies (id, document_id, side, object_key, sha256, bytes, created_at, created_by_user_id)
SELECT f.id, v.document_id, f.role, f.object_key, decode(f.sha256, 'hex'), f.size_bytes, f.created_at, f.created_by_user_id
FROM vault.files f
JOIN vault.versions v ON v.id = f.version_id
JOIN vault.documents d ON d.id = v.document_id
WHERE d.person_id IS NOT NULL;

DO $$
BEGIN
    IF (SELECT count(*) FROM personnel.subjects) <> (SELECT count(*) FROM vault.people)
        OR (SELECT count(*) FROM personnel.subject_keys) <> (SELECT count(*) FROM vault.person_keys)
        OR (SELECT count(*) FROM personnel.identity_documents) <> (SELECT count(*) FROM vault.documents WHERE person_id IS NOT NULL)
        OR (SELECT count(*) FROM personnel.document_copies) <> (SELECT count(*) FROM vault.files f
            JOIN vault.versions v ON v.id = f.version_id JOIN vault.documents d ON d.id = v.document_id WHERE d.person_id IS NOT NULL) THEN
        RAISE EXCEPTION '0086 down: personnel.* does not hold every identity row of the vault''s';
    END IF;
END;
$$;

ALTER TABLE personnel.scans
    DROP CONSTRAINT scans_document_id_fkey,
    ADD CONSTRAINT scans_document_id_fkey FOREIGN KEY (document_id) REFERENCES personnel.identity_documents (id) ON DELETE CASCADE;

-- The vault's identity rows, as vault.shred_person deletes them.
SELECT set_config('ppe.vault_shred', 'on', true);
DELETE FROM vault.version_text t USING vault.versions v, vault.documents d
    WHERE t.version_id = v.id AND v.document_id = d.id AND d.person_id IS NOT NULL;
DELETE FROM vault.files f USING vault.versions v, vault.documents d
    WHERE f.version_id = v.id AND v.document_id = d.id AND d.person_id IS NOT NULL;
DELETE FROM vault.versions v USING vault.documents d WHERE v.document_id = d.id AND d.person_id IS NOT NULL;
DELETE FROM vault.links l USING vault.documents d WHERE l.document_id = d.id AND d.person_id IS NOT NULL;
DELETE FROM vault.blind_indexes;
DELETE FROM vault.identity_details;
DELETE FROM vault.documents WHERE person_id IS NOT NULL;
DELETE FROM vault.person_keys;
DELETE FROM vault.people;
SELECT set_config('ppe.vault_shred', 'off', true);

-- As grants.sql gave them before 0086: a data key is never updated in place.
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'ppe_app') THEN
        GRANT INSERT, UPDATE, DELETE ON personnel.subjects, personnel.identity_documents, personnel.document_copies TO ppe_app;
        GRANT INSERT, DELETE ON personnel.subject_keys TO ppe_app;
        GRANT EXECUTE ON FUNCTION personnel.rewrap_subject_key(UUID, BYTEA, SMALLINT, BYTEA) TO ppe_app;
    END IF;
END;
$$;
