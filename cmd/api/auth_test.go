package main

import (
	"testing"

	"github.com/remisb/ppe-next2/internal/sealbox"
)

// testSecret is the tests' API_AUTH_KEY (testConfig), and a legacy
// API_JWT_SECRET in the configuration tests.
const testSecret = "test-secret-test-secret-test-secret-0123"

// testCodesKey seals the tests' SIM codes (API_SIM_CODES_KEY).
const testCodesKey = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func testCodes(t *testing.T) *sealbox.Keyring {
	t.Helper()
	keys, err := simCodesKeyring(config{SIMCodesKey: testCodesKey, SIMCodesKeyID: 1})
	if err != nil {
		t.Fatal(err)
	}
	return keys
}
