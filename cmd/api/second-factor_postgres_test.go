package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/domain/role"
	"github.com/remisb/ppe-next2/internal/domain/user"
	"github.com/remisb/ppe-next2/internal/platform/identitykeys"
)

// Against the database, as the API's role: an Administrator sets up an
// authenticator, whose secret is sealed under API_MFA_KEY (its key's id
// before it) for that user, with ten recovery codes; signs in again with a
// code, then with a recovery code; -rewrap mfa seals the secret again under
// a new key; and the reset command clears it all, ends the sign-ins, and
// records itself in the audit trail (no actor) and the security log.
func TestPostgresSecondFactor(t *testing.T) {
	api, owner := newPostgresAPI(t)
	ctx := context.Background()
	admin := api.admin.ID
	_, _, c := api.login(t, "admin@example.com", "password123", true)

	stored := func() (sealed, pending []byte, codes int) {
		t.Helper()
		err := owner.QueryRow(ctx, `SELECT sealed, pending_sealed, (SELECT count(*) FROM identity.recovery_codes WHERE user_id = $1 AND used_at IS NULL)
			FROM identity.totp WHERE user_id = $1`, admin).Scan(&sealed, &pending, &codes)
		if err != nil {
			t.Fatal(err)
		}
		return sealed, pending, codes
	}
	sealed, pending, codes := stored()
	if key, _, ok := identitykeys.Split(sealed); !ok || key != 1 || pending != nil || codes != 10 {
		t.Fatalf("stored: key %d, pending %x, %d recovery codes", key, pending, codes)
	}
	ring, err := identityKeys(testConfig(), nil)
	if err != nil {
		t.Fatal(err)
	}
	secret := api.mfa["admin@example.com"].secret
	if plain, err := ring.Open(ctx, identitykeys.TOTP, sealed, admin[:]); err != nil || !bytes.Equal(plain, secret) {
		t.Fatalf("the sealed secret opens to %x, %v", plain, err)
	}
	other := uuid.New()
	if _, err := ring.Open(ctx, identitykeys.TOTP, sealed, other[:]); err == nil {
		t.Error("the secret opens for another user")
	}

	// A code, then a recovery code.
	api.login(t, "admin@example.com", "password123", false)
	_, waiting := api.loginWaiting(t, "admin@example.com", "password123", false)
	if rec := api.send(t, "POST", "/api/v1/auth/totp", browserRequest{cookie: waiting.Value, origin: appOrigin, body: map[string]string{"recovery_code": api.mfa["admin@example.com"].recovery[0]}}); rec.Code != http.StatusOK {
		t.Fatalf("a recovery code = %d %s", rec.Code, rec.Body)
	}
	if _, _, codes := stored(); codes != 9 {
		t.Errorf("%d recovery codes left, want 9", codes)
	}

	// -rewrap mfa: key 2 current, key 1 among the previous ones.
	cfg := testConfig()
	cfg.MFAKey, cfg.MFAKeyID, cfg.MFAPreviousKeys, cfg.Rewrap = strings.Repeat("9a", 32), 2, "1:"+testMFAKey, "mfa"
	var out bytes.Buffer
	if err := rewrapKeys(ctx, cfg, owner, nil, &out); err != nil {
		t.Fatalf("rewrap: %v (%s)", err, out.String())
	}
	var res map[string]struct {
		Key      int16 `json:"key"`
		Resealed int   `json:"resealed"`
	}
	if err := json.Unmarshal(out.Bytes(), &res); err != nil || res["identity.totp.sealed"].Resealed != 1 || res["identity.totp.sealed"].Key != 2 {
		t.Fatalf("rewrap = %s", out.String())
	}
	sealed, _, _ = stored()
	next, err := identityKeys(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if key, _, _ := identitykeys.Split(sealed); key != 2 {
		t.Errorf("after the rewrap the secret is under key %d", key)
	}
	if plain, err := next.Open(ctx, identitykeys.TOTP, sealed, admin[:]); err != nil || !bytes.Equal(plain, secret) {
		t.Errorf("after the rewrap it opens to %x, %v", plain, err)
	}
	out.Reset()
	if err := rewrapKeys(ctx, cfg, owner, nil, &out); err != nil || !strings.Contains(out.String(), `"resealed":0`) {
		t.Errorf("a second rewrap = %s, %v", out.String(), err)
	}

	// The reset command.
	out.Reset()
	if err := resetSecondFactor(ctx, api.svc.users, "admin@example.com", &out); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := owner.QueryRow(ctx, `SELECT (SELECT count(*) FROM identity.totp WHERE user_id = $1) + (SELECT count(*) FROM identity.recovery_codes WHERE user_id = $1)`, admin).Scan(&left); err != nil || left != 0 {
		t.Errorf("left after the reset: %d, %v", left, err)
	}
	if api.signedIn(t, c) {
		t.Error("the reset left a sign-in live")
	}
	var actor *uuid.UUID
	if err := owner.QueryRow(ctx, `SELECT actor_user_id FROM audit_events WHERE event = $1 AND entity_id = $2 AND after IS NULL`, user.EventSecondFactorReset, admin).Scan(&actor); err != nil || actor != nil {
		t.Errorf("audit: actor %v, %v", actor, err)
	}
	var resetActor *uuid.UUID
	if err := owner.QueryRow(ctx, `SELECT actor_user_id FROM identity.auth_events WHERE kind = 'mfa_reset' AND user_id = $1`, admin).Scan(&resetActor); err != nil || resetActor != nil {
		t.Errorf("security log: actor %v, %v", resetActor, err)
	}
	// The next sign-in sets up a new authenticator.
	delete(api.mfa, "admin@example.com")
	if next, _ := api.loginWaiting(t, "admin@example.com", "password123", false); next != "enroll_totp" {
		t.Errorf("next = %q", next)
	}
}

// Against the database, an Administrator's reset on the Users screen
// (A12-5c): the user JSON's second_factor goes from true to false, the rows
// go, and the audit event and the security log name the administrator.
func TestPostgresResetSecondFactorByAdministrator(t *testing.T) {
	api, owner := newPostgresAPI(t)
	ctx := context.Background()
	admin := api.admin.ID
	api.login(t, "admin@example.com", "password123", false)
	ada, session := api.userWith(t, role.KeyAdmin)
	get := func() bool {
		t.Helper()
		rec := api.do(t, "GET", "/api/v1/users/"+admin.String(), session, nil)
		return decode[user.User](t, rec.Body.Bytes()).SecondFactor
	}
	if !get() {
		t.Fatal("before: second_factor false")
	}
	if rec := api.do(t, "DELETE", "/api/v1/users/"+admin.String()+"/second-factor", session, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("reset = %d %s", rec.Code, rec.Body)
	}
	if get() {
		t.Error("after: second_factor true")
	}
	var left int
	if err := owner.QueryRow(ctx, `SELECT (SELECT count(*) FROM identity.totp WHERE user_id = $1) + (SELECT count(*) FROM identity.recovery_codes WHERE user_id = $1)`, admin).Scan(&left); err != nil || left != 0 {
		t.Errorf("left: %d, %v", left, err)
	}
	var actor, logActor *uuid.UUID
	if err := owner.QueryRow(ctx, `SELECT actor_user_id FROM audit_events WHERE event = $1 AND entity_id = $2`, user.EventSecondFactorReset, admin).Scan(&actor); err != nil || actor == nil || *actor != ada.ID {
		t.Errorf("audit actor %v, %v", actor, err)
	}
	if err := owner.QueryRow(ctx, `SELECT actor_user_id FROM identity.auth_events WHERE kind = 'mfa_reset' AND user_id = $1`, admin).Scan(&logActor); err != nil || logActor == nil || *logActor != ada.ID {
		t.Errorf("security log actor %v, %v", logActor, err)
	}
}
