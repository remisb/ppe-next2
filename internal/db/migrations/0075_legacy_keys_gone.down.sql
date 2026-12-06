-- Each role holds its old keys beside the new ones again (0071's up), and
-- every document's and link's requires is its labels again, as the code
-- before A11-5a wrote it (vault.LegacyKeys: sorted, once each), so the strict
-- CHECK holds again. The labels trigger is off meanwhile: it would
-- rewrite the labels from the requires being filled in. Audiences stay by the
-- new keys, which the code before reads too.
INSERT INTO role_permissions (role_id, permission)
SELECT p.role_id, m.old
FROM role_permissions p
JOIN (VALUES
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
) AS m(old, new) ON p.permission = m.new
ON CONFLICT DO NOTHING;

ALTER TABLE vault.documents DISABLE TRIGGER vault_documents_labels;
ALTER TABLE vault.links DISABLE TRIGGER vault_links_labels;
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
ALTER TABLE vault.links ENABLE TRIGGER vault_links_labels;
ALTER TABLE vault.documents ENABLE TRIGGER vault_documents_labels;

ALTER TABLE vault.documents DROP CONSTRAINT documents_labelled;
ALTER TABLE vault.documents ADD CONSTRAINT documents_labelled
    CHECK (cardinality(labels) > 0 AND cardinality(requires) > 0);
