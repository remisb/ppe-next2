package main

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/remisb/foundation/identity"

	"github.com/remisb/ppe-next2/internal/domain/role"
	"github.com/remisb/ppe-next2/internal/domain/user"
	"github.com/remisb/ppe-next2/internal/security"
)

// Every sign-in, failed attempt, confirmed password and sign-out is recorded
// by identity, with why it failed, the account when the email named one, and
// the email's hash (PPE's, identitykeys), as before A12-4b.
func TestSignInsAreRecorded(t *testing.T) {
	api := newTestAPI(t)
	u, _ := api.userWith(t, role.KeyEmployee)
	before := len(api.ids.Events())

	api.send(t, "POST", "/api/v1/auth/login", browserRequest{origin: appOrigin, body: map[string]any{"email": u.Email, "password": "wrong-password"}})
	api.send(t, "POST", "/api/v1/auth/login", browserRequest{origin: appOrigin, body: map[string]any{"email": "ghost@example.com", "password": "password123"}})
	_, tok, c := api.login(t, u.Email, "password123", true)
	api.send(t, "POST", "/api/v1/auth/reauth", browserRequest{token: tok, cookie: c.Value, body: map[string]string{"password": "wrong-password"}})
	re := api.send(t, "POST", "/api/v1/auth/reauth", browserRequest{token: tok, cookie: c.Value, body: map[string]string{"password": "password123"}})
	if rec := api.send(t, "POST", "/api/v1/auth/logout", browserRequest{origin: appOrigin, cookie: sessionCookieOf(re).Value}); rec.Code != http.StatusNoContent {
		t.Fatalf("logout = %d", rec.Code)
	}

	want := []string{
		"sign_in_failed:bad_password", "sign_in_failed:unknown_email", "sign_in",
		"reauth_failed:bad_password", "reauth", "signed_out",
	}
	if got := api.kinds(t)[before:]; !slices.Equal(got, want) {
		t.Errorf("recorded %v\nwant %v", got, want)
	}
	evs := api.ids.Events()[before:]
	if evs[0].UserID != u.ID || evs[1].UserID != uuid.Nil {
		t.Errorf("accounts: %v, %v", evs[0].UserID, evs[1].UserID)
	}
	hash := api.svc.security.EmailHash(u.Email)
	for _, i := range []int{0, 2, 3, 4} {
		if string(evs[i].EmailIndex) != string(hash) {
			t.Errorf("event %d (%s) has another email hash", i, evs[i].Kind)
		}
	}
	if string(api.svc.security.EmailHash("GHOST@example.com")) != string(evs[1].EmailIndex) {
		t.Error("the email hash does not compare emails as accounts do")
	}
}

// An administrator ends anyone's live session from Security; it ends at once
// and is recorded. Someone with users.manage who may not manage that user is
// refused, as on Users.
func TestEndSessionFromSecurity(t *testing.T) {
	api := newTestAPI(t)
	ctx := context.Background()
	_, adminTok := api.userWith(t, role.KeyAdmin)
	emp, _ := api.userWith(t, role.KeyEmployee)
	s, _ := api.startSession(t, emp.ID)

	if rec := api.do(t, "DELETE", "/api/v1/security/sessions/"+uuid.NewString(), adminTok, nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown session = %d, want 404", rec.Code)
	}

	// A role that manages users but holds nothing else cannot end an
	// administrator's session.
	r, err := api.svc.roles.Create(ctx, role.Params{Name: "People", Permissions: []string{string(role.UsersRead), string(role.UsersManage)}}, api.admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	people, err := api.svc.users.Create(ctx, user.CreateParams{Email: "people@example.com", Name: "P", Password: "password123", RoleIDs: []uuid.UUID{r.ID}}, api.admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	adminSession, _ := api.startSession(t, api.admin.ID)
	if rec := api.do(t, "DELETE", "/api/v1/security/sessions/"+adminSession.ID.String(), api.signIn(t, people), nil); rec.Code != http.StatusForbidden {
		t.Errorf("ending an administrator's session without their permissions = %d, want 403", rec.Code)
	}

	if rec := api.do(t, "DELETE", "/api/v1/security/sessions/"+s.ID.String(), adminTok, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("end = %d", rec.Code)
	}
	if _, _, err := api.svc.identity.LiveSession(ctx, s.ID); err == nil {
		t.Error("the session is still live")
	}
	if rec := api.do(t, "DELETE", "/api/v1/security/sessions/"+s.ID.String(), adminTok, nil); rec.Code != http.StatusNotFound {
		t.Errorf("ending it again = %d, want 404", rec.Code)
	}
	evs := api.ids.Events()
	if last := evs[len(evs)-1]; last.Kind != string(security.KindSessionEnded) || last.Reason != identity.EndByAdministrator || last.SessionID != s.ID {
		t.Errorf("last event = %+v", last)
	}
}

// Signing someone out of every device ends each of their live sessions,
// recorded as ended by an administrator, with the same checks as one.
func TestEndEverySessionFromSecurity(t *testing.T) {
	api := newTestAPI(t)
	ctx := context.Background()
	_, adminTok := api.userWith(t, role.KeyAdmin)
	emp, _ := api.userWith(t, role.KeyEmployee)
	var ids []uuid.UUID
	for range 2 {
		s, _ := api.startSession(t, emp.ID)
		ids = append(ids, s.ID)
	}
	if rec := api.do(t, "DELETE", "/api/v1/security/users/"+uuid.NewString()+"/sessions", adminTok, nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown user = %d, want 404", rec.Code)
	}
	if rec := api.do(t, "DELETE", "/api/v1/security/users/"+emp.ID.String()+"/sessions", adminTok, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("end all = %d", rec.Code)
	}
	for _, id := range ids {
		if _, _, err := api.svc.identity.LiveSession(ctx, id); err == nil {
			t.Errorf("session %s is still live", id)
		}
	}
	// Each is recorded as ended by the administrator, naming them.
	ended := 0
	for _, e := range api.ids.Events() {
		if e.Kind == string(security.KindSessionEnded) && e.Reason == identity.EndByAdministrator && e.UserID == emp.ID && e.ActorUserID != uuid.Nil {
			ended++
		}
	}
	if ended < 2 {
		t.Errorf("%d sessions recorded as ended by an administrator", ended)
	}
}

func TestSecurityListRejectsUnknownParameters(t *testing.T) {
	api := newTestAPI(t)
	_, tok := api.userWith(t, role.KeyAdmin)
	for _, q := range []string{"?name=x", "?kind=sign_in&kind=reauth", "?user=nope", "?kind=hack", "?after=zzz", "?page_size=x", "?page_size=500", "?from=2026-10-07&to=2026-10-01"} {
		if rec := api.do(t, "GET", "/api/v1/security/events"+q, tok, nil); rec.Code != 400 {
			t.Errorf("%s: %d, want 400", q, rec.Code)
		}
	}
	if rec := api.do(t, "GET", "/api/v1/security/events?kind=sign_in_failed&page_size=10", tok, nil); rec.Code != 200 ||
		rec.Body.String() != "{\"events\":[],\"next\":null}\n" {
		t.Errorf("empty log = %d %s", rec.Code, rec.Body)
	}
}
