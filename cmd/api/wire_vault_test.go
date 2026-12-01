package main

import (
	"strings"
	"testing"

	"github.com/remisb/ppe-next2/internal/domain/asset"
	"github.com/remisb/ppe-next2/internal/domain/employee"
	"github.com/remisb/ppe-next2/internal/domain/role"
	"github.com/remisb/ppe-next2/internal/sealbox"
	"github.com/remisb/ppe-next2/internal/vault"
	vaultdoc "github.com/remisb/ppe-next2/internal/vault/document"
)

// TestVaultPermissionsAreTheCatalogues keeps the permission keys the vault
// names (it may not import role) the catalogue's: its types' read and manage,
// and each label's action (A11-2b). Each label's old key, written beside the
// labels in requires for an API from before (migration 0072), is its action's
// key before A11-1: a typo would let that API deny or allow silently.
func TestVaultPermissionsAreTheCatalogues(t *testing.T) {
	for key, p := range map[string]role.Permission{
		vault.PermPersonnelRead:    role.PersonnelDocumentsRead,
		vault.PermRead:             role.VaultRead,
		vault.PermManage:           role.VaultManage,
		vault.PermEmploymentRead:   role.VaultEmploymentRead,
		vault.PermEmploymentManage: role.VaultEmploymentManage,
	} {
		if key != string(p) {
			t.Errorf("vault's %s, the catalogue's %s", key, p)
		}
	}
	for _, p := range vault.Permissions() {
		if ps := role.Known([]string{p}); len(ps) != 1 || string(ps[0]) != p {
			t.Errorf("a type names %q, which is no permission's key", p)
		}
	}
	for label, action := range map[string]role.Permission{
		vault.LabelVault:      role.VaultRead,
		vault.LabelEmployment: role.VaultEmploymentRead,
		vault.LabelSIM:        role.SIMCardsRead,
		vault.LabelEquipment:  role.EquipmentRead,
	} {
		if got, _ := vault.LabelAction(label); got != string(action) {
			t.Errorf("label %s requires %s, want %s", label, got, action)
		}
		old := string(role.Legacy(action))
		if old == "" {
			old = string(action) // kept its name
		}
		if vault.LegacyKey(label) != old {
			t.Errorf("label %s's old key %s, want %s", label, vault.LegacyKey(label), old)
		}
	}
	if len(vault.Labels()) != 4 {
		t.Errorf("%d labels, the test knows 4", len(vault.Labels()))
	}
	// The Authorizer answers each label by the vault's own table.
	if got := vaultdoc.LabelActions(); len(got) != len(vault.Labels()) {
		t.Errorf("the Authorizer has %d labels", len(got))
	}
}

func TestAssetLabelAndSight(t *testing.T) {
	name, phone := "Laptop", "+37060000000"
	if got := assetLabel(asset.Asset{InventoryNo: "EQ-0001", Name: &name}); got != "EQ-0001 Laptop" {
		t.Errorf("equipment = %q", got)
	}
	if got := assetLabel(asset.Asset{InventoryNo: "SIM-0002", PhoneNo: &phone}); got != "SIM-0002 +37060000000" {
		t.Errorf("SIM = %q", got)
	}
	if got := assetLabel(asset.Asset{InventoryNo: "EQ-0003"}); got != "EQ-0003" {
		t.Errorf("no name = %q", got)
	}
	if assetSight(asset.KindSIM) != role.SIMCardsRead || assetSight(asset.KindEquipment) != role.EquipmentRead {
		t.Error("asset sight")
	}
}

const testVaultKey = "a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4a4"

// testVaultKeys is the Document Vault's keyring in tests.
func testVaultKeys(t *testing.T) *sealbox.Keyring {
	t.Helper()
	keys, err := vaultKeyring(config{VaultKey: testVaultKey, VaultKeyID: 1})
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

func TestVaultKeyErrors(t *testing.T) {
	ok := config{JWTSecret: strings.Repeat("s", 32), SIMCodesKey: strings.Repeat("ab", 32), VaultKeyID: 1}
	if errs := keyErrors(ok, ok.vaultKey()); len(errs) != 0 {
		t.Fatalf("no key: %v", errs)
	}
	for name, c := range map[string]config{
		"short":         {VaultKey: "abcd", VaultKeyID: 1},
		"the SIM key":   {SIMCodesKey: testVaultKey, VaultKey: testVaultKey, VaultKeyID: 1},
		"id 0":          {VaultKey: testVaultKey, VaultKeyID: 0},
		"previous same": {VaultKey: testVaultKey, VaultKeyID: 1, VaultPreviousKeys: "2:" + testVaultKey},
		"previous id":   {VaultKey: testVaultKey, VaultKeyID: 1, VaultPreviousKeys: "1:" + strings.Repeat("cd", 32)},
	} {
		if errs := keyErrors(c, c.vaultKey()); len(errs) == 0 {
			t.Errorf("%s: no error", name)
		}
	}
	if keys, err := vaultKeyring(config{}); keys != nil || err != nil {
		t.Errorf("no key = %v, %v", keys, err)
	}
}

func TestEmploymentEnded(t *testing.T) {
	day := func(s string) *string { return &s }
	for _, c := range []struct {
		periods []employee.Employment
		ended   bool
		on      string
	}{
		{nil, false, ""},
		{[]employee.Employment{{EndedOn: day("2025-01-31")}, {EndedOn: nil}}, false, ""},
		{[]employee.Employment{{EndedOn: day("2025-01-31")}, {EndedOn: day("2026-06-30")}}, true, "2026-06-30"},
	} {
		if ended, on, _ := employmentEnded(c.periods); ended != c.ended || on != c.on {
			t.Errorf("%v: %v %q", c.periods, ended, on)
		}
	}
}
