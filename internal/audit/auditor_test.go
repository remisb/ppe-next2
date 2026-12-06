package audit

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/remisb/foundation/kit"
)

func TestFromKit(t *testing.T) {
	user, token := uuid.New(), uuid.New()
	id, entity := uuid.New(), uuid.New()
	at := time.Date(2026, 12, 6, 10, 0, 0, 123456000, time.UTC)
	cases := []struct {
		name      string
		actor     kit.Principal
		wantActor *uuid.UUID
	}{
		{"a user is its own actor", kit.Principal{Kind: kit.PrincipalUser, ID: user, UserID: user}, &user},
		{"a user by its ID alone", kit.Principal{Kind: kit.PrincipalUser, ID: user}, &user},
		// actor_user_id references users: a token's own id is never written.
		{"a token's actor is its user", kit.Principal{Kind: kit.PrincipalAPIToken, ID: token, UserID: user}, &user},
		{"an app token's actor is its user", kit.Principal{Kind: kit.PrincipalAppToken, ID: token, UserID: user}, &user},
		{"a service has none", kit.Principal{Kind: kit.PrincipalService, ID: token}, nil},
		{"the system has none", kit.Principal{Kind: kit.PrincipalSystem}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := fromKit(kit.Event{
				ID: id, Actor: c.actor, Name: "launcher.app_created", EntityType: "launcher_app",
				EntityID: entity, At: at, Before: json.RawMessage(`{"a":1}`), After: json.RawMessage(`{"a":2}`),
			})
			if (got.ActorUserID == nil) != (c.wantActor == nil) ||
				(got.ActorUserID != nil && *got.ActorUserID != *c.wantActor) {
				t.Errorf("actor = %v, want %v", got.ActorUserID, c.wantActor)
			}
			if got.ID != id || got.Event != "launcher.app_created" || got.EntityType != "launcher_app" ||
				got.EntityID != entity || !got.OccurredAt.Equal(at) ||
				string(got.Before) != `{"a":1}` || string(got.After) != `{"a":2}` {
				t.Errorf("fromKit = %+v", got)
			}
		})
	}
}

func TestFromKitFillsMissingValues(t *testing.T) {
	before := time.Now().UTC()
	got := fromKit(kit.Event{Name: "launcher.app_created", Before: json.RawMessage{}, After: json.RawMessage(" null")})
	after := time.Now().UTC()
	if got.ID == uuid.Nil || got.ID.Version() != 4 {
		t.Errorf("id = %v, want a new v4", got.ID)
	}
	if got.OccurredAt.Before(before.Truncate(time.Microsecond)) || got.OccurredAt.After(after) ||
		got.OccurredAt.Location() != time.UTC || got.OccurredAt.Nanosecond()%1000 != 0 {
		t.Errorf("occurred_at = %v, want now in UTC to the microsecond", got.OccurredAt)
	}
	if got.Before != nil || got.After != nil {
		t.Errorf("sides = %q, %q, want nil", got.Before, got.After)
	}
	if got.ActorUserID != nil {
		t.Errorf("actor = %v, want none for a zero principal", got.ActorUserID)
	}
}

// check refuses what the foundation's own Auditor refuses, and a person's or
// token's principal with no user behind it.
func TestCheck(t *testing.T) {
	user, token := uuid.New(), uuid.New()
	ok := kit.Event{Name: "launcher.app_created", EntityType: "launcher_app", Actor: kit.Principal{Kind: kit.PrincipalUser, UserID: user}}
	if err := check(ok); err != nil {
		t.Fatalf("check(valid) = %v", err)
	}
	if err := check(kit.Event{Name: "app.registered", EntityType: "launcher_app", Actor: kit.Principal{Kind: kit.PrincipalSystem}}); err != nil {
		t.Errorf("check(system) = %v", err)
	}
	cases := map[string]func(*kit.Event){
		"no name":          func(e *kit.Event) { e.Name = "" },
		"not module.event": func(e *kit.Event) { e.Name = "AppCreated" },
		"no entity type":   func(e *kit.Event) { e.EntityType = "" },
		"no actor":         func(e *kit.Event) { e.Actor = kit.Principal{} },
		"a user of nil":    func(e *kit.Event) { e.Actor = kit.Principal{Kind: kit.PrincipalUser} },
		"a token, no user": func(e *kit.Event) { e.Actor = kit.Principal{Kind: kit.PrincipalAPIToken, ID: token} },
		"an unknown kind":  func(e *kit.Event) { e.Actor = kit.Principal{Kind: "User", ID: user, UserID: user} },
	}
	for name, mutate := range cases {
		ev := ok
		mutate(&ev)
		if err := check(ev); err == nil {
			t.Errorf("%s: check = nil, want a refusal", name)
		}
	}
}

func TestAuditorRefusesNoTx(t *testing.T) {
	err := Auditor{}.Record(context.Background(), nil, kit.Event{Name: "launcher.app_created"})
	if !errors.Is(err, errNoTx) {
		t.Errorf("Record(nil tx) = %v, want errNoTx", err)
	}
}
