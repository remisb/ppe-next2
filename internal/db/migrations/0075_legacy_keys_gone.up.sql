-- A11-5a (foundation step P4's end): the permission keys from before A11-1
-- go. Every role has held each new key beside its old one since 0071, the
-- access token and Known read the new keys only from this release, and no
-- published app's channel opens a build from before A11-1. A role's history in
-- the audit log keeps the old keys for good (it is sealed, never rewritten).
--
-- 1. Each role's old keys are deleted: it keeps exactly its access, by the new
--    keys (vault.employment.read kept its name and is not in the list). The
--    API from before, still serving while this deploys, writes a role it
--    saves with its old keys again: they grant nothing (the code since knows
--    no old key), the deploy's check reruns this DELETE when it finds any, and
--    A11-5b's migration sweeps them again.
-- 2. An old key left in a tile's audience, which an API from before may still
--    write while this deploys, becomes its new key, as 0074 rewrote them:
--    from the row the UPDATE locks, in the audience's order, once each.
-- 3. A document need no longer carry requires (the vault's keys before
--    A11-2b): the code writes labels only. The trigger that labels a row an
--    API from before writes with requires alone stays, and so does the
--    column, until A11-5b drops both.
--
-- No audit event, as with 0071 and 0074: everyone keeps the same access.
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

ALTER TABLE vault.documents DROP CONSTRAINT documents_labelled;
ALTER TABLE vault.documents ADD CONSTRAINT documents_labelled CHECK (cardinality(labels) > 0);
