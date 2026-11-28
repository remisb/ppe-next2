package asset

import "testing"

// Assignments store the form and this hash (asset_assignments.document_hash)
// and Verify checks it again: it must never change for the same form.
func TestFormHashIsStable(t *testing.T) {
	code, name := "E-7", "Laptop <&>\u2028"
	f := Form{
		TemplateVersion: "2026-10-plain", Kind: KindEquipment, Employee: FormEmployee{FirstName: "Jonas", LastName: "Ąžuolas", Code: &code},
		InventoryNo: "INV-1", Name: &name, NonReturnValueCents: 50000, Currency: "EUR", GivenDate: "2026-11-28",
	}
	raw, hash := f.encode()
	if hash != "11e7264329a272819e0ddbeebad54d8123053d8f200f17abafe87df517e39b9c" || len(raw) == 0 {
		t.Errorf("form hash = %s (%s)", hash, raw)
	}
}
