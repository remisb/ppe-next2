package role

import (
	"slices"
	"testing"

	"github.com/remisb/foundation/kit"
)

// keysBeforeA11 is each permission's key before A11-1 renamed them to the
// action grammar (foundation step P4), frozen: the code dropped them at A11-5a
// (migration 0075), but a role's history in the audit log keeps them for good,
// and the web reads that history through the same map (LEGACY_PERMISSIONS,
// TestWebClientListsTheCatalogue). vault.employment.read kept its name.
var keysBeforeA11 = map[Permission]Permission{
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

// beforeA11 reads keys from before A11-1 as their permissions.
func beforeA11(keys []string) []Permission {
	now := make([]string, 0, len(keys))
	for _, k := range keys {
		for p, old := range keysBeforeA11 {
			if string(old) == k {
				k = string(p)
			}
		}
		now = append(now, k)
	}
	return Known(now)
}

// The built-in roles as they were installed before A11-1, in the old keys.
// Frozen: the rename must leave every role exactly the access it had.
var builtinsBeforeA11 = map[string][]string{
	KeyAdmin: {
		"users.read", "users.manage", "roles.manage", "settings.manage", "mail_templates.manage", "document_templates.manage",
		"suppliers.manage", "companies.manage", "backups.read", "audit.read", "audit.export", "security.read", "system.read",
		"usage.read", "ai_usage.read", "apps.manage",
		"data.export", "employee_profiles.read", "employee_profiles.manage", "employee_sizes.read", "employee_sizes.manage",
		"employees.delete", "employees.merge", "catalogue.manage", "item_prices.manage", "item_sets.read", "item_sets.manage",
		"assets.manage", "sim_cards.read", "sim_cards.manage", "vault.read", "vault.manage", "dashboard.overview",
	},
	KeyManager: {
		"users.read",
		"data.export", "employee_profiles.read", "employee_profiles.manage", "employee_sizes.read", "employee_sizes.manage",
		"employees.delete", "employees.merge", "catalogue.manage", "item_prices.manage", "item_sets.read", "item_sets.manage",
		"orders.delete", "assets.manage", "sim_cards.read", "sim_cards.manage", "vault.read", "vault.manage", "dashboard.manager",
	},
	KeyEmployee: {
		"data.export", "employee_profiles.read", "employee_profiles.manage", "employee_sizes.read", "employee_sizes.manage",
		"item_sets.read", "sim_cards.read", "dashboard.employee",
	},
	KeyEquipment:  {"equipment.read"},
	KeyTesters:    {"apps.preview"},
	KeyPersonnel:  {"personnel.documents.read", "personnel.documents.manage"},
	KeyEmployment: {"vault.employment.read", "vault.employment.manage"},
}

// addedSinceA11 are the permissions added after A11-1, which never had an old
// key: the qualifications' four (ADR 0011, migration 0091).
var addedSinceA11 = []Permission{QualificationsRead, QualificationsManage, TopologyRead, TopologyManage}

// Every built-in role holds after A11-1 exactly what it held before, read
// through the keys before A11-1, besides the permissions added since.
func TestRenameKeepsEveryRolesAccess(t *testing.T) {
	if len(builtinsBeforeA11) != len(BuiltinKeys()) {
		t.Fatalf("%d frozen roles, %d built-in", len(builtinsBeforeA11), len(BuiltinKeys()))
	}
	for _, key := range BuiltinKeys() {
		old := builtinsBeforeA11[key]
		now := slices.DeleteFunc(BuiltinPermissions([]string{key}), func(p Permission) bool { return slices.Contains(addedSinceA11, p) })
		if got := beforeA11(old); !slices.Equal(got, now) {
			t.Errorf("%s: the old keys read as %v, the role holds %v", key, got, now)
		}
	}
}

// Each old key names one permission and no two the same; every permission but
// vault.employment.read (which kept its name) and those added since has one;
// no old key is a new key.
func TestLegacyMapIsOneToOne(t *testing.T) {
	seen := map[Permission]Permission{}
	for p, old := range keysBeforeA11 {
		if !IsKnown(string(p)) {
			t.Errorf("legacy names %s, which is no permission", p)
		}
		if prev, dup := seen[old]; dup {
			t.Errorf("%s is the legacy key of both %s and %s", old, prev, p)
		}
		seen[old] = p
		if old == p || slices.ContainsFunc(catalogue, func(i Info) bool { return i.Key == old }) {
			t.Errorf("%s's legacy key %s is a current key", p, old)
		}
	}
	for _, p := range catalogue {
		want := p.Key != VaultEmploymentRead && !slices.Contains(addedSinceA11, p.Key)
		if _, ok := keysBeforeA11[p.Key]; ok != want {
			t.Errorf("%s: has a legacy key %v, want %v", p.Key, ok, want)
		}
	}
}

// Every key is an action in the foundation's grammar, as A11-2's registry
// will check it.
func TestKeysAreActions(t *testing.T) {
	for _, p := range catalogue {
		if _, err := kit.ParseAction(string(p.Key)); err != nil {
			t.Error(err)
		}
	}
}

// Since A11-5a no key from before A11-1 is known, as a role's or a token's.
func TestKeysBeforeA11AreUnknown(t *testing.T) {
	for _, old := range keysBeforeA11 {
		if IsKnown(string(old)) || len(Known([]string{string(old)})) != 0 {
			t.Errorf("%s is still known", old)
		}
	}
}
