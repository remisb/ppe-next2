package role

import (
	"slices"
	"testing"

	"github.com/remisb/foundation/kit"
)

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

// Every built-in role holds after A11-1 exactly what it held before, read
// through the legacy keys; and its stored keys still hold every old one.
func TestRenameKeepsEveryRolesAccess(t *testing.T) {
	if len(builtinsBeforeA11) != len(BuiltinKeys()) {
		t.Fatalf("%d frozen roles, %d built-in", len(builtinsBeforeA11), len(BuiltinKeys()))
	}
	for _, key := range BuiltinKeys() {
		old := builtinsBeforeA11[key]
		now := BuiltinPermissions([]string{key})
		if got := Known(old); !slices.Equal(got, now) {
			t.Errorf("%s: the old keys read as %v, the role holds %v", key, got, now)
		}
		stored := WithLegacy(now)
		for _, k := range old {
			if !slices.Contains(stored, k) {
				t.Errorf("%s: %s is not stored, so code built before A11-1 would lose it", key, k)
			}
		}
	}
}

// Each old key names one permission and no two the same; every permission but
// vault.employment.read (which kept its name) has one; no old key is a new key.
func TestLegacyMapIsOneToOne(t *testing.T) {
	seen := map[Permission]Permission{}
	for p, old := range legacy {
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
		if _, ok := legacy[p.Key]; ok == (p.Key == VaultEmploymentRead) {
			t.Errorf("%s: has a legacy key %v, want %v", p.Key, ok, p.Key != VaultEmploymentRead)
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

func TestWithLegacyReadsBack(t *testing.T) {
	all := Known(Strings(func() []Permission {
		var ps []Permission
		for _, p := range catalogue {
			ps = append(ps, p.Key)
		}
		return ps
	}()))
	with := WithLegacy(all)
	if len(with) != len(all)+len(legacy) {
		t.Errorf("WithLegacy gave %d keys, want %d", len(with), len(all)+len(legacy))
	}
	if got := Known(with); !slices.Equal(got, all) {
		t.Errorf("Known(WithLegacy) = %v", got)
	}
	if Legacy(SIMCardsRead) != "sim_cards.read" || Legacy(VaultEmploymentRead) != "" {
		t.Errorf("Legacy: %q, %q", Legacy(SIMCardsRead), Legacy(VaultEmploymentRead))
	}
}
