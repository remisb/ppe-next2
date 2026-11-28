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

	blocks := Body{Format: "ppe.blocks.v1", Blocks: []Block{
		{Type: "heading", Level: 1, Text: []Run{{Text: "Contract "}, {Field: "document.number", Bold: true}}},
		{Type: "paragraph", Align: "justify", Text: []Run{{Text: "Between ", Italic: true}, {Field: "company.name"}}},
	}}
	if got, err := Hash(blocks, nil); err != nil || got != "4a6debe161d560b9e5cb3e35e2f4751b756be1d89fcf6898952d50bde237c5ce" {
		t.Errorf("block body Hash = %s, %v", got, err)
	}
	docx := Body{Format: "docx", DocxSHA256: "abc", DocxFields: []string{"company.name", "employee.name"}}
	if got, err := Hash(docx, asked); err != nil || got != "7c213a54b8af5bd498ba1754a15c2315548063de5618820d0c0e417f6b289395" {
		t.Errorf("DOCX body Hash = %s, %v", got, err)
	}
}
