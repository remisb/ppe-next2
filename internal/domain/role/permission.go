// Package role holds the permission catalogue and the roles that bundle
// permissions. A route requires one permission; a user holds the permissions
// of every role they have.
package role

import "slices"

// Permission is the key of one thing a role may allow, an action
// "<module>.<resource>.<verb>" (the foundation's grammar, since A11-1; the
// keys before it went at A11-5a, kept only in recorded history). Keys name
// what they grant, never a role.
// They are stored as a role's actions in access (role_actions) and in
// recorded history, so a key never changes: a retired permission is removed by a
// migration and a new key added.
type Permission string

const (
	UsersRead   Permission = "identity.user.read"
	UsersManage Permission = "identity.user.write"
	RolesManage Permission = "access.role.write"
	// DataExport is Export on every list of both apps (WARE-43/44/45): the rows
	// shown or ticked, as Excel or CSV, built in the browser (migration 0059).
	// The Audit log's export is audit.export's.
	DataExport Permission = "workwear.data.export"
	// An employee's name is everyone's; their profile (code, notes, language,
	// photos, identity document's details) and size defaults have a pair each
	// since migration 0050.
	EmployeeProfilesRead   Permission = "employee.profile.read"
	EmployeeProfilesManage Permission = "employee.profile.write"
	EmployeeSizesRead      Permission = "employee.size.read"
	EmployeeSizesManage    Permission = "employee.size.write"
	EmployeesDelete        Permission = "employee.employee.delete"
	// EmployeesMerge is Merge Employees: one person's two records made one (migration 0052).
	EmployeesMerge   Permission = "employee.employee.merge"
	CatalogueManage  Permission = "catalogue.item.write"
	ItemPricesManage Permission = "catalogue.item_price.write"
	ItemSetsRead     Permission = "catalogue.item_set.read"
	ItemSetsManage   Permission = "catalogue.item_set.write"
	OrdersDelete     Permission = "order.order.delete"
	// AssetsManage changes Equipment & Furniture; SIM cards have their own
	// pair since migration 0049 (sim_cards.read, sim_cards.manage).
	AssetsManage   Permission = "asset.equipment.write"
	SIMCardsRead   Permission = "asset.sim.read"
	SIMCardsManage Permission = "asset.sim.write"
	EquipmentRead  Permission = "asset.equipment.read"
	// Personnel files (ADR 0007): see a person's identity documents and Show
	// Document; scan and save them; colour a document's portrait with AI.
	PersonnelDocumentsRead     Permission = "personnel.document.read"
	PersonnelDocumentsManage   Permission = "personnel.document.write"
	PersonnelPortraitsColorize Permission = "personnel.portrait.colorize"
	// Document Vault (ADR 0008): see documents, and upload, change and remove
	// them (migration 0061). Each type names its own pair; these are phase 1's.
	VaultRead   Permission = "vault.document.read"
	VaultManage Permission = "vault.document.write"
	// Employment documents (migration 0062): sealed contracts, annexes, NDAs;
	// only the add-on role Employment Documents holds them.
	VaultEmploymentRead   Permission = "vault.employment.read"
	VaultEmploymentManage Permission = "vault.employment.write"
	SettingsManage        Permission = "settings.setting.write"
	MailTemplatesManage   Permission = "template.email.write"
	// DocumentTemplatesManage is Administration's Document Templates (migration 0063, ADR 0008).
	DocumentTemplatesManage Permission = "vault.template.write"
	// SuppliersManage is Administration's Suppliers: the companies catalogue
	// items are bought from (migration 0054). Everyone sees them.
	SuppliersManage Permission = "catalogue.supplier.write"
	// CompaniesManage is Administration's Companies: the companies employees
	// are employed by, and which is the default (migration 0057). Everyone sees them.
	CompaniesManage Permission = "workwear.company.write"
	BackupsRead     Permission = "workwear.backup.read"
	AuditRead       Permission = "audit.event.read"
	AuditExport     Permission = "audit.event.export"
	SecurityRead    Permission = "workwear.security_log.read"
	SystemRead      Permission = "ops.system.read"
	UsageRead       Permission = "workwear.usage.read"
	// AIUsageRead is the AI Usage screen (ADR 0007): every AI call, its tokens and cost.
	AIUsageRead Permission = "workwear.ai_usage.read"
	AppsManage  Permission = "launcher.app.admin"
	AppsPreview Permission = "launcher.app.preview"
	// Qualifications (ADR 0011, migration 0091): see and change a person's
	// qualifications; see the topology they are chosen from, and change and
	// publish it.
	QualificationsRead   Permission = "competence.qualification.read"
	QualificationsManage Permission = "competence.qualification.write"
	TopologyRead         Permission = "competence.topology.read"
	TopologyManage       Permission = "competence.topology.write"
	DashboardOverview    Permission = "dashboard.overview.read"
	DashboardManager     Permission = "dashboard.manager.read"
	DashboardEmployee    Permission = "dashboard.employee.read"
)

// Group is the heading a permission is listed under on Roles & permissions.
type Group string

const (
	// GroupAdministration is Administration's screens.
	GroupAdministration Group = "administration"
	// GroupLauncher is App Launcher's (ADR 0006): managing its list, and seeing apps in testing.
	GroupLauncher Group = "launcher"
	// GroupWorkwear is the staff app's: employees, the catalogue, item sets,
	// orders and Company Assets.
	GroupWorkwear Group = "workwear"
	// GroupPersonnel is Personnel files' (ADR 0007): identity documents.
	GroupPersonnel Group = "personnel"
	// GroupVault is Document Vault's (ADR 0008): documents.
	GroupVault Group = "vault"
	// GroupQualifications is the Competence context's (ADR 0011): a person's
	// qualifications and the topology they are chosen from.
	GroupQualifications Group = "qualifications"
	// GroupDashboards is the three dashboards, one each.
	GroupDashboards Group = "dashboards"
)

// Info describes a permission: its group and the permissions it cannot work
// without (managing users needs seeing them). Labels are the frontend's.
type Info struct {
	Key      Permission   `json:"key"`
	Group    Group        `json:"group"`
	Requires []Permission `json:"requires"`
}

// catalogue lists every permission in the order Roles & permissions shows them.
var catalogue = []Info{
	{UsersRead, GroupAdministration, nil},
	{UsersManage, GroupAdministration, []Permission{UsersRead}},
	{RolesManage, GroupAdministration, []Permission{UsersRead}},
	{SettingsManage, GroupAdministration, nil},
	{MailTemplatesManage, GroupAdministration, nil},
	{DocumentTemplatesManage, GroupAdministration, nil},
	{SuppliersManage, GroupAdministration, nil},
	{CompaniesManage, GroupAdministration, nil},
	{BackupsRead, GroupAdministration, nil},
	{AuditRead, GroupAdministration, nil},
	{AuditExport, GroupAdministration, []Permission{AuditRead}},
	{SecurityRead, GroupAdministration, nil},
	{SystemRead, GroupAdministration, nil},
	{UsageRead, GroupAdministration, nil},
	{AIUsageRead, GroupAdministration, nil},
	{AppsManage, GroupLauncher, nil},
	{AppsPreview, GroupLauncher, nil},
	{DataExport, GroupWorkwear, nil},
	{EmployeeProfilesRead, GroupWorkwear, nil},
	{EmployeeProfilesManage, GroupWorkwear, []Permission{EmployeeProfilesRead}},
	{EmployeeSizesRead, GroupWorkwear, nil},
	{EmployeeSizesManage, GroupWorkwear, []Permission{EmployeeSizesRead}},
	{EmployeesDelete, GroupWorkwear, nil},
	{EmployeesMerge, GroupWorkwear, []Permission{EmployeeProfilesManage, EmployeeSizesManage}},
	{CatalogueManage, GroupWorkwear, nil},
	{ItemPricesManage, GroupWorkwear, []Permission{CatalogueManage}},
	{ItemSetsRead, GroupWorkwear, nil},
	{ItemSetsManage, GroupWorkwear, []Permission{ItemSetsRead}},
	{OrdersDelete, GroupWorkwear, nil},
	{AssetsManage, GroupWorkwear, nil},
	{SIMCardsRead, GroupWorkwear, nil},
	{SIMCardsManage, GroupWorkwear, []Permission{SIMCardsRead}},
	{EquipmentRead, GroupWorkwear, nil},
	{PersonnelDocumentsRead, GroupPersonnel, nil},
	{PersonnelDocumentsManage, GroupPersonnel, []Permission{PersonnelDocumentsRead}},
	{PersonnelPortraitsColorize, GroupPersonnel, []Permission{PersonnelDocumentsManage}},
	{VaultRead, GroupVault, nil},
	{VaultManage, GroupVault, []Permission{VaultRead}},
	{VaultEmploymentRead, GroupVault, nil},
	{VaultEmploymentManage, GroupVault, []Permission{VaultEmploymentRead}},
	{QualificationsRead, GroupQualifications, nil},
	{QualificationsManage, GroupQualifications, []Permission{QualificationsRead}},
	{TopologyRead, GroupQualifications, nil},
	{TopologyManage, GroupQualifications, []Permission{TopologyRead}},
	{DashboardOverview, GroupDashboards, nil},
	{DashboardManager, GroupDashboards, nil},
	{DashboardEmployee, GroupDashboards, nil},
}

// Catalogue returns every permission in display order.
func Catalogue() []Info {
	out := make([]Info, len(catalogue))
	for i, p := range catalogue {
		out[i] = Info{Key: p.Key, Group: p.Group, Requires: slices.Clone(p.Requires)}
		if out[i].Requires == nil {
			out[i].Requires = []Permission{}
		}
	}
	return out
}

// IsKnown reports whether key is a permission in the catalogue. A key from
// before A11-1 is not one since A11-5a (migration 0075).
func IsKnown(key string) bool {
	return slices.ContainsFunc(catalogue, func(p Info) bool { return string(p.Key) == key })
}

// Known keeps the keys that are in the catalogue, in catalogue order and
// without duplicates, so equal sets compare and store identically.
func Known(keys []string) []Permission {
	out := make([]Permission, 0, len(keys))
	for _, p := range catalogue {
		if slices.Contains(keys, string(p.Key)) {
			out = append(out, p.Key)
		}
	}
	return out
}

// Strings returns perms as strings, for the token and the database.
func Strings(perms []Permission) []string {
	out := make([]string, len(perms))
	for i, p := range perms {
		out[i] = string(p)
	}
	return out
}
