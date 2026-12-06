-- requires comes back, each row's from its labels as the code before A11-5a
-- wrote it (vault.LegacyKeys: sorted, once each), with its index, labels_of,
-- the trigger that labels a row written with requires alone, and 0065's
-- move_signed_copies, which writes requires. The CHECK stays labels-only, as
-- 0075 left it. 0075's sweeps are not undone: A11-5a's code knows no old key.
ALTER TABLE vault.documents ADD COLUMN requires TEXT[] NOT NULL DEFAULT '{}';
ALTER TABLE vault.links ADD COLUMN requires TEXT[] NOT NULL DEFAULT '{}';
UPDATE vault.documents SET requires = (
  SELECT coalesce(array_agg(DISTINCT k ORDER BY k), '{}')
  FROM (SELECT CASE l
    WHEN 'vault' THEN 'vault.read'
    WHEN 'employment' THEN 'vault.employment.read'
    WHEN 'asset.sim' THEN 'sim_cards.read'
    WHEN 'asset.equipment' THEN 'equipment.read' END AS k
    FROM unnest(labels) AS l) x
  WHERE k IS NOT NULL
);
UPDATE vault.links SET requires = (
  SELECT coalesce(array_agg(DISTINCT k ORDER BY k), '{}')
  FROM (SELECT CASE l
    WHEN 'vault' THEN 'vault.read'
    WHEN 'employment' THEN 'vault.employment.read'
    WHEN 'asset.sim' THEN 'sim_cards.read'
    WHEN 'asset.equipment' THEN 'equipment.read' END AS k
    FROM unnest(labels) AS l) x
  WHERE k IS NOT NULL
);
CREATE INDEX vault_documents_requires_idx ON vault.documents USING GIN (requires);

CREATE FUNCTION vault.labels_of(keys TEXT[]) RETURNS TEXT[] LANGUAGE sql IMMUTABLE AS $$
    SELECT coalesce(array_agg(DISTINCT CASE k
        WHEN 'vault.read' THEN 'vault'
        WHEN 'vault.employment.read' THEN 'employment'
        WHEN 'sim_cards.read' THEN 'asset.sim'
        WHEN 'equipment.read' THEN 'asset.equipment'
        ELSE k END ORDER BY CASE k
        WHEN 'vault.read' THEN 'vault'
        WHEN 'vault.employment.read' THEN 'employment'
        WHEN 'sim_cards.read' THEN 'asset.sim'
        WHEN 'equipment.read' THEN 'asset.equipment'
        ELSE k END), '{}')
    FROM unnest(keys) AS k
$$;

CREATE FUNCTION vault.labels_from_requires() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        IF NEW.labels = '{}' THEN
            NEW.labels := vault.labels_of(NEW.requires);
        END IF;
    ELSIF NEW.requires IS DISTINCT FROM OLD.requires AND NEW.labels IS NOT DISTINCT FROM OLD.labels THEN
        NEW.labels := vault.labels_of(NEW.requires);
    END IF;
    RETURN NEW;
END
$$;
CREATE TRIGGER vault_documents_labels BEFORE INSERT OR UPDATE ON vault.documents
    FOR EACH ROW EXECUTE FUNCTION vault.labels_from_requires();
CREATE TRIGGER vault_links_labels BEFORE INSERT OR UPDATE ON vault.links
    FOR EACH ROW EXECUTE FUNCTION vault.labels_from_requires();

CREATE OR REPLACE FUNCTION vault.move_signed_copies() RETURNS BIGINT
LANGUAGE plpgsql AS $$
DECLARE
    moved BIGINT;
BEGIN
    -- The assignments' documents, where they have none yet. Created as the
    -- first copy was; the title is the inventory number and the given date,
    -- as Company Assets names a new one (cmd/api/wire_vault.go).
    INSERT INTO vault.documents (id, type, type_words, title, document_date, origin, source_kind, source_id, requires,
        created_at, created_by_user_id, updated_at, updated_by_user_id)
    SELECT gen_random_uuid(), 'asset.signed_form',
        'signed form assignment pasirašyta forma perdavimo aktas подписанная форма акт передачи',
        a.inventory_no || ' · ' || o.given_date::text, o.given_date, 'uploaded', 'asset_signed_form', o.id,
        CASE WHEN a.kind = 'SIM' THEN ARRAY['sim_cards.read', 'vault.read'] ELSE ARRAY['equipment.read', 'vault.read'] END,
        first.uploaded_at, first.uploaded_by_user_id, first.uploaded_at, first.uploaded_by_user_id
    FROM asset_assignments o
    JOIN assets a ON a.id = o.asset_id
    CROSS JOIN LATERAL (
        SELECT c.uploaded_at, c.uploaded_by_user_id FROM asset_signed_copies c
        WHERE c.assignment_id = o.id ORDER BY c.uploaded_at, c.id LIMIT 1
    ) first
    WHERE NOT EXISTS (SELECT 1 FROM vault.documents d WHERE d.source_kind = 'asset_signed_form' AND d.source_id = o.id);

    -- Their links, the asset's and the employee's, each locked; labels as the
    -- vault's Subjects port names them (the upkeep refreshes them).
    INSERT INTO vault.links (document_id, subject_kind, subject_id, employee_id, label, requires, locked, created_at, created_by_user_id)
    SELECT d.id, 'asset', a.id, NULL,
        a.inventory_no || coalesce(' ' || nullif(a.name, ''), ' ' || nullif(a.phone_no, ''), ''),
        CASE WHEN a.kind = 'SIM' THEN ARRAY['sim_cards.read'] ELSE ARRAY['equipment.read'] END,
        true, d.created_at, d.created_by_user_id
    FROM vault.documents d
    JOIN asset_assignments o ON o.id = d.source_id
    JOIN assets a ON a.id = o.asset_id
    WHERE d.source_kind = 'asset_signed_form'
    ON CONFLICT DO NOTHING;
    INSERT INTO vault.links (document_id, subject_kind, subject_id, employee_id, label, requires, locked, created_at, created_by_user_id)
    SELECT d.id, 'employee', e.id, e.id, e.first_name || ' ' || e.last_name, '{}', true, d.created_at, d.created_by_user_id
    FROM vault.documents d
    JOIN asset_assignments o ON o.id = d.source_id
    JOIN employees e ON e.id = o.employee_id
    WHERE d.source_kind = 'asset_signed_form'
    ON CONFLICT DO NOTHING;

    -- The copies not moved yet, numbered after the document's newest version.
    CREATE TEMPORARY TABLE moving ON COMMIT DROP AS
    SELECT c.*, d.id AS document_id,
        coalesce((SELECT max(v.number) FROM vault.versions v WHERE v.document_id = d.id), 0)
            + row_number() OVER (PARTITION BY d.id ORDER BY c.uploaded_at, c.id) AS number
    FROM asset_signed_copies c
    JOIN vault.documents d ON d.source_kind = 'asset_signed_form' AND d.source_id = c.assignment_id
    WHERE NOT EXISTS (SELECT 1 FROM vault.versions v WHERE v.id = c.id);

    INSERT INTO vault.versions (id, document_id, number, origin, document_hash, created_at, created_by_user_id)
    SELECT id, document_id, number, CASE WHEN number = 1 THEN 'original' ELSE 'added' END, sha256, uploaded_at, uploaded_by_user_id
    FROM moving;
    INSERT INTO vault.files (id, version_id, role, object_key, file_name, content_type, size_bytes, sha256, created_at, created_by_user_id)
    SELECT id, id, 'main', object_key, file_name, content_type, size_bytes, sha256, uploaded_at, uploaded_by_user_id
    FROM moving;
    INSERT INTO vault.version_text (version_id, state) SELECT id, 'pending' FROM moving;
    -- Their reading, as insertVersion writes it (document.KindReadText).
    INSERT INTO outbox.jobs (id, kind, key, payload, state, run_after, created_at)
    SELECT gen_random_uuid(), 'vault.extract_text', id::text, jsonb_build_object('version', id), 'pending', now(), now()
    FROM moving
    ON CONFLICT (kind, key) WHERE state IN ('pending', 'running') DO NOTHING;

    UPDATE vault.documents d SET updated_at = m.uploaded_at, updated_by_user_id = m.uploaded_by_user_id
    FROM (SELECT DISTINCT ON (document_id) document_id, uploaded_at, uploaded_by_user_id FROM moving
          ORDER BY document_id, uploaded_at DESC, id DESC) m
    WHERE d.id = m.document_id AND d.updated_at < m.uploaded_at;
    PERFORM vault.refresh_search(document_id) FROM (SELECT DISTINCT document_id FROM moving) m;

    SELECT count(*) INTO moved FROM moving;
    DROP TABLE moving;
    IF moved > 0 THEN
        PERFORM pg_notify('outbox', 'vault.extract_text');
    END IF;
    RETURN moved;
END;
$$;
