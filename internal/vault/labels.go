package vault

import "maps"

// A document's labels classify it for access (A11-2b, foundation step P5): a
// reader must hold the action each label requires (LabelAction), as the Authorizer
// answers it. A document has its type's label (Type.Label) and each of its
// links' (an asset's kind).
const (
	LabelVault      = "vault"
	LabelEmployment = "employment"
	LabelSIM        = "asset.sim"
	LabelEquipment  = "asset.equipment"
	// LabelPersonnel is the identity documents' (ADR 0010), requiring
	// PermPersonnelRead once registered in labels (A16-4); until then it is
	// no label, so a document carrying it is no one's (labelsHeld).
	LabelPersonnel = "personnel"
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
