-- A11-4: App Launcher's tile audiences (launcher.apps.any_of) name the
-- permission keys of the action grammar (A11-1, migration 0071). Until now they
-- kept the keys before A11-1, so that an API built before the rename read
-- them; the code no longer writes those keys into an audience, but an
-- Administration tab or an API from before may until the deploy is done, so the
-- registry still reads them and A11-5 rewrites any written in the meantime.
-- Each old key becomes its new one, in the same 42 pairs as 0071: a tile keeps
-- its audience's order, one holding both keys of a permission keeps one, and a
-- key not in the list stays as it is. Only the rows holding an old key are
-- written.
--
-- No audit event, as with 0071: everyone sees the same tiles, only the keys'
-- spelling changes. updated_at and updated_by_user_id stay as they are, so a
-- default tile no administrator changed is still the code's (EnsureDefaults,
-- which then finds it equal to its entry and records nothing).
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
-- Computed from the row the UPDATE locks, so an audience saved while this runs
-- (the API from before still serves) is rewritten as saved, not overwritten.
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
