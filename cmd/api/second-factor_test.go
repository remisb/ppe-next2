package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // RFC 6238, as authenticator apps compute codes
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/remisb/foundation/identity"

	"github.com/remisb/ppe-next2/internal/domain/role"
	"github.com/remisb/ppe-next2/internal/domain/user"
)

// testAuthenticator is an authenticator app set up in a test: its secret,
// the last step a code of it was given for (each is taken once), and the
// recovery codes not used yet.
type testAuthenticator struct {
	secret   []byte
	last     int64
	recovery []string
}

// hotp is RFC 4226's code for secret at counter, as an authenticator app
// shows it (RFC 6238: the counter is the 30-second step).
func hotp(secret []byte, counter int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(counter)) //nolint:gosec // steps are positive
	m := hmac.New(sha1.New, secret)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[off:off+4])&0x7fffffff)%1_000_000)
}

// code is a code not given before, for now or the next step (identity takes
// one step of drift); "" when both are used, and a recovery code must do.
func (m *testAuthenticator) code(now time.Time) string {
	step := max(now.Unix()/30, m.last+1)
	if step > now.Unix()/30+1 {
		return ""
	}
	m.last = step
	return hotp(m.secret, step)
}

func secretOf(t *testing.T, b32 string) []byte {
	t.Helper()
	b, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(b32)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// secondFactor finishes the waiting sign-in raw holds for email, as the
// sign-in screen does: next is login's (enroll_totp sets an authenticator
// up, kept in a.mfa; totp gives its code, or a recovery code when the steps
// are used). It returns the finished sign-in's cookie.
func (a *testAPI) secondFactor(t *testing.T, email, raw, next string) *http.Cookie {
	t.Helper()
	if a.mfa == nil {
		a.mfa = map[string]*testAuthenticator{}
	}
	email = strings.ToLower(email)
	var rec *httptest.ResponseRecorder
	switch next {
	case identity.NextEnrollTOTP:
		e := a.send(t, "POST", "/api/v1/auth/totp/enroll", browserRequest{cookie: raw, origin: appOrigin})
		if e.Code != http.StatusOK {
			t.Fatalf("enroll = %d %s", e.Code, e.Body)
		}
		m := &testAuthenticator{secret: secretOf(t, decode[enrollResponse](t, e.Body.Bytes()).Secret)}
		rec = a.send(t, "POST", "/api/v1/auth/totp/confirm", browserRequest{cookie: raw, origin: appOrigin, body: map[string]string{"code": m.code(time.Now())}})
		if rec.Code != http.StatusOK {
			t.Fatalf("confirm = %d %s", rec.Code, rec.Body)
		}
		m.recovery = decode[confirmResponse](t, rec.Body.Bytes()).RecoveryCodes
		a.mfa[email] = m
	case identity.NextTOTP:
		m := a.mfa[email]
		if m == nil {
			t.Fatalf("%s has an authenticator this test did not set up", email)
		}
		body := map[string]string{"code": m.code(time.Now())}
		if body["code"] == "" {
			body = map[string]string{"recovery_code": m.recovery[0]}
			m.recovery = m.recovery[1:]
		}
		rec = a.send(t, "POST", "/api/v1/auth/totp", browserRequest{cookie: raw, origin: appOrigin, body: body})
		if rec.Code != http.StatusOK {
			t.Fatalf("totp = %d %s", rec.Code, rec.Body)
		}
	default:
		t.Fatalf("next = %q", next)
	}
	c := sessionCookieOf(rec)
	if c == nil {
		t.Fatal("no cookie after the second factor")
	}
	return c
}

// loginWaiting is a login of email's that the app says can take the second
// factor: the answer and the waiting sign-in's cookie.
func (a *testAPI) loginWaiting(t *testing.T, email, password string, keep bool) (string, *http.Cookie) {
	t.Helper()
	rec := a.send(t, "POST", "/api/v1/auth/login", browserRequest{origin: appOrigin, body: map[string]any{"email": email, "password": password, "keep_signed_in": keep, "second_factor": true}})
	if rec.Code != http.StatusOK {
		t.Fatalf("login = %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), `"user"`) {
		t.Fatalf("login answered the user before the second factor: %s", rec.Body)
	}
	c := sessionCookieOf(rec)
	if c == nil {
		t.Fatal("no cookie for the waiting sign-in")
	}
	return decode[nextResponse](t, rec.Body.Bytes()).Next, c
}

// An Administrator signs in with a second factor: login answers what comes
// next and a cookie that ends with the browser and reaches nothing but the
// code steps; the authenticator is set up (a QR code, the secret, then a
// code and ten recovery codes), and later sign-ins ask its code or a
// recovery code, each taken once. The security log records each step.
func TestSecondFactorSignIn(t *testing.T) {
	api := newTestAPI(t)
	next, c := api.loginWaiting(t, "admin@example.com", "password123", true)
	if next != identity.NextEnrollTOTP {
		t.Fatalf("next = %q", next)
	}
	if c.MaxAge != 0 || !c.Expires.IsZero() || !c.HttpOnly || !c.Secure {
		t.Errorf("waiting cookie = %+v, want a browser-session, HttpOnly, Secure one", c)
	}
	for _, path := range []string{"/api/v1/auth/session", "/api/v1/users/me"} {
		if rec := api.send(t, "GET", path, browserRequest{cookie: c.Value}); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s while waiting = %d, want 401", path, rec.Code)
		}
	}
	if rec := api.send(t, "POST", "/api/v1/auth/totp", browserRequest{cookie: c.Value, origin: appOrigin, body: map[string]string{"code": "123456"}}); rec.Code != http.StatusConflict {
		t.Errorf("a code before any authenticator = %d %s, want 409", rec.Code, rec.Body)
	}
	e := api.send(t, "POST", "/api/v1/auth/totp/enroll", browserRequest{cookie: c.Value, origin: appOrigin})
	if e.Code != http.StatusOK || e.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("enroll = %d %s", e.Code, e.Body)
	}
	en := decode[enrollResponse](t, e.Body.Bytes())
	if !strings.HasPrefix(en.QRSVG, "<svg") || !strings.HasPrefix(en.URI, "otpauth://totp/PPE:admin@example.com?") || en.Secret == "" {
		t.Errorf("enroll = %+v", en)
	}
	m := &testAuthenticator{secret: secretOf(t, en.Secret)}
	wrong := api.send(t, "POST", "/api/v1/auth/totp/confirm", browserRequest{cookie: c.Value, origin: appOrigin, body: map[string]string{"code": "000000"}})
	if wrong.Code != http.StatusBadRequest || !strings.Contains(wrong.Body.String(), "identity.wrong_code") {
		t.Errorf("a wrong code = %d %s, want 400 identity.wrong_code", wrong.Code, wrong.Body)
	}
	rec := api.send(t, "POST", "/api/v1/auth/totp/confirm", browserRequest{cookie: c.Value, origin: appOrigin, body: map[string]string{"code": m.code(time.Now())}})
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("confirm = %d %s", rec.Code, rec.Body)
	}
	got := decode[confirmResponse](t, rec.Body.Bytes())
	if got.User.Email != "admin@example.com" || len(got.RecoveryCodes) != 10 {
		t.Fatalf("confirm = %+v", got)
	}
	m.recovery = got.RecoveryCodes
	signed := sessionCookieOf(rec)
	if signed == nil || signed.Value == c.Value || signed.MaxAge <= 0 {
		t.Fatalf("signed-in cookie = %+v: a new token, kept signed in", signed)
	}
	if !api.signedIn(t, signed) || api.signedIn(t, c) {
		t.Error("the new cookie signs in and the waiting one no longer")
	}
	// Signed in: the code steps take no finished sign-in.
	for _, path := range []string{"/api/v1/auth/totp", "/api/v1/auth/totp/enroll", "/api/v1/auth/totp/confirm"} {
		if rec := api.send(t, "POST", path, browserRequest{cookie: signed.Value, origin: appOrigin, body: map[string]string{}}); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s signed in = %d, want 401", path, rec.Code)
		}
		if rec := api.send(t, "POST", path, browserRequest{origin: appOrigin, body: map[string]string{}}); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s without a cookie = %d, want 401", path, rec.Code)
		}
	}

	// The next sign-in asks the code; another sign-in, a recovery code.
	next, c = api.loginWaiting(t, "admin@example.com", "password123", false)
	if next != identity.NextTOTP {
		t.Fatalf("next = %q", next)
	}
	if rec := api.send(t, "POST", "/api/v1/auth/totp/enroll", browserRequest{cookie: c.Value, origin: appOrigin}); rec.Code != http.StatusForbidden {
		t.Errorf("replacing the authenticator while signing in = %d, want 403", rec.Code)
	}
	rec = api.send(t, "POST", "/api/v1/auth/totp", browserRequest{cookie: c.Value, origin: appOrigin, body: map[string]string{"code": m.code(time.Now())}})
	if rec.Code != http.StatusOK || decode[loginResponse](t, rec.Body.Bytes()).User.Email != "admin@example.com" {
		t.Fatalf("totp = %d %s", rec.Code, rec.Body)
	}
	if s := sessionCookieOf(rec); s == nil || s.MaxAge != 0 || !api.signedIn(t, s) {
		t.Errorf("without Keep me signed in the cookie ends with the browser: %+v", s)
	}
	_, c = api.loginWaiting(t, "admin@example.com", "password123", false)
	rec = api.send(t, "POST", "/api/v1/auth/totp", browserRequest{cookie: c.Value, origin: appOrigin, body: map[string]string{"recovery_code": strings.ToUpper(m.recovery[0])}})
	if rec.Code != http.StatusOK {
		t.Fatalf("a recovery code = %d %s", rec.Code, rec.Body)
	}
	_, c = api.loginWaiting(t, "admin@example.com", "password123", false)
	if rec := api.send(t, "POST", "/api/v1/auth/totp", browserRequest{cookie: c.Value, origin: appOrigin, body: map[string]string{"recovery_code": m.recovery[0]}}); rec.Code != http.StatusBadRequest {
		t.Errorf("a recovery code again = %d, want 400", rec.Code)
	}
	want := []string{
		"sign_in:mfa_pending", "mfa_failed", "mfa_enrolled", "sign_in:otp",
		"sign_in:mfa_pending", "sign_in:otp",
		"sign_in:mfa_pending", "recovery_code_used", "sign_in:recovery",
		"sign_in:mfa_pending", "mfa_failed",
	}
	if got := api.kinds(t); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("security log = %v\nwant %v", got, want)
	}
}

// An app built before A12-5b sends no second_factor: a sign-in needing one
// is refused with what to do, and the waiting sign-in it began is ended.
// Someone whose roles need none is not asked.
func TestSecondFactorOptIn(t *testing.T) {
	api := newTestAPI(t)
	rec := api.send(t, "POST", "/api/v1/auth/login", browserRequest{origin: appOrigin, body: map[string]any{"email": "admin@example.com", "password": "password123"}})
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "auth.second_factor_required") || sessionCookieOf(rec) != nil {
		t.Errorf("an old app = %d %s, want 403 auth.second_factor_required and no cookie", rec.Code, rec.Body)
	}
	if got := api.kinds(t); strings.Join(got, " ") != "sign_in:mfa_pending signed_out" {
		t.Errorf("security log = %v", got)
	}
	ctx := context.Background()
	if _, err := api.svc.users.Create(ctx, user.CreateParams{Email: "emma@example.com", Name: "Emma", Password: "password123", RoleIDs: []uuid.UUID{role.EmployeeID}}, api.admin.ID); err != nil {
		t.Fatal(err)
	}
	for _, opt := range []bool{false, true} {
		rec := api.send(t, "POST", "/api/v1/auth/login", browserRequest{origin: appOrigin, body: map[string]any{"email": "emma@example.com", "password": "password123", "second_factor": opt}})
		if rec.Code != http.StatusOK || decode[loginResponse](t, rec.Body.Bytes()).User.Email != "emma@example.com" {
			t.Errorf("an Employee, second_factor %v = %d %s", opt, rec.Code, rec.Body)
		}
	}
}

// A second factor follows the permissions a user holds, not a role's name:
// a custom role holding one of role.SecondFactorPermissions asks for it.
func TestSecondFactorByPermission(t *testing.T) {
	ctx := context.Background()
	for _, p := range role.SecondFactorPermissions {
		api := newTestAPI(t)
		u, err := api.svc.users.Create(ctx, user.CreateParams{Email: "custom@example.com", Name: "Custom", Password: "password123", RoleIDs: []uuid.UUID{role.EmployeeID}}, api.admin.ID)
		if err != nil {
			t.Fatal(err)
		}
		api.grantExactly(t, u, string(role.CatalogueManage), string(p))
		if next, _ := api.loginWaiting(t, u.Email, "password123", false); next != identity.NextEnrollTOTP {
			t.Errorf("%s: next = %q", p, next)
		}
	}
}

// Five wrong codes end the waiting sign-in: the next is a 401, and the
// password must be entered again. Another site's request is refused.
func TestSecondFactorWrongCodesEndTheSignIn(t *testing.T) {
	api := newTestAPI(t)
	_, c := api.loginWaiting(t, "admin@example.com", "password123", false)
	if rec := api.send(t, "POST", "/api/v1/auth/totp/enroll", browserRequest{cookie: c.Value, origin: "https://evil.example"}); rec.Code != http.StatusForbidden {
		t.Errorf("another site = %d, want 403", rec.Code)
	}
	if rec := api.send(t, "POST", "/api/v1/auth/totp/enroll", browserRequest{cookie: c.Value, origin: appOrigin}); rec.Code != http.StatusOK {
		t.Fatalf("enroll = %d %s", rec.Code, rec.Body)
	}
	for i := range 5 {
		if rec := api.send(t, "POST", "/api/v1/auth/totp/confirm", browserRequest{cookie: c.Value, origin: appOrigin, body: map[string]string{"code": "000000"}}); rec.Code != http.StatusBadRequest {
			t.Fatalf("wrong code %d = %d %s", i+1, rec.Code, rec.Body)
		}
	}
	if rec := api.send(t, "POST", "/api/v1/auth/totp/confirm", browserRequest{cookie: c.Value, origin: appOrigin, body: map[string]string{"code": "000000"}}); rec.Code != http.StatusUnauthorized {
		t.Errorf("after five = %d, want 401", rec.Code)
	}
}

// The reset command clears an authenticator: the person's sign-ins end and
// the next one sets up a new authenticator; with none it says so.
func TestResetSecondFactorCommand(t *testing.T) {
	api := newTestAPI(t)
	_, _, c := api.login(t, "admin@example.com", "password123", true)
	var out strings.Builder
	if err := resetSecondFactor(context.Background(), api.svc.users, "ADMIN@example.com", &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "admin@example.com") || api.signedIn(t, c) {
		t.Errorf("out = %q; still signed in: %v", out.String(), api.signedIn(t, c))
	}
	if next, _ := api.loginWaiting(t, "admin@example.com", "password123", false); next != identity.NextEnrollTOTP {
		t.Errorf("next = %q", next)
	}
	if err := resetSecondFactor(context.Background(), api.svc.users, "admin@example.com", &out); err == nil || !strings.Contains(err.Error(), "no authenticator") {
		t.Errorf("nothing to reset: %v", err)
	}
	if err := resetSecondFactor(context.Background(), api.svc.users, "ghost@example.com", &out); err == nil || !strings.Contains(err.Error(), "no user") {
		t.Errorf("no such user: %v", err)
	}
	if got := api.kinds(t); !strings.Contains(strings.Join(got, " "), "mfa_reset") {
		t.Errorf("security log = %v", got)
	}
}

// Confirm your password for someone with an authenticator takes its code
// (identity's StepUp): the password alone is a 403 auth.step_up_required,
// which the app answers by asking for the code; a wrong code is a 400, and a
// right one or a recovery code confirms the sign-in (a new cookie, the
// sign-in's auth_time now).
func TestReauthWithTheAuthenticatorCode(t *testing.T) {
	api := newTestAPI(t)
	_, _, c := api.login(t, "admin@example.com", "password123", true)
	m := api.mfa["admin@example.com"]
	// The session says so, for the dialog to ask for the code at once.
	if s := decode[sessionResponse](t, api.send(t, "GET", "/api/v1/auth/session", browserRequest{cookie: c.Value}).Body.Bytes()); !s.SecondFactor {
		t.Error("the session does not say the user has a second factor")
	}
	emma := api.employee(t, "emma@example.com")
	if s := decode[sessionResponse](t, api.send(t, "GET", "/api/v1/auth/session", browserRequest{cookie: api.signIn(t, emma)}).Body.Bytes()); s.SecondFactor {
		t.Error("an Employee's session says second factor")
	}
	if rec := api.send(t, "POST", "/api/v1/auth/reauth", browserRequest{cookie: c.Value, body: map[string]string{"password": "password123"}}); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "auth.step_up_required") {
		t.Fatalf("the password alone = %d %s, want 403 auth.step_up_required", rec.Code, rec.Body)
	}
	if rec := api.send(t, "POST", "/api/v1/auth/reauth", browserRequest{cookie: c.Value, body: map[string]string{"code": "000000"}}); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "identity.wrong_code") {
		t.Errorf("a wrong code = %d %s, want 400", rec.Code, rec.Body)
	}
	before := api.signedInAs(t, c.Value).AuthTime
	time.Sleep(time.Millisecond)
	rec := api.send(t, "POST", "/api/v1/auth/reauth", browserRequest{cookie: c.Value, body: map[string]string{"code": m.code(time.Now())}})
	if rec.Code != http.StatusOK || decode[loginResponse](t, rec.Body.Bytes()).User.Email != "admin@example.com" {
		t.Fatalf("the code = %d %s", rec.Code, rec.Body)
	}
	next := sessionCookieOf(rec)
	if next == nil || next.Value == c.Value || api.signedIn(t, c) {
		t.Fatalf("after the code: cookie %+v; the old one still signs in: %v", next, api.signedIn(t, c))
	}
	if after := api.signedInAs(t, next.Value).AuthTime; !after.After(before) {
		t.Errorf("auth_time %v, was %v", after, before)
	}
	rec = api.send(t, "POST", "/api/v1/auth/reauth", browserRequest{cookie: next.Value, body: map[string]string{"recovery_code": m.recovery[0]}})
	if rec.Code != http.StatusOK || sessionCookieOf(rec) == nil {
		t.Errorf("a recovery code = %d %s", rec.Code, rec.Body)
	}
	if got := strings.Join(api.kinds(t), " "); !strings.Contains(got, "step_up:otp") || !strings.Contains(got, "step_up:recovery") || !strings.Contains(got, "mfa_failed") {
		t.Errorf("security log = %s", got)
	}
}

// An edited built-in counts too: access keeps Manager's flag at the code's
// (no second factor), but once an Administrator adds Manage users to it, its
// holders are asked for one at their next sign-in.
func TestSecondFactorForAnEditedBuiltin(t *testing.T) {
	api := newTestAPI(t)
	ctx := context.Background()
	mia, err := api.svc.users.Create(ctx, user.CreateParams{Email: "mia@example.com", Name: "Mia", Password: "password123", RoleIDs: []uuid.UUID{role.ManagerID}}, api.admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rec := api.send(t, "POST", "/api/v1/auth/login", browserRequest{origin: appOrigin, body: map[string]any{"email": mia.Email, "password": "password123", "second_factor": true}}); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"user"`) {
		t.Fatalf("a Manager before the edit = %d %s, want signed in", rec.Code, rec.Body)
	}
	manager, err := api.svc.roles.Get(ctx, role.ManagerID)
	if err != nil {
		t.Fatal(err)
	}
	perms := append(role.Strings(manager.Permissions), string(role.UsersRead), string(role.UsersManage))
	if _, err := api.svc.roles.Update(ctx, role.ManagerID, role.Params{Name: manager.Name, Description: manager.Description, Permissions: perms}, api.admin.ID); err != nil {
		t.Fatal(err)
	}
	if next, _ := api.loginWaiting(t, mia.Email, "password123", false); next != identity.NextEnrollTOTP {
		t.Errorf("a Manager after Manage users was added: next = %q", next)
	}
}

// An Administrator resets another's authenticator on the Users screen
// (A12-5c): their sign-ins end, the user JSON says they have none, and their
// next sign-in sets one up. One's own is refused, as is one with none, a
// sign-in whose password is old, and someone who manages users but not
// roles resetting an Administrator.
func TestResetSecondFactorByAdministrator(t *testing.T) {
	api := newTestAPI(t)
	_, _, target := api.login(t, "admin@example.com", "password123", true)
	ada, adaSession := api.userWith(t, role.KeyAdmin)
	path := "/api/v1/users/" + api.admin.ID.String() + "/second-factor"

	if rec := api.do(t, "GET", "/api/v1/users/"+api.admin.ID.String(), adaSession, nil); !decode[user.User](t, rec.Body.Bytes()).SecondFactor {
		t.Fatalf("before: second_factor false: %s", rec.Body)
	}
	_, old := api.startSessionAt(t, ada.ID, time.Now().Add(-13*time.Hour))
	if rec := api.do(t, "DELETE", path, old, nil); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "recent sign-in required") {
		t.Errorf("an old sign-in = %d %s, want 403", rec.Code, rec.Body)
	}
	clerk, clerkSession := api.userWith(t, role.KeyEmployee)
	// Permissions are read live, so the sign-in holds exactly these now.
	api.grantExactly(t, clerk, string(role.UsersRead), string(role.UsersManage))
	if rec := api.do(t, "DELETE", path, clerkSession, nil); rec.Code != http.StatusForbidden {
		t.Errorf("Manage users without Manage roles, an Administrator = %d %s, want 403", rec.Code, rec.Body)
	}
	if rec := api.do(t, "DELETE", "/api/v1/users/"+ada.ID.String()+"/second-factor", adaSession, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("one's own = %d %s, want 400", rec.Code, rec.Body)
	}

	if rec := api.do(t, "DELETE", path, adaSession, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("reset = %d %s", rec.Code, rec.Body)
	}
	if api.signedIn(t, target) {
		t.Error("the reset left the person signed in")
	}
	if rec := api.do(t, "GET", "/api/v1/users/"+api.admin.ID.String(), adaSession, nil); decode[user.User](t, rec.Body.Bytes()).SecondFactor {
		t.Errorf("after: second_factor true: %s", rec.Body)
	}
	if rec := api.do(t, "DELETE", path, adaSession, nil); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "identity.mfa_none_to_reset") {
		t.Errorf("none to reset = %d %s, want 409", rec.Code, rec.Body)
	}
	delete(api.mfa, "admin@example.com")
	if next, _ := api.loginWaiting(t, "admin@example.com", "password123", false); next != identity.NextEnrollTOTP {
		t.Errorf("next = %q", next)
	}
	var reset *identity.AuthEvent
	for _, e := range api.ids.Events() {
		if e.Kind == identity.EventMFAReset {
			reset = &e
		}
	}
	if reset == nil || reset.ActorUserID != ada.ID || reset.UserID != api.admin.ID {
		t.Errorf("mfa_reset = %+v, want by Ada", reset)
	}
}

// Roles say whose holders are asked for a code: Administrator and the
// document roles, not Manager, until Manager is given Manage users.
func TestRolesSaySecondFactor(t *testing.T) {
	api := newTestAPI(t)
	ctx := context.Background()
	need := func() map[string]bool {
		t.Helper()
		out := map[string]bool{}
		for _, r := range decode[[]role.Role](t, api.do(t, "GET", "/api/v1/roles", api.signIn(t, api.admin), nil).Body.Bytes()) {
			out[r.Name] = r.SecondFactor
		}
		return out
	}
	got := need()
	if !got["Administrator"] || !got["Personnel Documents"] || !got["Employment Documents"] || got["Manager"] || got["Employee"] {
		t.Errorf("second_factor = %v", got)
	}
	manager, err := api.svc.roles.Get(ctx, role.ManagerID)
	if err != nil {
		t.Fatal(err)
	}
	perms := append(role.Strings(manager.Permissions), string(role.UsersManage))
	if _, err := api.svc.roles.Update(ctx, role.ManagerID, role.Params{Name: manager.Name, Description: manager.Description, Permissions: perms}, api.admin.ID); err != nil {
		t.Fatal(err)
	}
	if !need()["Manager"] {
		t.Error("an edited Manager holding Manage users: second_factor false")
	}
}

// Account reads how many recovery codes are left (GET /auth/session): ten
// after setting up, one fewer for each used; none said without a second
// factor.
func TestSessionSaysRecoveryCodesLeft(t *testing.T) {
	api := newTestAPI(t)
	left := func(raw string) *int {
		t.Helper()
		rec := api.send(t, "GET", "/api/v1/auth/session", browserRequest{cookie: raw})
		return decode[sessionResponse](t, rec.Body.Bytes()).RecoveryCodesLeft
	}
	_, raw, _ := api.login(t, "admin@example.com", "password123", false)
	if n := left(raw); n == nil || *n != 10 {
		t.Fatalf("after setting up: %v, want 10", n)
	}
	_, c := api.loginWaiting(t, "admin@example.com", "password123", false)
	rec := api.send(t, "POST", "/api/v1/auth/totp", browserRequest{cookie: c.Value, origin: appOrigin, body: map[string]string{"recovery_code": api.mfa["admin@example.com"].recovery[0]}})
	if rec.Code != http.StatusOK {
		t.Fatalf("a recovery code = %d %s", rec.Code, rec.Body)
	}
	if n := left(sessionCookieOf(rec).Value); n == nil || *n != 9 {
		t.Errorf("after one used: %v, want 9", n)
	}
	if n := left(api.signIn(t, api.employee(t, "emma@example.com"))); n != nil {
		t.Errorf("an Employee: %v, want none", *n)
	}
}
