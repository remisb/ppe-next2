package document

import (
	"encoding/hex"
	"testing"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/sealbox"
)

// A person's data key as personnel.subject_keys holds it, sealed on
// 2026-11-28, and a value sealed under that data key: whatever implements
// the data keys must open both, or every identity document is lost.
func TestStoredDataKeyOpens(t *testing.T) {
	master, _ := sealbox.ParseKey("1111111111111111111111111111111111111111111111111111111111111111")
	ring, err := sealbox.NewKeyring(1, map[int16][]byte{1: master})
	if err != nil {
		t.Fatal(err)
	}
	k := Keys{Master: ring}
	emp := uuid.MustParse("22222222-3333-4444-5555-666666666666")
	sealedKey, _ := hex.DecodeString("0172e886e5f5617706a876175d0d7559fa1ad2450e53fc0f32095488330afa0a0de56f09f4ad72a90c9dfd145c49f15156222f267b2579205cbda516d7")
	payload, _ := hex.DecodeString("014c16a4b9a88c9c18b7f7d9219fe6054bd5d6beea34b839d9e05cbc7ef67776a1ee36ce70924695476a2f00617da61d3c")
	box, err := k.openDataKey(emp, sealedKey, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := box.Open(payload, []byte("ppe.test.v1")); err != nil || string(got) != "passport LT 12345678" {
		t.Fatalf("payload = %q, %v", got, err)
	}
	if _, err := k.openDataKey(uuid.New(), sealedKey, 1); err != ErrUnopenable {
		t.Errorf("another person's context = %v, want ErrUnopenable", err)
	}
}
