package role

import (
	"maps"
	"os"
	"regexp"
	"slices"
	"testing"
)

// The format role_permissions' CHECK enforces.
var keyFormat = regexp.MustCompile(`^[a-z_]+(\.[a-z_]+)+$`)

func TestCatalogue(t *testing.T) {
	seen := map[Permission]bool{}
	for _, p := range Catalogue() {
		if !keyFormat.MatchString(string(p.Key)) {
			t.Errorf("%q is not resource.action", p.Key)
		}
		if seen[p.Key] {
			t.Errorf("%q listed twice", p.Key)
		}
		seen[p.Key] = true
		if p.Group == "" {
			t.Errorf("%q has no group", p.Key)
		}
		for _, r := range p.Requires {
			if !IsKnown(string(r)) || r == p.Key {
				t.Errorf("%q requires %q, which is not another known permission", p.Key, r)
			}
		}
	}
}

func TestBuiltinsGrantKnownPermissionsWithTheirRequirements(t *testing.T) {
	for _, key := range BuiltinKeys() {
		perms := BuiltinPermissions([]string{key})
		if len(perms) == 0 {
			t.Errorf("built-in role %s grants nothing", key)
		}
		for _, p := range Catalogue() {
			if !slices.Contains(perms, p.Key) {
				continue
			}
			for _, r := range p.Requires {
				if !slices.Contains(perms, r) {
					t.Errorf("built-in role %s has %s without %s", key, p.Key, r)
				}
			}
		}
	}
	// The administrator holds everything but the other roles' own dashboards,
	// deleting orders, which is the manager's, seeing Equipment &
	// Furniture, which only Equipment Assignments grants, seeing apps in
	// testing, which only Testers grants, Personnel files (ADR 0007) and
	// employment documents, which only Employment Documents grants (ADR 0008).
	admin := BuiltinPermissions([]string{KeyAdmin})
	for _, p := range Catalogue() {
		want := p.Key != DashboardManager && p.Key != DashboardEmployee && p.Key != OrdersDelete && p.Key != EquipmentRead && p.Key != AppsPreview &&
			p.Group != GroupPersonnel && p.Key != VaultEmploymentRead && p.Key != VaultEmploymentManage
		if slices.Contains(admin, p.Key) != want {
			t.Errorf("admin has %s = %v, want %v", p.Key, !want, want)
		}
	}
}

// Equipment Assignments is the only built-in role that sees Equipment & Furniture.
func TestOnlyEquipmentAssignmentsSeesEquipment(t *testing.T) {
	for _, key := range BuiltinKeys() {
		if got, want := slices.Contains(BuiltinPermissions([]string{key}), EquipmentRead), key == KeyEquipment; got != want {
			t.Errorf("built-in role %s has equipment.read = %v, want %v", key, got, want)
		}
	}
	if !slices.Equal(BuiltinPermissions([]string{KeyEquipment}), []Permission{EquipmentRead}) {
		t.Errorf("Equipment Assignments = %v, want only equipment.read", BuiltinPermissions([]string{KeyEquipment}))
	}
}

func TestOnlyTestersSeeAppsInTesting(t *testing.T) {
	for _, key := range BuiltinKeys() {
		if got, want := slices.Contains(BuiltinPermissions([]string{key}), AppsPreview), key == KeyTesters; got != want {
			t.Errorf("built-in role %s has apps.preview = %v, want %v", key, got, want)
		}
	}
}

func TestKnownAndBuiltinPermissions(t *testing.T) {
	if got := Known([]string{"order.order.delete", "nope", "orders.delete", "identity.user.read", "order.order.delete"}); !slices.Equal(got, []Permission{UsersRead, OrdersDelete}) {
		t.Errorf("Known = %v: want catalogue order, no unknown keys (one from before A11-1 included), no duplicates", got)
	}
	got := BuiltinPermissions([]string{KeyEmployee, KeyManager, "superuser"})
	want := Known(Strings(append(BuiltinPermissions([]string{KeyManager}), DashboardEmployee)))
	if !slices.Equal(got, want) {
		t.Errorf("BuiltinPermissions = %v, want %v", got, want)
	}
}

// The web client lists the same permissions in the same order
// (web/packages/api-client/src/permissions.ts), so its types and the admin
// app's labels cannot miss one.
func TestWebClientListsTheCatalogue(t *testing.T) {
	src, err := os.ReadFile("../../../web/packages/api-client/src/permissions.ts")
	if err != nil {
		t.Fatal(err)
	}
	list := regexp.MustCompile(`(?s)PERMISSIONS = \[(.*?)\] as const`).FindSubmatch(src)
	if list == nil {
		t.Fatal("no PERMISSIONS list in permissions.ts")
	}
	var web []string
	for _, m := range regexp.MustCompile(`'([^']+)'`).FindAllSubmatch(list[1], -1) {
		web = append(web, string(m[1]))
	}
	var want []string
	for _, p := range Catalogue() {
		want = append(want, string(p.Key))
	}
	if !slices.Equal(web, want) {
		t.Errorf("permissions.ts lists %v, the catalogue %v", web, want)
	}
	// And the same keys before A11-1 (keysBeforeA11), by which it reads a
	// role's recorded history: LEGACY_PERMISSIONS old → new.
	block := regexp.MustCompile(`(?s)LEGACY_PERMISSIONS: [^=]*= \{(.*?)\n\}`).FindSubmatch(src)
	if block == nil {
		t.Fatal("no LEGACY_PERMISSIONS in permissions.ts")
	}
	webLegacy := map[Permission]Permission{}
	for _, m := range regexp.MustCompile(`'([^']+)': '([^']+)'`).FindAllSubmatch(block[1], -1) {
		webLegacy[Permission(m[2])] = Permission(m[1])
	}
	if !maps.Equal(webLegacy, keysBeforeA11) {
		t.Errorf("permissions.ts's LEGACY_PERMISSIONS %v, keysBeforeA11 %v", webLegacy, keysBeforeA11)
	}
}

// Personnel Documents is the only built-in role with identity documents, and
// no built-in role colours portraits: an administrator gives that on its own.
func TestOnlyPersonnelDocumentsSeesIdentityDocuments(t *testing.T) {
	for _, key := range BuiltinKeys() {
		perms := BuiltinPermissions([]string{key})
		for _, p := range []Permission{PersonnelDocumentsRead, PersonnelDocumentsManage} {
			if got, want := slices.Contains(perms, p), key == KeyPersonnel; got != want {
				t.Errorf("built-in role %s has %s = %v, want %v", key, p, got, want)
			}
		}
		if slices.Contains(perms, PersonnelPortraitsColorize) {
			t.Errorf("built-in role %s has %s", key, PersonnelPortraitsColorize)
		}
	}
}

// Export (data.export) stays with the roles that saw lists before it was a
// permission (migration 0059): the three staff roles, not the add-on ones.
func TestExportIsTheStaffRoles(t *testing.T) {
	for _, key := range BuiltinKeys() {
		want := key == KeyAdmin || key == KeyManager || key == KeyEmployee
		if got := slices.Contains(BuiltinPermissions([]string{key}), DataExport); got != want {
			t.Errorf("built-in role %s has data.export = %v, want %v", key, got, want)
		}
	}
}

// Employment Documents is the only built-in role that sees employment documents.
func TestOnlyEmploymentDocumentsSeesEmploymentDocuments(t *testing.T) {
	for _, key := range BuiltinKeys() {
		if got, want := slices.Contains(BuiltinPermissions([]string{key}), VaultEmploymentRead), key == KeyEmployment; got != want {
			t.Errorf("built-in role %s has vault.employment.read = %v, want %v", key, got, want)
		}
	}
}

func TestNeedsSecondFactor(t *testing.T) {
	for _, p := range SecondFactorPermissions {
		if !IsKnown(string(p)) || !NeedsSecondFactor([]Permission{CatalogueManage, p}) {
			t.Errorf("%s", p)
		}
	}
	if NeedsSecondFactor(BuiltinPermissions([]string{KeyManager, KeyEmployee, KeyEquipment, KeyTesters})) || NeedsSecondFactor(nil) {
		t.Error("Manager, Employee, Equipment Assignments and Testers need none")
	}
}
