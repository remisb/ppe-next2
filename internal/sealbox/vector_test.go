package sealbox

import (
	"encoding/hex"
	"testing"
)

// A value sealed by this package on 2026-11-28. Every sealed PIN and PUK,
// data key and secret in the database is in this format (version 1, nonce,
// ciphertext and tag), so it must always open.
func TestSealedVectorOpens(t *testing.T) {
	key, _ := ParseKey("1111111111111111111111111111111111111111111111111111111111111111")
	sealed, _ := hex.DecodeString("0143d051cab1267dcbe9a08025e0feca06177875ca2661e4ae3cb3950d9ed6dcd09b76dba4")
	box, err := New(key)
	if err != nil {
		t.Fatal(err)
	}
	got, err := box.Open(sealed, []byte("ppe.asset_sim_codes.v1|x"))
	if err != nil || string(got) != "PIN 1234" {
		t.Fatalf("Open = %q, %v", got, err)
	}
	if _, err := box.Open(sealed, []byte("ppe.asset_sim_codes.v1|y")); err == nil {
		t.Error("another context must not open it")
	}
}
