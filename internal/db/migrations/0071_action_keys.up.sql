-- A11-1 (foundation step P4): the permission keys take the action grammar
-- <module>.<resource>.<verb> (internal/domain/role, legacy.go). For one
-- release every role holds each new key beside its old one, and nothing is
-- deleted: an API built before the rename, still serving while this runs or
-- brought back by a rollback, reads its own keys, and the new one reads either
-- (role.Known). Every role keeps exactly what it allowed. A later migration
-- (A11-5) deletes the old keys. vault.employment.read kept its name.
INSERT INTO role_permissions (role_id, permission)
SELECT p.role_id, m.new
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
) AS m(old, new) ON p.permission = m.old
ON CONFLICT DO NOTHING;
