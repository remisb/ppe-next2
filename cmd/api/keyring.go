package main

import (
	"bytes"
	"fmt"
	"math"
	"strings"

	"github.com/remisb/ppe-next2/internal/sealbox"
)

// sealingKey is one of the API's sealing keyrings as configured: the key
// (64 hex characters) named name, its id (name + "_ID") and the previous keys
// that still open ("…_PREVIOUS_KEYS": "id:hex,…"). Every sealing key is read
// and checked the same way; they differ only in whether one is required.
type sealingKey struct {
	name     string // API_VAULT_KEY
	value    string
	id       int
	previous string
	// required: the key must be set. An optional one that is not set (nor
	// its previous keys) is off, and keyring is nil.
	required bool
}

func (k sealingKey) idName() string { return k.name + "_ID" }

func (k sealingKey) previousName() string {
	return strings.TrimSuffix(k.name, "_KEY") + "_PREVIOUS_KEYS"
}

// off: optional and not set at all.
func (k sealingKey) off() bool { return !k.required && k.value == "" && k.previous == "" }

// errors checks the key, its id and its previous keys; none when off. Reuse
// across keys is keyReuseErrors'.
func (k sealingKey) errors() []error {
	if k.off() {
		return nil
	}
	var errs []error
	key, err := sealbox.ParseKey(k.value)
	if err != nil {
		errs = append(errs, fmt.Errorf("%s %w", k.name, err))
	}
	if k.id < 1 || k.id > math.MaxInt16 {
		errs = append(errs, fmt.Errorf("%s must be from 1 to %d", k.idName(), math.MaxInt16))
	}
	previous, err := sealbox.ParseKeys(k.previous)
	if err != nil {
		return append(errs, fmt.Errorf("%s %w", k.previousName(), err))
	}
	for id, p := range previous {
		if int(id) == k.id {
			errs = append(errs, fmt.Errorf("%s has key %d, which is %s: a previous key needs an id of its own", k.previousName(), id, k.idName()))
		}
		if key != nil && bytes.Equal(p, key) {
			errs = append(errs, fmt.Errorf("%s key %d is %s", k.previousName(), id, k.name))
		}
	}
	return errs
}

// keyring seals under the key as its id and opens under it and the previous
// keys; nil when an optional key is not set. validate has checked it.
func (k sealingKey) keyring() (*sealbox.Keyring, error) {
	if !k.required && k.value == "" {
		return nil, nil
	}
	key, err := sealbox.ParseKey(k.value)
	if err != nil {
		return nil, fmt.Errorf("%s %w", k.name, err)
	}
	keys, err := sealbox.ParseKeys(k.previous)
	if err != nil {
		return nil, fmt.Errorf("%s %w", k.previousName(), err)
	}
	keys[int16(k.id)] = key
	return sealbox.NewKeyring(int16(k.id), keys)
}

func (c config) simCodesKey() sealingKey {
	return sealingKey{name: "API_SIM_CODES_KEY", value: c.SIMCodesKey, id: c.SIMCodesKeyID, previous: c.SIMCodesPreviousKeys, required: true}
}

// personnelKey is Personnel files' master key: required once any of their
// keys is set (both or neither, with API_PERSONNEL_INDEX_KEY).
func (c config) personnelKey() sealingKey {
	return sealingKey{
		name: "API_PERSONNEL_KEY", value: c.PersonnelKey, id: c.PersonnelKeyID, previous: c.PersonnelPreviousKeys,
		required: c.PersonnelKey != "" || c.PersonnelIndexKey != "" || c.PersonnelPreviousKeys != "",
	}
}

func (c config) vaultKey() sealingKey {
	return sealingKey{name: "API_VAULT_KEY", value: c.VaultKey, id: c.VaultKeyID, previous: c.VaultPreviousKeys}
}

func (c config) secretsKey() sealingKey {
	return sealingKey{name: "API_SECRETS_KEY", value: c.SecretsKey, id: c.SecretsKeyID, previous: c.SecretsPreviousKeys}
}

// mfaKey seals the authenticator's secret (identity.totp, A12-5b): required.
func (c config) mfaKey() sealingKey {
	return sealingKey{name: "API_MFA_KEY", value: c.MFAKey, id: c.MFAKeyID, previous: c.MFAPreviousKeys, required: true}
}

// sealingKeys are every sealing keyring the API configures.
func (c config) sealingKeys() []sealingKey {
	return []sealingKey{c.simCodesKey(), c.personnelKey(), c.vaultKey(), c.secretsKey(), c.mfaKey()}
}

// secretValue is one configured secret for keyReuseErrors: its name, its
// text, and its bytes when it is a hex key.
type secretValue struct {
	name    string
	purpose string
	raw     string
	key     []byte
}

func (a secretValue) same(b secretValue) bool {
	return a.raw != "" && a.raw == b.raw || a.key != nil && b.key != nil && bytes.Equal(a.key, b.key)
}

// keyReuseErrors refuses one secret used for two purposes: API_JWT_SECRET,
// API_AUTH_KEY, every sealing key and its previous keys, and the personnel
// index key. Hex keys are compared by their bytes, so the same key in
// capitals is the same key. A key against its own previous keys is
// sealingKey.errors'.
func (c config) keyReuseErrors() []error {
	var all []secretValue
	add := func(name, purpose, raw string, hexKey bool) {
		if raw == "" {
			return
		}
		v := secretValue{name: name, purpose: purpose, raw: raw}
		if hexKey {
			v.key, _ = sealbox.ParseKey(raw)
		}
		all = append(all, v)
	}
	add("API_JWT_SECRET", "jwt", c.JWTSecret, false)
	add("API_AUTH_KEY", "auth", c.AuthKey, false)
	for _, k := range c.sealingKeys() {
		add(k.name, k.name, k.value, true)
		previous, _ := sealbox.ParseKeys(k.previous)
		for id, p := range previous {
			all = append(all, secretValue{name: fmt.Sprintf("%s key %d", k.previousName(), id), purpose: k.name, key: p})
		}
	}
	add("API_PERSONNEL_INDEX_KEY", "personnel_index", c.PersonnelIndexKey, true)

	var errs []error
	for i, a := range all {
		for _, b := range all[i+1:] {
			if a.purpose != b.purpose && a.same(b) {
				errs = append(errs, fmt.Errorf("%s must not be %s", b.name, a.name))
			}
		}
	}
	return errs
}

// rewrapPurposes are what -rewrap takes, one per sealing key.
var rewrapPurposes = []string{"sim_codes", "personnel", "vault", "secrets", "mfa"}

// rewrapKey is the sealing key -rewrap names; false for another word.
func (c config) rewrapKey() (sealingKey, bool) {
	switch c.Rewrap {
	case "sim_codes":
		return c.simCodesKey(), true
	case "personnel":
		k := c.personnelKey()
		k.required = true
		return k, true
	case "vault":
		k := c.vaultKey()
		k.required = true
		return k, true
	case "secrets":
		k := c.secretsKey()
		k.required = true
		return k, true
	case "mfa":
		return c.mfaKey(), true
	}
	return sealingKey{}, false
}
