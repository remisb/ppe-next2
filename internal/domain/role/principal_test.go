package role

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/remisb/foundation/kit"
)

// A change is made as the request's own principal when it is the actor's,
// an app token's included (A15-2: its cap and no step-up kept); else as the
// actor with their own grants, as outside a request.
func TestPrincipalForKeepsTheRequests(t *testing.T) {
	actor, now := uuid.New(), time.Now()
	user := kit.Principal{Kind: kit.PrincipalUser, ID: actor, UserID: actor, AuthTime: now.Add(-time.Hour)}
	app := kit.Principal{Kind: kit.PrincipalAppToken, ID: uuid.New(), UserID: actor, Caps: kit.CapsWrite, Actions: []kit.Action{"asset.sim.read"}, App: "sim-scan"}
	other := kit.Principal{Kind: kit.PrincipalAppToken, ID: uuid.New(), UserID: uuid.New(), Caps: kit.CapsWrite}
	for name, tc := range map[string]struct {
		in   *kit.Principal
		want kit.PrincipalKind
		caps kit.Capabilities
	}{
		"the actor's sign-in":   {&user, kit.PrincipalUser, user.Caps},
		"the actor's app token": {&app, kit.PrincipalAppToken, kit.CapsWrite},
		"another's app token":   {&other, kit.PrincipalUser, kit.CapsFull},
		"no request":            {nil, kit.PrincipalUser, kit.CapsFull},
	} {
		ctx := context.Background()
		if tc.in != nil {
			ctx = kit.WithPrincipal(ctx, *tc.in)
		}
		got := principalFor(ctx, actor, now)
		if got.Kind != tc.want || got.Caps != tc.caps || got.UserID != actor {
			t.Errorf("%s: %+v", name, got)
		}
		if tc.in == &app && (len(got.Actions) != 1 || !got.AuthTime.IsZero()) {
			t.Errorf("%s: the cap or sign-in time changed: %+v", name, got)
		}
	}
}
