package template

import "testing"

// Published versions store this hash (vault.template_versions.body_sha256),
// and every generated document's hash includes it: it must never change for
// the same body.
func TestBodyHashIsStable(t *testing.T) {
	b := Body{Format: "ppe.blocks.v1", Blocks: []Block{{}}}
	asked := []Asked{{Key: "input.note", Label: "Note <&>\u2028", Kind: "text", Required: true}}
	got, err := Hash(b, asked)
	if err != nil || got != "4462b471f93133069675f1fb8c4859178248904f1880bfa8863644afc2a13e03" {
		t.Errorf("Hash = %s, %v", got, err)
	}
}
