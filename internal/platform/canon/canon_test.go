package canon

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"
)

type sample struct {
	B string            `json:"b"`
	A string            `json:"a"`
	M map[string]string `json:"m"`
	T time.Time         `json:"t"`
}

// The encoding the records were hashed with: fields in declaration order (b
// before a), map keys sorted, <, & and U+2028 escaped, no newline.
func TestEncoding(t *testing.T) {
	v := sample{B: "<&>", A: "x\u2028y", M: map[string]string{"z": "1", "a": "2"}, T: time.Date(2026, 11, 28, 1, 2, 3, 4, time.UTC)}
	raw, h, err := Encode(v)
	want := `{"b":"\u003c\u0026\u003e","a":"x\u2028y","m":{"a":"2","z":"1"},"t":"2026-11-28T01:02:03.000000004Z"}`
	if err != nil || string(raw) != want {
		t.Fatalf("Encode = %s, %v\nwant %s", raw, err, want)
	}
	sum := sha256.Sum256([]byte(want))
	if h != hex.EncodeToString(sum[:]) {
		t.Errorf("hash %s", h)
	}
	if h2, _ := Hash(v); h2 != h {
		t.Errorf("Hash %s, Encode %s", h2, h)
	}
	if _, _, err := Encode(func() {}); err == nil {
		t.Error("a value JSON cannot hold must be an error")
	}
}
