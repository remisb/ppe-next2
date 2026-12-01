package vault

import (
	"maps"
	"slices"
)

// A document's labels classify it for access (A11-2b, foundation step P5): a
// reader must hold the action each label requires (LabelAction), as the Authorizer
// answers it. A document has its type's label (Type.Label) and each of its
// links' (an asset's kind).
const (
	LabelVault      = "vault"
	LabelEmployment = "employment"
	LabelSIM        = "asset.sim"
	LabelEquipment  = "asset.equipment"
)

// labels are each label with the action it requires: the catalogue's keys in
// internal/domain/role (the vault may not import role; cmd/api's
// TestVaultPermissionsAreTheCatalogues keeps them equal). Unexported, so the
// policy cannot change after the services are built: Labels and LabelAction
// read it.
var labels = map[string]string{
	LabelVault:      PermRead,
	LabelEmployment: PermEmploymentRead,
	LabelSIM:        "asset.sim.read",
	LabelEquipment:  "asset.equipment.read",
}

// Labels are each label with the action it requires, a copy: cmd/api gives
// them to the Authorizer.
func Labels() map[string]string { return maps.Clone(labels) }

// LabelAction is the action label requires, and whether it is a label.
func LabelAction(label string) (string, bool) {
	a, ok := labels[label]
	return a, ok
}

// legacyKeys are each label's key as requires stored it before A11-2b, which
// every write keeps writing beside the labels for one release, so an API from
// before reads documents as it did (migration 0072). A11-5 drops them.
var legacyKeys = map[string]string{
	LabelVault:      "vault.read",
	LabelEmployment: "vault.employment.read",
	LabelSIM:        "sim_cards.read",
	LabelEquipment:  "equipment.read",
}

// LegacyKey is label's key before A11-2b, or "" for a label that has none.
func LegacyKey(label string) string { return legacyKeys[label] }

// LegacyKeys are labels as requires stored them, sorted and once each.
func LegacyKeys(labels []string) []string {
	out := make([]string, 0, len(labels))
	for _, l := range labels {
		if k := legacyKeys[l]; k != "" && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}
