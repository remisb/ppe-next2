package main

import (
	"strings"
	"testing"
)

// keyErrors is everything validate says about key k in c: its own checks and
// any reuse across keys.
func keyErrors(c config, k sealingKey) []error { return append(k.errors(), c.keyReuseErrors()...) }

// One secret may serve one purpose. Hex keys are compared by their bytes, and
// previous keys count, so a key reused in capitals or kept as another key's
// previous key is refused; pairs the per-key checks used to miss (the secrets
// key against the vault key) are refused too.
func TestKeyReuse(t *testing.T) {
	base := config{
		JWTSecret: strings.Repeat("s", 32), SIMCodesKey: strings.Repeat("ab", 32), SIMCodesKeyID: 1,
		PersonnelKey: strings.Repeat("01", 32), PersonnelIndexKey: strings.Repeat("02", 32), PersonnelKeyID: 1,
		VaultKey: strings.Repeat("03", 32), VaultKeyID: 1, SecretsKey: strings.Repeat("04", 32), SecretsKeyID: 1,
		MFAKey: strings.Repeat("05", 32), MFAKeyID: 1,
		AuthKey: strings.Repeat("z", 40),
	}
	if errs := base.keyReuseErrors(); len(errs) != 0 {
		t.Fatalf("distinct keys: %v", errs)
	}
	for name, change := range map[string]func(c *config){
		"SIM codes key is the JWT secret":         func(c *config) { c.SIMCodesKey = c.JWTSecret },
		"auth key is the JWT secret":              func(c *config) { c.AuthKey = c.JWTSecret },
		"secrets key is the vault key":            func(c *config) { c.SecretsKey = c.VaultKey },
		"vault key is the SIM key in capitals":    func(c *config) { c.VaultKey = strings.ToUpper(c.SIMCodesKey) },
		"index key is the personnel key":          func(c *config) { c.PersonnelIndexKey = c.PersonnelKey },
		"a vault previous key is the secrets key": func(c *config) { c.VaultPreviousKeys = "2:" + c.SecretsKey },
		"MFA key is the vault key":                func(c *config) { c.MFAKey = c.VaultKey },
	} {
		c := base
		change(&c)
		if errs := c.keyReuseErrors(); len(errs) == 0 {
			t.Errorf("%s: no error", name)
		}
		if err := c.validate(); err == nil || !strings.Contains(err.Error(), "must not be") {
			t.Errorf("%s: validate = %v", name, err)
		}
	}
	// A key and its own previous keys are sealingKey.errors' to judge.
	c := base
	c.VaultPreviousKeys = "2:" + c.VaultKey
	if errs := c.keyReuseErrors(); len(errs) != 0 {
		t.Errorf("own previous key counted as reuse: %v", errs)
	}
	if errs := c.vaultKey().errors(); len(errs) == 0 {
		t.Error("own previous key equal to the key: no error")
	}
}

// Each sealing key's env names follow its key's.
func TestSealingKeyNames(t *testing.T) {
	for _, k := range (config{}).sealingKeys() {
		want := map[string][2]string{
			"API_SIM_CODES_KEY": {"API_SIM_CODES_KEY_ID", "API_SIM_CODES_PREVIOUS_KEYS"},
			"API_PERSONNEL_KEY": {"API_PERSONNEL_KEY_ID", "API_PERSONNEL_PREVIOUS_KEYS"},
			"API_VAULT_KEY":     {"API_VAULT_KEY_ID", "API_VAULT_PREVIOUS_KEYS"},
			"API_SECRETS_KEY":   {"API_SECRETS_KEY_ID", "API_SECRETS_PREVIOUS_KEYS"},
			"API_MFA_KEY":       {"API_MFA_KEY_ID", "API_MFA_PREVIOUS_KEYS"},
		}[k.name]
		if k.idName() != want[0] || k.previousName() != want[1] {
			t.Errorf("%s: %s, %s", k.name, k.idName(), k.previousName())
		}
	}
}
