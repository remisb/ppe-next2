-- Rewrapping a key (api -rewrap): seal a data key again under the current
-- master key, the second half of changing API_PERSONNEL_KEY or API_VAULT_KEY
-- (docs/backups.md "Changing a sealing key"). ppe_app may not UPDATE these
-- tables (grants.sql: re-sealing is the owner's), so each function runs as
-- the owner and changes one thing: the sealed key and its key id, only while
-- the row still holds old_sealed (a key changed meanwhile is kept) and to
-- another key id (a rewrap moves a key to the current id, never in place).
-- It reports whether it wrote.
CREATE FUNCTION personnel.rewrap_subject_key(employee UUID, new_sealed BYTEA, new_key SMALLINT, old_sealed BYTEA)
RETURNS BOOLEAN LANGUAGE plpgsql SECURITY DEFINER SET search_path = personnel, public, pg_temp AS $$
BEGIN
    UPDATE personnel.subject_keys SET sealed_key = new_sealed, key_id = new_key
        WHERE employee_id = employee AND sealed_key = old_sealed AND key_id <> new_key;
    RETURN FOUND;
END;
$$;

CREATE FUNCTION personnel.rewrap_scan_key(scan UUID, new_sealed BYTEA, new_key SMALLINT, old_sealed BYTEA)
RETURNS BOOLEAN LANGUAGE plpgsql SECURITY DEFINER SET search_path = personnel, public, pg_temp AS $$
BEGIN
    UPDATE personnel.scans SET sealed_key = new_sealed, key_id = new_key
        WHERE id = scan AND sealed_key = old_sealed AND key_id <> new_key;
    RETURN FOUND;
END;
$$;

CREATE FUNCTION vault.rewrap_document_key(doc UUID, new_sealed BYTEA, new_key SMALLINT, old_sealed BYTEA)
RETURNS BOOLEAN LANGUAGE plpgsql SECURITY DEFINER SET search_path = vault, public, pg_temp AS $$
BEGIN
    UPDATE vault.document_keys SET sealed_key = new_sealed, key_id = new_key
        WHERE document_id = doc AND sealed_key = old_sealed AND key_id <> new_key;
    RETURN FOUND;
END;
$$;
