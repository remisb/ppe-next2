package role

// legacy is each permission's key before A11-1 renamed them to the action
// grammar <module>.<resource>.<verb> (foundation step P4). For one release the
// old keys live beside the new ones: role_permissions holds both (migration
// 0071) and so does the access token, so an API, web bundle or published app
// built before the rename keeps working, during a deploy and after a rollback.
// Known reads either. vault.employment.read kept its name.
//
// The role history in audit_events keeps the old keys for good.
var legacy = map[Permission]Permission{
	UsersRead:                  "users.read",
	UsersManage:                "users.manage",
	RolesManage:                "roles.manage",
	DataExport:                 "data.export",
	EmployeeProfilesRead:       "employee_profiles.read",
	EmployeeProfilesManage:     "employee_profiles.manage",
	EmployeeSizesRead:          "employee_sizes.read",
	EmployeeSizesManage:        "employee_sizes.manage",
	EmployeesDelete:            "employees.delete",
	EmployeesMerge:             "employees.merge",
	CatalogueManage:            "catalogue.manage",
	ItemPricesManage:           "item_prices.manage",
	ItemSetsRead:               "item_sets.read",
	ItemSetsManage:             "item_sets.manage",
	OrdersDelete:               "orders.delete",
	AssetsManage:               "assets.manage",
	SIMCardsRead:               "sim_cards.read",
	SIMCardsManage:             "sim_cards.manage",
	EquipmentRead:              "equipment.read",
	PersonnelDocumentsRead:     "personnel.documents.read",
	PersonnelDocumentsManage:   "personnel.documents.manage",
	PersonnelPortraitsColorize: "personnel.portraits.colorize",
	VaultRead:                  "vault.read",
	VaultManage:                "vault.manage",
	VaultEmploymentManage:      "vault.employment.manage",
	SettingsManage:             "settings.manage",
	MailTemplatesManage:        "mail_templates.manage",
	DocumentTemplatesManage:    "document_templates.manage",
	SuppliersManage:            "suppliers.manage",
	CompaniesManage:            "companies.manage",
	BackupsRead:                "backups.read",
	AuditRead:                  "audit.read",
	AuditExport:                "audit.export",
	SecurityRead:               "security.read",
	SystemRead:                 "system.read",
	UsageRead:                  "usage.read",
	AIUsageRead:                "ai_usage.read",
	AppsManage:                 "apps.manage",
	AppsPreview:                "apps.preview",
	DashboardOverview:          "dashboard.overview",
	DashboardManager:           "dashboard.manager",
	DashboardEmployee:          "dashboard.employee",
}
