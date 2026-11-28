package order

import (
	"testing"
	"time"
)

// Confirmed orders store this hash (order_confirmations.document_hash) and
// the record is checked against it again: it must never change for the same
// receipt. The strings carry what JSON escapes (<, &, U+2028) and the time
// has nanoseconds, so a change in encoding shows here.
func TestDocumentHashIsStable(t *testing.T) {
	code := "E-7"
	r := Receipt{
		RecordNumber: "R-0001", EmployeeFirstName: "Jonas <&>", EmployeeLastName: "Ąžuolas\u2028", EmployeeCode: &code,
		OrderedAt: time.Date(2026, 11, 28, 10, 11, 12, 123456789, time.UTC), PreparedByName: "M",
		Lines: []ReceiptLine{{}}, TotalCents: 1234, Currency: "EUR", TextVersion: "v1",
		TitleEN: "t", TextEN: "x", TitleRU: "т", TextRU: "х",
	}
	if got := DocumentHash(r); got != "5d916af1f70c51b25cb4403ab62fa2bd85b16f80f8b3bd04b76fdbe563b68c58" {
		t.Errorf("DocumentHash = %s", got)
	}

	size := "L"
	r.Lines = []ReceiptLine{{LineNo: 1, ItemName: "Jacket", ItemDetails: "Hi-vis", Size: &size, Quantity: 2, UnitPriceCents: 4250, TotalCents: 8500, Currency: "EUR", ServicePeriodMonths: 12}}
	if got := DocumentHash(r); got != "5c51d56eb8bf6c944ac6b8eb72b6bfebc31a7b1c3aac0a8c03cd4327e5809059" {
		t.Errorf("DocumentHash with a line = %s", got)
	}
}
