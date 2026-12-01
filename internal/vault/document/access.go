package document

import (
	"context"
	"slices"

	"github.com/remisb/foundation/kit"

	"github.com/remisb/ppe-next2/internal/platform/authz"
	"github.com/remisb/ppe-next2/internal/vault"
)

// DefaultAuthorizer answers from the principal's actions with the vault's
// labels; cmd/api gives the service its own, which knows them too.
func DefaultAuthorizer() kit.Authorizer {
	return authz.New(authz.Config{Labels: LabelActions()})
}

// LabelActions are vault.Labels as the Authorizer takes them.
func LabelActions() map[string]kit.Action {
	all := vault.Labels()
	out := make(map[string]kit.Action, len(all))
	for l, a := range all {
		out[l] = kit.Action(a)
	}
	return out
}

// resourceType is a document as the Authorizer sees it.
const resourceType = "vault.document"

// holds reports whether who holds action: a type's Read or Manage, or
// Personnel files' read for identity documents in full.
func (s *Service) holds(ctx context.Context, who Reader, action string) bool {
	return action != "" && s.authz.Anywhere(ctx, who, kit.Action(action))
}

// labelsHeld reports whether who holds every label's action: a document is
// seen by them (its labels are its type's and its links'), a subject linked.
// No labels asks nothing.
func (s *Service) labelsHeld(ctx context.Context, who Reader, labels []string) bool {
	if len(labels) == 0 {
		return true
	}
	need, ok := vault.LabelAction(labels[0])
	if !ok {
		return false
	}
	return s.authz.Can(ctx, who, kit.Action(need), kit.Resource{Type: resourceType, Labels: labels})
}

// readableLabels are the labels whose action who holds: Search's filter, a
// document listed when its labels are among them.
func (s *Service) readableLabels(ctx context.Context, who Reader) []string {
	all := vault.Labels()
	out := make([]string, 0, len(all))
	for label, action := range all {
		if s.authz.Anywhere(ctx, who, kit.Action(action)) {
			out = append(out, label)
		}
	}
	slices.Sort(out)
	return out
}
