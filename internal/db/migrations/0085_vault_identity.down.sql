-- 0085's identity schema goes; the checks and vault.shred_document are put
-- back as 0062 and 0066 left them. Refused while any person is still here:
-- 0086's down moves them back into personnel.* first.
DO $$
BEGIN
    IF EXISTS (SELECT FROM vault.people) THEN
        RAISE EXCEPTION 'vault.people has rows: run 0086''s down first';
    END IF;
END;
$$;

DROP FUNCTION vault.rewrap_person_key(UUID, BYTEA, SMALLINT, BYTEA);
DROP FUNCTION vault.shred_person(UUID, DATE);

CREATE OR REPLACE FUNCTION vault.shred_document(doc UUID, at TIMESTAMPTZ, day DATE) RETURNS SETOF TEXT
LANGUAGE plpgsql SECURITY DEFINER SET search_path = vault, public, pg_temp AS $$
DECLARE
    keys TEXT[];
BEGIN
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

DROP INDEX vault.vault_files_side_idx;
ALTER TABLE vault.files
    DROP CONSTRAINT vault_files_side,
    DROP CONSTRAINT files_role_check,
    ADD CONSTRAINT files_role_check CHECK (role IN ('main', 'source'));

DROP TABLE vault.blind_indexes;
DROP TABLE vault.identity_details;

ALTER TABLE vault.documents
    DROP CONSTRAINT vault_documents_sealed_title,
    DROP CONSTRAINT vault_documents_person,
    DROP CONSTRAINT vault_documents_person_type,
    DROP COLUMN person_id,
    ADD CONSTRAINT vault_documents_sealed_title CHECK (
        NOT sealed OR (title = '' AND (title_sealed IS NOT NULL OR shredded_at IS NOT NULL)));

DROP TABLE vault.person_keys;
DROP TABLE vault.people;
