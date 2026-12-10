-- A16-3 (ADR 0010): Personnel files' identity documents move into the
-- Document Vault's identity tables (0085), and Personnel files keeps them
-- there from this release on. Every id, object key, sealed byte, key id,
-- digest, timestamp and actor is kept: the ciphertexts are sealed under the
-- person's key with contexts that name these ids (ppe.personnel.*), so they
-- open as before, and the copies' objects stay where they are in the store.
--
-- The originals are deleted once the copy is checked, in this transaction:
-- a person shredded in the vault (vault.shred_person) must leave no data key
-- or sealed field behind in personnel.*. The down migration refills them
-- from the vault.
--
-- 1. The four tables and the kept scans are locked against writes (the
--    release before this one is still serving while it runs).
-- 2. The rows are copied, each document as identity.InsertDocument writes
--    one (internal/vault/identity): type identity.<kind> and its words,
--    sealed, no title or number, valid from its issue to its expiry, label
--    personnel; its details; one version whose id is its own, hashed as
--    identity.Hash; a sealed JPEG file per copy in the role of its side
--    (<side>.jpg); its text skipped; a locked link to the employee named as
--    the vault names one; its number's index, live while it is not removed.
-- 3. The copy is compared with the originals, row by row and byte by byte;
--    any difference fails the migration, and with it the deploy.
-- 4. A kept scan saved as a document points at the vault's row; the
--    originals go only after that, so the old cascade cannot take the scans.
-- 5. ppe_app may no longer write the four tables or rewrap their keys
--    (grants.sql repeats this), so the old release's saves fail rather than
--    land in empty tables.

-- 1.
SET LOCAL lock_timeout = '10s';
LOCK TABLE personnel.subjects, personnel.subject_keys, personnel.identity_documents, personnel.document_copies,
    personnel.scans IN EXCLUSIVE MODE;

-- 2.
INSERT INTO vault.people (employee_id, employment_ended_on, hold_until, hold_reason, created_at, updated_at, updated_by_user_id)
SELECT employee_id, employment_ended_on, hold_until, hold_reason, created_at, updated_at, updated_by_user_id
FROM personnel.subjects;

INSERT INTO vault.person_keys (employee_id, sealed_key, key_id, created_at)
SELECT employee_id, sealed_key, key_id, created_at FROM personnel.subject_keys;

INSERT INTO vault.blind_indexes (purpose, digest, employee_id, created_at)
SELECT 'person.personal_code', personal_index, employee_id, created_at
FROM personnel.subjects WHERE personal_index IS NOT NULL;

-- The types' words are vault/types.go's (identity.InsertDocument reads them
-- there); TestPostgresIdentityMoveIsInsertDocument keeps the two the same.
INSERT INTO vault.documents (id, type, type_words, title, valid_from, valid_until, origin, sealed, labels, person_id,
    created_at, created_by_user_id, updated_at, updated_by_user_id, deleted_at, deleted_by_user_id)
SELECT d.id, 'identity.' || d.kind,
    CASE d.kind
        WHEN 'passport' THEN 'passport pasas паспорт'
        WHEN 'id_card' THEN 'identity card id card asmens tapatybės kortelė удостоверение личности'
        WHEN 'residence_permit' THEN 'residence permit leidimas gyventi вид на жительство'
    END,
    '', d.issued_on, d.expires_on, 'uploaded', true, '{personnel}', d.employee_id,
    d.created_at, d.created_by_user_id, d.updated_at, d.updated_by_user_id, d.deleted_at, d.deleted_by_user_id
FROM personnel.identity_documents d;

INSERT INTO vault.identity_details (document_id, issuing_state, on_employee_record, fields_sealed, superseded_at)
SELECT id, issuing_state, on_employee_record, sealed, superseded_at FROM personnel.identity_documents;

-- The hash is identity.HashSQL over the document's copies.
INSERT INTO vault.versions (id, document_id, number, origin, document_hash, created_at, created_by_user_id)
SELECT d.id, d.id, 1, 'original',
    (SELECT encode(sha256(convert_to(coalesce(string_agg(c.side || ':' || encode(c.sha256, 'hex'), E'\n'
            ORDER BY c.side COLLATE "C"), ''), 'UTF8')), 'hex')
     FROM personnel.document_copies c WHERE c.document_id = d.id),
    d.created_at, d.created_by_user_id
FROM personnel.identity_documents d;

INSERT INTO vault.files (id, version_id, role, object_key, file_name, content_type, size_bytes, sha256, sealed,
    created_at, created_by_user_id)
SELECT id, document_id, side, object_key, side || '.jpg', 'image/jpeg', bytes, encode(sha256, 'hex'), true,
    created_at, created_by_user_id
FROM personnel.document_copies;

INSERT INTO vault.version_text (version_id, state) SELECT id, 'skipped' FROM personnel.identity_documents;

INSERT INTO vault.links (document_id, subject_kind, subject_id, employee_id, label, locked, created_at, created_by_user_id)
SELECT d.id, 'employee', d.employee_id, d.employee_id, e.first_name || ' ' || e.last_name, true, d.created_at, d.created_by_user_id
FROM personnel.identity_documents d JOIN employees e ON e.id = d.employee_id;

INSERT INTO vault.blind_indexes (purpose, digest, employee_id, document_id, live, created_at)
SELECT 'identity.number', number_index, employee_id, id, deleted_at IS NULL, created_at
FROM personnel.identity_documents;

SELECT vault.refresh_search(id) FROM personnel.identity_documents;

-- 3. Each side read back as the other side's shape; the down migration
-- compares the same way.
DO $$
DECLARE
    diff BIGINT;
BEGIN
    SELECT count(*) INTO diff FROM (
        (SELECT p.employee_id, p.employment_ended_on, p.hold_until, p.hold_reason, p.created_at, p.updated_at, p.updated_by_user_id,
                (SELECT b.digest FROM vault.blind_indexes b WHERE b.purpose = 'person.personal_code' AND b.employee_id = p.employee_id),
                k.sealed_key, k.key_id, k.created_at
         FROM vault.people p LEFT JOIN vault.person_keys k USING (employee_id)
         EXCEPT
         SELECT s.employee_id, s.employment_ended_on, s.hold_until, s.hold_reason, s.created_at, s.updated_at, s.updated_by_user_id,
                s.personal_index, k.sealed_key, k.key_id, k.created_at
         FROM personnel.subjects s LEFT JOIN personnel.subject_keys k USING (employee_id))
        UNION ALL
        (SELECT s.employee_id, s.employment_ended_on, s.hold_until, s.hold_reason, s.created_at, s.updated_at, s.updated_by_user_id,
                s.personal_index, k.sealed_key, k.key_id, k.created_at
         FROM personnel.subjects s LEFT JOIN personnel.subject_keys k USING (employee_id)
         EXCEPT
         SELECT p.employee_id, p.employment_ended_on, p.hold_until, p.hold_reason, p.created_at, p.updated_at, p.updated_by_user_id,
                (SELECT b.digest FROM vault.blind_indexes b WHERE b.purpose = 'person.personal_code' AND b.employee_id = p.employee_id),
                k.sealed_key, k.key_id, k.created_at
         FROM vault.people p LEFT JOIN vault.person_keys k USING (employee_id))) x;
    IF diff > 0 THEN
        RAISE EXCEPTION 'A16-3 move: % people differ from personnel.subjects and subject_keys', diff;
    END IF;

    SELECT count(*) INTO diff FROM (
        (SELECT d.id, d.person_id, substr(d.type, 10), i.issuing_state, d.valid_from, d.valid_until, i.on_employee_record,
                i.fields_sealed, b.digest, i.superseded_at, d.created_at, d.created_by_user_id, d.updated_at, d.updated_by_user_id,
                d.deleted_at, d.deleted_by_user_id, b.live = (d.deleted_at IS NULL)
         FROM vault.documents d JOIN vault.identity_details i ON i.document_id = d.id
         LEFT JOIN vault.blind_indexes b ON b.document_id = d.id
         WHERE d.person_id IS NOT NULL
         EXCEPT
         SELECT id, employee_id, kind, issuing_state, issued_on, expires_on, on_employee_record, sealed, number_index, superseded_at,
                created_at, created_by_user_id, updated_at, updated_by_user_id, deleted_at, deleted_by_user_id, true
         FROM personnel.identity_documents)
        UNION ALL
        (SELECT id, employee_id, kind, issuing_state, issued_on, expires_on, on_employee_record, sealed, number_index, superseded_at,
                created_at, created_by_user_id, updated_at, updated_by_user_id, deleted_at, deleted_by_user_id, true
         FROM personnel.identity_documents
         EXCEPT
         SELECT d.id, d.person_id, substr(d.type, 10), i.issuing_state, d.valid_from, d.valid_until, i.on_employee_record,
                i.fields_sealed, b.digest, i.superseded_at, d.created_at, d.created_by_user_id, d.updated_at, d.updated_by_user_id,
                d.deleted_at, d.deleted_by_user_id, b.live = (d.deleted_at IS NULL)
         FROM vault.documents d JOIN vault.identity_details i ON i.document_id = d.id
         LEFT JOIN vault.blind_indexes b ON b.document_id = d.id
         WHERE d.person_id IS NOT NULL)) x;
    IF diff > 0 THEN
        RAISE EXCEPTION 'A16-3 move: % documents differ from personnel.identity_documents', diff;
    END IF;

    SELECT count(*) INTO diff FROM (
        (SELECT f.id, v.document_id, f.role, f.object_key, decode(f.sha256, 'hex'), f.size_bytes, f.created_at, f.created_by_user_id
         FROM vault.files f JOIN vault.versions v ON v.id = f.version_id JOIN vault.documents d ON d.id = v.document_id
         WHERE d.person_id IS NOT NULL
         EXCEPT
         SELECT id, document_id, side, object_key, sha256, bytes, created_at, created_by_user_id FROM personnel.document_copies)
        UNION ALL
        (SELECT id, document_id, side, object_key, sha256, bytes, created_at, created_by_user_id FROM personnel.document_copies
         EXCEPT
         SELECT f.id, v.document_id, f.role, f.object_key, decode(f.sha256, 'hex'), f.size_bytes, f.created_at, f.created_by_user_id
         FROM vault.files f JOIN vault.versions v ON v.id = f.version_id JOIN vault.documents d ON d.id = v.document_id
         WHERE d.person_id IS NOT NULL)) x;
    IF diff > 0 THEN
        RAISE EXCEPTION 'A16-3 move: % copies differ from personnel.document_copies', diff;
    END IF;

    -- One version, one skipped text and one locked employee link per document.
    IF EXISTS (SELECT 1 FROM vault.documents d WHERE d.person_id IS NOT NULL AND (
            (SELECT count(*) FROM vault.versions v WHERE v.document_id = d.id) <> 1
            OR NOT EXISTS (SELECT 1 FROM vault.version_text t WHERE t.version_id = d.id AND t.state = 'skipped')
            OR NOT EXISTS (SELECT 1 FROM vault.links l WHERE l.document_id = d.id AND l.locked
                AND l.subject_kind = 'employee' AND l.employee_id = d.person_id))) THEN
        RAISE EXCEPTION 'A16-3 move: an identity document lacks its version, text state or link';
    END IF;
END;
$$;

-- 4.
ALTER TABLE personnel.scans
    DROP CONSTRAINT scans_document_id_fkey,
    ADD CONSTRAINT scans_document_id_fkey FOREIGN KEY (document_id) REFERENCES vault.documents (id) ON DELETE CASCADE;

DELETE FROM personnel.document_copies;
DELETE FROM personnel.identity_documents;
DELETE FROM personnel.subject_keys;
DELETE FROM personnel.subjects;

-- 5.
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'ppe_app') THEN
        REVOKE INSERT, UPDATE, DELETE ON personnel.subjects, personnel.subject_keys, personnel.identity_documents,
            personnel.document_copies FROM ppe_app;
        REVOKE EXECUTE ON FUNCTION personnel.rewrap_subject_key(UUID, BYTEA, SMALLINT, BYTEA) FROM ppe_app;
    END IF;
END;
$$;
