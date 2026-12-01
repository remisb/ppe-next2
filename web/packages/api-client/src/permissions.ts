/**
 * The permission catalogue, in the order Roles & permissions lists it. It
 * mirrors Catalogue() in internal/domain/role/permission.go; a Go test there
 * reads this file and fails when the two differ. Keys are actions,
 * <module>.<resource>.<verb>, since A11-1 (foundation step P4).
 */
export const PERMISSIONS = [
  'identity.user.read',
  'identity.user.write',
  'access.role.write',
  'settings.setting.write',
  'template.email.write',
  'vault.template.write',
  'catalogue.supplier.write',
  'workwear.company.write',
  'workwear.backup.read',
  'audit.event.read',
  'audit.event.export',
  'workwear.security_log.read',
  'ops.system.read',
  'workwear.usage.read',
  'workwear.ai_usage.read',
  'launcher.app.admin',
  'launcher.app.preview',
  'workwear.data.export',
  'employee.profile.read',
  'employee.profile.write',
  'employee.size.read',
  'employee.size.write',
  'employee.employee.delete',
  'employee.employee.merge',
  'catalogue.item.write',
  'catalogue.item_price.write',
  'catalogue.item_set.read',
  'catalogue.item_set.write',
  'order.order.delete',
  'asset.equipment.write',
  'asset.sim.read',
  'asset.sim.write',
  'asset.equipment.read',
  'personnel.document.read',
  'personnel.document.write',
  'personnel.portrait.colorize',
  'vault.document.read',
  'vault.document.write',
  'vault.employment.read',
  'vault.employment.write',
  'dashboard.overview.read',
  'dashboard.manager.read',
  'dashboard.employee.read',
] as const

/** One thing a role may allow; a route requires one. */
export type Permission = (typeof PERMISSIONS)[number]

export function isPermission(key: unknown): key is Permission {
  return typeof key === 'string' && (PERMISSIONS as readonly string[]).includes(key)
}

/**
 * Each permission's key before A11-1, mapped to its key now (legacy.go in
 * internal/domain/role; the Go test checks the two agree). The API still
 * stores and sends the old keys in places: the vault's types and links, the
 * launcher's audiences, a token issued before the rename, and for good the
 * role history in the audit log. vault.employment.read kept its name.
 */
export const LEGACY_PERMISSIONS: Readonly<Record<string, Permission>> = {
  'users.read': 'identity.user.read',
  'users.manage': 'identity.user.write',
  'roles.manage': 'access.role.write',
  'settings.manage': 'settings.setting.write',
  'mail_templates.manage': 'template.email.write',
  'document_templates.manage': 'vault.template.write',
  'suppliers.manage': 'catalogue.supplier.write',
  'companies.manage': 'workwear.company.write',
  'backups.read': 'workwear.backup.read',
  'audit.read': 'audit.event.read',
  'audit.export': 'audit.event.export',
  'security.read': 'workwear.security_log.read',
  'system.read': 'ops.system.read',
  'usage.read': 'workwear.usage.read',
  'ai_usage.read': 'workwear.ai_usage.read',
  'apps.manage': 'launcher.app.admin',
  'apps.preview': 'launcher.app.preview',
  'data.export': 'workwear.data.export',
  'employee_profiles.read': 'employee.profile.read',
  'employee_profiles.manage': 'employee.profile.write',
  'employee_sizes.read': 'employee.size.read',
  'employee_sizes.manage': 'employee.size.write',
  'employees.delete': 'employee.employee.delete',
  'employees.merge': 'employee.employee.merge',
  'catalogue.manage': 'catalogue.item.write',
  'item_prices.manage': 'catalogue.item_price.write',
  'item_sets.read': 'catalogue.item_set.read',
  'item_sets.manage': 'catalogue.item_set.write',
  'orders.delete': 'order.order.delete',
  'assets.manage': 'asset.equipment.write',
  'sim_cards.read': 'asset.sim.read',
  'sim_cards.manage': 'asset.sim.write',
  'equipment.read': 'asset.equipment.read',
  'personnel.documents.read': 'personnel.document.read',
  'personnel.documents.manage': 'personnel.document.write',
  'personnel.portraits.colorize': 'personnel.portrait.colorize',
  'vault.read': 'vault.document.read',
  'vault.manage': 'vault.document.write',
  'vault.employment.manage': 'vault.employment.write',
  'dashboard.overview': 'dashboard.overview.read',
  'dashboard.manager': 'dashboard.manager.read',
  'dashboard.employee': 'dashboard.employee.read',
}

/**
 * The key p is stored by while the keys before A11-1 are accepted: its old
 * key, which an API built before the rename reads too (App Launcher's
 * audiences; storedKey in cmd/api). A11-5 makes it p itself.
 */
export function storedKeyOf(p: Permission): string {
  for (const [old, now] of Object.entries(LEGACY_PERMISSIONS)) if (now === p) return old
  return p
}

/** The permission key names, read through its legacy key, or undefined. */
export function permissionOf(key: string): Permission | undefined {
  if (isPermission(key)) return key
  return Object.hasOwn(LEGACY_PERMISSIONS, key) ? LEGACY_PERMISSIONS[key] : undefined
}
