package document

import (
	"testing"

	"github.com/google/uuid"
)

// A generated document's hash is stored (vault.versions.document_hash) and
// checked by Verify; the values hash is part of what it covers. Neither may
// change for the same inputs. Map keys are written sorted.
func TestGeneratedHashesAreStable(t *testing.T) {
	tpl := uuid.MustParse("11111111-2222-3333-4444-555555555555")
	values := map[string]string{"employee.name": "Jonas <&>", "today": "2026-11-28", "input.note": "a\u2028b"}
	v, err := valuesCanon{Template: tpl, Version: 3, Body: "abc", Values: values}.hash()
	if err != nil || v != "caddd5aead365f902d684fc0a0644ad11cd73a6247068b868a022c2cf36a6861" {
		t.Errorf("values hash = %s, %v", v, err)
	}
	d, err := documentCanon{Type: "employment.contract", Template: tpl, Version: 3, Body: "abc", Number: "EC-2026-0001", Date: "2026-11-28", Values: values}.hash()
	if err != nil || d != "d7663f5af0e0db530c7a8d70450809fba697050090abfa6e468cfa2faac9d14d" {
		t.Errorf("document hash = %s, %v", d, err)
	}
}
