package document

import (
	"bytes"
	"encoding/hex"
	"testing"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/sealbox"
)

// A person's data key as vault.person_keys holds it, sealed on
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

// A document's fields and a copy as Personnel files sealed them, under the
// person's data key above, each bound to its own row: A16 moves these bytes
// into the Document Vault unchanged (ADR 0010), so the vault must open them
// with the same contexts.
func TestStoredFieldsAndCopyOpen(t *testing.T) {
	master, _ := sealbox.ParseKey("1111111111111111111111111111111111111111111111111111111111111111")
	ring, err := sealbox.NewKeyring(1, map[int16][]byte{1: master})
	if err != nil {
		t.Fatal(err)
	}
	emp := uuid.MustParse("22222222-3333-4444-5555-666666666666")
	sealedKey, _ := hex.DecodeString("0172e886e5f5617706a876175d0d7559fa1ad2450e53fc0f32095488330afa0a0de56f09f4ad72a90c9dfd145c49f15156222f267b2579205cbda516d7")
	box, err := Keys{Master: ring}.openDataKey(emp, sealedKey, 1)
	if err != nil {
		t.Fatal(err)
	}
	doc := uuid.MustParse("33333333-4444-5555-6666-777777777777")
	cp := uuid.MustParse("44444444-5555-6666-7777-888888888888")
	fields, _ := hex.DecodeString("016f2322b9e474bbbef137f97ac7f85b6d78b19b9c10c462dadd1d5c94ddee14c9e7b09ae161f79cd424dfb830795f64827b6ca80d816935715cea65615b8ea0b98d1179e4e3c7")
	copied, _ := hex.DecodeString("018664d7450e73ce0f096b78bed0d9ce30f5ae00002cfbf28669b65f50da7e07492135c24d84076791bb9903c753d93117072c8309e4")
	if got, err := box.Open(fields, documentContext(doc)); err != nil || string(got) != `{"number":"91234567","surname":"PAVYZDYS"}` {
		t.Errorf("fields = %q, %v", got, err)
	}
	if got, err := box.Open(copied, copyContext(cp)); err != nil || string(got) != "\xff\xd8\xff\xe0 a JPEG's first bytes" {
		t.Errorf("copy = %q, %v", got, err)
	}
	// Each opens only in its own row.
	if _, err := box.Open(fields, documentContext(cp)); err == nil {
		t.Error("the fields opened in another document's context")
	}
	if _, err := box.Open(copied, copyContext(doc)); err == nil {
		t.Error("the copy opened in another copy's context")
	}
	for name, got := range map[string][]byte{
		"subject key": subjectKeyContext(emp), "document": documentContext(doc), "copy": copyContext(cp),
	} {
		want := map[string]string{
			"subject key": "ppe.personnel.subject_key.v1|22222222-3333-4444-5555-666666666666",
			"document":    "ppe.personnel.document.v1|33333333-4444-5555-6666-777777777777",
			"copy":        "ppe.personnel.copy.v1|44444444-5555-6666-7777-888888888888",
		}[name]
		if string(got) != want {
			t.Errorf("%s context = %q, want %q", name, got, want)
		}
	}
}

// The blind indexes as vault.blind_indexes holds them (personnel.identity_documents.number_index and
// personnel.subjects.personal_index before 0086): HMAC-SHA256 under the index
// key (here 32 bytes of 0x22), checked with openssl. A16 keeps them, so a
// document saved before the move is still found by its number afterwards.
func TestBlindIndexVectors(t *testing.T) {
	k := Keys{Index: bytes.Repeat([]byte{0x22}, sealbox.KeySize)}
	if got := hex.EncodeToString(k.numberIndex("LTU", "91234567")); got != "6de37b7c5dcbca3a38434bf9aa6ee527cb7433c1e1f5c2f105a30321175d07c8" {
		t.Errorf("number index = %s", got)
	}
	if got := hex.EncodeToString(k.personalIndex("33309240064")); got != "2edae137d5517a9e331e362bec479599dea35cd2efda67a870f131c831976df5" {
		t.Errorf("personal code index = %s", got)
	}
}
