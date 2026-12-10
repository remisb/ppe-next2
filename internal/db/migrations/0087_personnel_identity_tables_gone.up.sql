-- A16-6 (ADR 0010): Personnel files' old identity tables go. 0086 moved their
-- rows into the Document Vault's identity tables and emptied them; since then
-- they were only read, kept for 0086's down. Two releases on, nothing reads
-- them, nor personnel.rewrap_subject_key, which rewrapped their keys.
--
-- Nothing is dropped while any of them holds a row: that would be an identity
-- document or a person's key that is not in the vault, and the migration (and
-- with it the deploy) fails instead.
--
-- Schema personnel stays: the kept scans (personnel.scans) live there, and
-- point at vault.documents since 0086.
--
-- The down recreates them empty, as they were at 0086, so 0086's down can
-- refill them.

SET LOCAL lock_timeout = '10s';

DO $$
BEGIN
    IF EXISTS (SELECT FROM personnel.subjects) OR EXISTS (SELECT FROM personnel.subject_keys)
        OR EXISTS (SELECT FROM personnel.identity_documents) OR EXISTS (SELECT FROM personnel.document_copies) THEN
        RAISE EXCEPTION 'personnel identity tables are not empty: they hold identity documents or keys not in the vault (ADR 0010)';
    END IF;
END;
$$;

DROP FUNCTION personnel.rewrap_subject_key(UUID, BYTEA, SMALLINT, BYTEA);
DROP TABLE personnel.document_copies, personnel.identity_documents, personnel.subject_keys, personnel.subjects;
