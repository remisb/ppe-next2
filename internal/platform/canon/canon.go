// Package canon is the one way PPE hashes a record it keeps or seals: an
// Items Given Record, an assignment form, a template body, a generated
// document. The hash is the lowercase hex SHA-256 of encoding/json's
// json.Marshal of the value.
//
// The encoding is part of stored data (order_confirmations.document_hash,
// asset_assignments.document_hash, vault.template_versions.body_sha256,
// vault.versions.document_hash). Never change it: json.Marshal, not an
// Encoder (no trailing newline, HTML escaped), struct fields in declaration
// order, map keys sorted. Pass the typed value, never a map built from it,
// which would reorder the fields.
package canon

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// Encode is v's canonical JSON and its hash.
func Encode(v any) ([]byte, string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(b)
	return b, hex.EncodeToString(sum[:]), nil
}

// Hash is v's hash: the lowercase hex SHA-256 of its canonical JSON.
func Hash(v any) (string, error) {
	_, h, err := Encode(v)
	return h, err
}
