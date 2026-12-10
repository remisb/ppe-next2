-- A16-2 (ADR 0010): the Document Vault's identity schema, empty. Personnel
-- files' passports, ID cards and residence permits move here in A16-3 (0086)
-- with their per-person keys and blind indexes; until then nothing writes
-- these tables and nothing reads them, and the vault's code leaves out the
-- identity types (their label, personnel, is registered only in A16-4).
--
-- The checks copy personnel.*'s exactly (0080's, as they stand), so every row
-- there can move: a hold reason of at most 500 characters, 32-byte digests,
-- sealed fields of 29..8000 bytes, a one-to-three-letter issuing state.
--
-- 1. vault.people: a person with identity documents (personnel.subjects):
--    their employment's end day as Personnel files records it and the Legal
--    Hold on all their documents.
-- 2. vault.person_keys: the person's data key, sealed under API_PERSONNEL_KEY
--    (personnel.subject_keys); it seals their documents' fields and copies.
-- 3. vault.documents.person_id: an identity document is sealed per person,
--    never per document (no vault.document_keys row), has no number, no title,
--    no Legal Hold or retain_until of its own, an expiry, and the label
--    personnel alone.
-- 4. vault.identity_details: what an identity document holds besides the
--    vault's columns, its fields sealed (personnel.identity_documents).
-- 5. vault.blind_indexes: HMACs under API_PERSONNEL_INDEX_KEY, a document's
--    number (its issuing state is in the message) and a person's personal
--    code. A number is taken while its document is not removed (live), as
--    personnel's number_index is; a personal code while its person exists.
-- 6. vault.files: a copy is a version's file in the role of its side
--    (page, front, back, portrait), one of each, a sealed JPEG.
-- 7. vault.shred_document refuses an identity document; vault.shred_person
--    hard-deletes a person's documents, data key and indexes, as Personnel
--    files' shredding does, and vault.rewrap_person_key re-seals a person's
--    key, both as the owner.

-- 1.
CREATE TABLE vault.people (
    employee_id         UUID PRIMARY KEY REFERENCES employees (id),
    employment_ended_on DATE,
    hold_until          DATE,
    hold_reason         TEXT CONSTRAINT vault_people_hold_reason_check CHECK (length(hold_reason) <= 500),
    created_at          TIMESTAMPTZ NOT NULL,
    updated_at          TIMESTAMPTZ NOT NULL,
    updated_by_user_id  UUID NOT NULL REFERENCES users (id),
    CONSTRAINT vault_people_hold_pair CHECK ((hold_until IS NULL) = (hold_reason IS NULL))
);

-- 2.
CREATE TABLE vault.person_keys (
    employee_id UUID PRIMARY KEY REFERENCES vault.people (employee_id),
    sealed_key  BYTEA NOT NULL CONSTRAINT vault_person_keys_sealed_key_check CHECK (octet_length(sealed_key) BETWEEN 29 AND 100),
    key_id      SMALLINT NOT NULL CONSTRAINT vault_person_keys_key_id_check CHECK (key_id >= 1),
    created_at  TIMESTAMPTZ NOT NULL
);

-- 3.
ALTER TABLE vault.documents
    ADD COLUMN person_id UUID REFERENCES vault.people (employee_id),
    ADD CONSTRAINT vault_documents_person_type CHECK ((person_id IS NOT NULL) = (type LIKE 'identity.%')),
    ADD CONSTRAINT vault_documents_person CHECK (person_id IS NULL OR (
        sealed AND origin = 'uploaded' AND number IS NULL AND title = '' AND title_sealed IS NULL
        AND valid_until IS NOT NULL AND retain_until IS NULL AND hold_until IS NULL AND shredded_at IS NULL
        AND source_kind IS NULL AND parent_id IS NULL AND template_id IS NULL AND labels = '{personnel}')),
    DROP CONSTRAINT vault_documents_sealed_title,
    ADD CONSTRAINT vault_documents_sealed_title CHECK (
        NOT sealed OR (title = '' AND (title_sealed IS NOT NULL OR shredded_at IS NOT NULL OR person_id IS NOT NULL)));

CREATE INDEX vault_documents_person_idx ON vault.documents (person_id, created_at) WHERE person_id IS NOT NULL;

-- 4.
CREATE TABLE vault.identity_details (
    document_id        UUID PRIMARY KEY REFERENCES vault.documents (id),
    issuing_state      TEXT NOT NULL CONSTRAINT vault_identity_details_issuing_state_check CHECK (issuing_state ~ '^[A-Z]{1,3}$'),
    on_employee_record BOOLEAN NOT NULL DEFAULT false,
    fields_sealed      BYTEA NOT NULL CONSTRAINT vault_identity_details_fields_sealed_check CHECK (octet_length(fields_sealed) BETWEEN 29 AND 8000),
    superseded_at      TIMESTAMPTZ
);

-- 5.
CREATE TABLE vault.blind_indexes (
    purpose     TEXT NOT NULL CONSTRAINT vault_blind_indexes_purpose_check CHECK (purpose IN ('identity.number', 'person.personal_code')),
    digest      BYTEA NOT NULL CONSTRAINT vault_blind_indexes_digest_check CHECK (octet_length(digest) = 32),
    employee_id UUID NOT NULL REFERENCES vault.people (employee_id),
    document_id UUID REFERENCES vault.documents (id),
    live        BOOLEAN NOT NULL DEFAULT true,
    created_at  TIMESTAMPTZ NOT NULL,
    CONSTRAINT vault_blind_indexes_document CHECK ((purpose = 'identity.number') = (document_id IS NOT NULL)),
    CONSTRAINT vault_blind_indexes_code_live CHECK (purpose = 'identity.number' OR live)
);

-- A number is one live document's (personnel's identity_documents_number_live_idx),
-- a personal code one person's (subjects_personal_index_key); a document has
-- one number and a person one personal code.
CREATE UNIQUE INDEX vault_blind_indexes_number_idx ON vault.blind_indexes (digest) WHERE purpose = 'identity.number' AND live;
CREATE UNIQUE INDEX vault_blind_indexes_personal_code_idx ON vault.blind_indexes (digest) WHERE purpose = 'person.personal_code';
CREATE UNIQUE INDEX vault_blind_indexes_document_idx ON vault.blind_indexes (document_id) WHERE document_id IS NOT NULL;
CREATE UNIQUE INDEX vault_blind_indexes_person_idx ON vault.blind_indexes (employee_id) WHERE purpose = 'person.personal_code';

-- 6.
ALTER TABLE vault.files
    DROP CONSTRAINT files_role_check,
    ADD CONSTRAINT files_role_check CHECK (role IN ('main', 'source', 'page', 'front', 'back', 'portrait')),
    ADD CONSTRAINT vault_files_side CHECK (role IN ('main', 'source') OR (sealed AND content_type = 'image/jpeg'));

CREATE UNIQUE INDEX vault_files_side_idx ON vault.files (version_id, role) WHERE role IN ('page', 'front', 'back', 'portrait');

-- 7.
CREATE OR REPLACE FUNCTION vault.shred_document(doc UUID, at TIMESTAMPTZ, day DATE) RETURNS SETOF TEXT
LANGUAGE plpgsql SECURITY DEFINER SET search_path = vault, public, pg_temp AS $$
DECLARE
    keys TEXT[];
BEGIN
    IF EXISTS (SELECT 1 FROM vault.documents d WHERE d.id = doc AND d.person_id IS NOT NULL) THEN
        RAISE EXCEPTION 'document % is an identity document: its person is shredded (vault.shred_person)', doc;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM vault.documents d WHERE d.id = doc AND d.shredded_at IS NULL
            AND (d.hold_until IS NULL OR d.hold_until < day)) THEN
        RAISE EXCEPTION 'document % is shredded already, or is held', doc;
    END IF;
    SELECT array_agg(f.object_key) INTO keys
        FROM vault.files f JOIN vault.versions v ON v.id = f.version_id WHERE v.document_id = doc;
    PERFORM set_config('ppe.vault_shred', 'on', true);
    DELETE FROM vault.document_keys WHERE document_id = doc;
    DELETE FROM vault.version_text t USING vault.versions v WHERE t.version_id = v.id AND v.document_id = doc;
    DELETE FROM vault.files f USING vault.versions v WHERE f.version_id = v.id AND v.document_id = doc;
    DELETE FROM vault.versions WHERE document_id = doc;
    DELETE FROM vault.links WHERE document_id = doc;
    UPDATE vault.documents SET title = '', title_sealed = NULL, search = ''::tsvector, shredded_at = at WHERE id = doc;
    PERFORM set_config('ppe.vault_shred', 'off', true);
    RETURN QUERY SELECT unnest(coalesce(keys, '{}'::TEXT[]));
END;
$$;

-- vault.shred_person deletes every row of person's: their documents (removed
-- ones too) with their versions, copies, links, details and number indexes,
-- the kept scans saved as them (personnel.scans), their personal code's
-- index, their data key and their row. It refuses while they are held on day
-- (a hold through day keeps them that day) and with no day, does nothing for
-- someone with no row, and returns the object keys of the copies and the
-- scans, for the API to delete from the store. No tombstone: Personnel files' shredding is a
-- hard delete (ADR 0007, ADR 0010 decision 3).
CREATE FUNCTION vault.shred_person(person UUID, day DATE) RETURNS SETOF TEXT
LANGUAGE plpgsql SECURITY DEFINER SET search_path = vault, public, pg_temp AS $$
DECLARE
    held DATE;
    docs UUID[];
    keys TEXT[];
    scans TEXT[];
BEGIN
    SELECT p.hold_until INTO held FROM vault.people p WHERE p.employee_id = person FOR UPDATE;
    IF NOT FOUND THEN
        RETURN;
    END IF;
    IF day IS NULL OR (held IS NOT NULL AND held >= day) THEN
        RAISE EXCEPTION 'person % is held, or no day was given', person;
    END IF;
    SELECT coalesce(array_agg(d.id), '{}') INTO docs FROM vault.documents d WHERE d.person_id = person;
    SELECT array_agg(f.object_key) INTO keys
        FROM vault.files f JOIN vault.versions v ON v.id = f.version_id WHERE v.document_id = ANY (docs);
    PERFORM set_config('ppe.vault_shred', 'on', true);
    WITH gone AS (DELETE FROM personnel.scans s WHERE s.document_id = ANY (docs) RETURNING s.object_key)
        SELECT array_agg(object_key) INTO scans FROM gone;
    DELETE FROM vault.version_text t USING vault.versions v WHERE t.version_id = v.id AND v.document_id = ANY (docs);
    DELETE FROM vault.files f USING vault.versions v WHERE f.version_id = v.id AND v.document_id = ANY (docs);
    DELETE FROM vault.versions WHERE document_id = ANY (docs);
    DELETE FROM vault.links WHERE document_id = ANY (docs);
    DELETE FROM vault.blind_indexes WHERE employee_id = person OR document_id = ANY (docs);
    DELETE FROM vault.identity_details WHERE document_id = ANY (docs);
    DELETE FROM vault.documents WHERE id = ANY (docs);
    DELETE FROM vault.person_keys WHERE employee_id = person;
    DELETE FROM vault.people WHERE employee_id = person;
    PERFORM set_config('ppe.vault_shred', 'off', true);
    RETURN QUERY SELECT unnest(coalesce(keys, '{}'::TEXT[]) || coalesce(scans, '{}'::TEXT[]));
END;
$$;

-- vault.rewrap_person_key replaces a person's sealed key when it is still
-- old_sealed under another master key (api -rewrap personnel, A16-3), as
-- vault.rewrap_document_key does for a document's.
CREATE FUNCTION vault.rewrap_person_key(person UUID, new_sealed BYTEA, new_key SMALLINT, old_sealed BYTEA) RETURNS BOOLEAN
LANGUAGE plpgsql SECURITY DEFINER SET search_path = vault, public, pg_temp AS $$
BEGIN
    UPDATE vault.person_keys SET sealed_key = new_sealed, key_id = new_key
        WHERE employee_id = person AND sealed_key = old_sealed AND key_id <> new_key;
    RETURN FOUND;
END;
$$;
