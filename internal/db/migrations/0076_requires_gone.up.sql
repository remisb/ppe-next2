-- A11-5b (foundation step P4's end): the vault's requires goes. A11-5a
-- (0075) stopped the code reading and writing it; the API serving while this
-- runs is A11-5a's, so nothing reads it during the deploy either.
--
-- 1. 0075's sweeps again, idempotent: a role's keys from before A11-1 and old
--    keys in a tile's audience, which the A11-4 API could still write while
--    A11-5a deployed.
-- 2. The labels-only CHECK, put back explicitly: dropping requires drops a
--    CHECK that names it, so a database whose strict CHECK was restored
--    (0075 down) would otherwise keep none.
-- 3. The trigger that labelled a row written with requires alone, before the
--    column: Postgres does not track a plpgsql body's columns.
-- 4. vault.move_signed_copies (0065, -vault-backfill -commit) writes labels,
--    as the vault's code does (labelsOf: sorted), instead of requires.
-- 5. The columns (their index goes with them) and vault.labels_of.
--
-- No audit event: nothing anyone sees changes.
DELETE FROM role_permissions WHERE permission IN (
  'users.read',
  'users.manage',
  'roles.manage',
  'data.export',
  'employee_profiles.read',
  'employee_profiles.manage',
  'employee_sizes.read',
  'employee_sizes.manage',
  'employees.delete',
  'employees.merge',
  'catalogue.manage',
  'item_prices.manage',
  'item_sets.read',
  'item_sets.manage',
  'orders.delete',
  'assets.manage',
  'sim_cards.read',
  'sim_cards.manage',
  'equipment.read',
  'personnel.documents.read',
  'personnel.documents.manage',
  'personnel.portraits.colorize',
  'vault.read',
  'vault.manage',
  'vault.employment.manage',
  'settings.manage',
  'mail_templates.manage',
  'document_templates.manage',
  'suppliers.manage',
  'companies.manage',
  'backups.read',
  'audit.read',
  'audit.export',
  'security.read',
  'system.read',
  'usage.read',
  'ai_usage.read',
  'apps.manage',
  'apps.preview',
  'dashboard.overview',
  'dashboard.manager',
  'dashboard.employee'
);

WITH m(old, new) AS (VALUES
  ('users.read', 'identity.user.read'),
  ('users.manage', 'identity.user.write'),
  ('roles.manage', 'access.role.write'),
  ('data.export', 'workwear.data.export'),
  ('employee_profiles.read', 'employee.profile.read'),
  ('employee_profiles.manage', 'employee.profile.write'),
  ('employee_sizes.read', 'employee.size.read'),
  ('employee_sizes.manage', 'employee.size.write'),
  ('employees.delete', 'employee.employee.delete'),
  ('employees.merge', 'employee.employee.merge'),
  ('catalogue.manage', 'catalogue.item.write'),
  ('item_prices.manage', 'catalogue.item_price.write'),
  ('item_sets.read', 'catalogue.item_set.read'),
  ('item_sets.manage', 'catalogue.item_set.write'),
  ('orders.delete', 'order.order.delete'),
  ('assets.manage', 'asset.equipment.write'),
  ('sim_cards.read', 'asset.sim.read'),
  ('sim_cards.manage', 'asset.sim.write'),
  ('equipment.read', 'asset.equipment.read'),
  ('personnel.documents.read', 'personnel.document.read'),
  ('personnel.documents.manage', 'personnel.document.write'),
  ('personnel.portraits.colorize', 'personnel.portrait.colorize'),
  ('vault.read', 'vault.document.read'),
  ('vault.manage', 'vault.document.write'),
  ('vault.employment.manage', 'vault.employment.write'),
  ('settings.manage', 'settings.setting.write'),
  ('mail_templates.manage', 'template.email.write'),
  ('document_templates.manage', 'vault.template.write'),
  ('suppliers.manage', 'catalogue.supplier.write'),
  ('companies.manage', 'workwear.company.write'),
  ('backups.read', 'workwear.backup.read'),
  ('audit.read', 'audit.event.read'),
  ('audit.export', 'audit.event.export'),
  ('security.read', 'workwear.security_log.read'),
  ('system.read', 'ops.system.read'),
  ('usage.read', 'workwear.usage.read'),
  ('ai_usage.read', 'workwear.ai_usage.read'),
  ('apps.manage', 'launcher.app.admin'),
  ('apps.preview', 'launcher.app.preview'),
  ('dashboard.overview', 'dashboard.overview.read'),
  ('dashboard.manager', 'dashboard.manager.read'),
  ('dashboard.employee', 'dashboard.employee.read')
)
UPDATE launcher.apps a
SET any_of = (
  SELECT array_agg(k.key ORDER BY k.first)
  FROM (
    SELECT COALESCE(m.new, e.key) AS key, min(e.ord) AS first
    FROM unnest(a.any_of) WITH ORDINALITY AS e(key, ord)
    LEFT JOIN m ON m.old = e.key
    GROUP BY 1
  ) k
)
WHERE a.any_of && ARRAY(SELECT old FROM m);

ALTER TABLE vault.documents DROP CONSTRAINT IF EXISTS documents_labelled;
ALTER TABLE vault.documents ADD CONSTRAINT documents_labelled CHECK (cardinality(labels) > 0);

DROP TRIGGER vault_links_labels ON vault.links;
DROP TRIGGER vault_documents_labels ON vault.documents;
DROP FUNCTION vault.labels_from_requires();

CREATE OR REPLACE FUNCTION vault.move_signed_copies() RETURNS BIGINT
LANGUAGE plpgsql AS $$
DECLARE
    moved BIGINT;
BEGIN
    -- The assignments' documents, where they have none yet. Created as the
    -- first copy was; the title is the inventory number and the given date,
    -- as Company Assets names a new one (cmd/api/wire_vault.go).
    INSERT INTO vault.documents (id, type, type_words, title, document_date, origin, source_kind, source_id, labels,
        created_at, created_by_user_id, updated_at, updated_by_user_id)
    SELECT gen_random_uuid(), 'asset.signed_form',
        'signed form assignment pasirašyta forma perdavimo aktas подписанная форма акт передачи',
        a.inventory_no || ' · ' || o.given_date::text, o.given_date, 'uploaded', 'asset_signed_form', o.id,
        CASE WHEN a.kind = 'SIM' THEN ARRAY['asset.sim', 'vault'] ELSE ARRAY['asset.equipment', 'vault'] END,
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
    INSERT INTO vault.links (document_id, subject_kind, subject_id, employee_id, label, labels, locked, created_at, created_by_user_id)
    SELECT d.id, 'asset', a.id, NULL,
        a.inventory_no || coalesce(' ' || nullif(a.name, ''), ' ' || nullif(a.phone_no, ''), ''),
        CASE WHEN a.kind = 'SIM' THEN ARRAY['asset.sim'] ELSE ARRAY['asset.equipment'] END,
        true, d.created_at, d.created_by_user_id
    FROM vault.documents d
    JOIN asset_assignments o ON o.id = d.source_id
    JOIN assets a ON a.id = o.asset_id
    WHERE d.source_kind = 'asset_signed_form'
    ON CONFLICT DO NOTHING;
    INSERT INTO vault.links (document_id, subject_kind, subject_id, employee_id, label, labels, locked, created_at, created_by_user_id)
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

ALTER TABLE vault.documents DROP COLUMN requires;
ALTER TABLE vault.links DROP COLUMN requires;
DROP FUNCTION vault.labels_of(TEXT[]);
