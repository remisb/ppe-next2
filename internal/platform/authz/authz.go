// Package authz is the domains' default kit.Authorizer and the one their
// unit tests use. The API's is the foundation's access since A12-2b, which
// answers from the user's grants. This one answers from the actions a
// principal carries, Principal.Actions, every grant on the tenant root, so a
// test states what its principal may do. It knows no domain: the field
// groups it masks are configured (Config).
//
// Its rules are the foundation's access.Service's, so the domains ask the
// same questions of it as they will of that one:
//   - Check is nil when the action is held; otherwise Forbidden when the
//     resource's <module>.<resource>.read is held (the principal may see what
//     they may not do), else NotFound.
//   - Filter is the whole tenant or nothing.
//   - Mask hides each field group whose read action is not held.
//   - The system principal (jobs, the demo seed) may do everything.
//
// A resource's labels (the vault's classifications, A11-2b) each require the
// action Config.Labels maps them to: all must be held, and a label not
// mapped denies.
package authz

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/remisb/foundation/kit"
	"github.com/remisb/foundation/kit/apperr"
)

// Config is what the Authorizer knows of the host.
type Config struct {
	// Fields are each resource type's field groups, each with the action
	// that reads it ("employee": {"profile": "employee.profile.read"}).
	Fields map[string]map[string]kit.Action
	// Labels are each resource label with the action it requires
	// ("employment": "vault.employment.read").
	Labels map[string]kit.Action
}

// Authorizer answers from the principal's actions.
type Authorizer struct {
	fields map[string]map[string]kit.Action
	labels map[string]kit.Action
}

var _ kit.Authorizer = (*Authorizer)(nil)

// New is an Authorizer with cfg.
func New(cfg Config) *Authorizer {
	return &Authorizer{fields: cfg.Fields, labels: cfg.Labels}
}

func holds(p kit.Principal, a kit.Action) bool {
	return p.Kind == kit.PrincipalSystem || slices.Contains(p.Actions, a)
}

// Anywhere reports whether p holds a.
func (z *Authorizer) Anywhere(_ context.Context, p kit.Principal, a kit.Action) bool {
	return holds(p, a)
}

// Check is nil when p may do a to r; Forbidden when p may read r's kind but
// not do a; NotFound otherwise. Its NotFound's code is <type>.not_found, so
// an employee's is employee.ErrNotFound's, which kit/apperr matches by code:
// the domains read only Can, Filter and Mask, so no Check error reaches an
// errors.Is or an answer (A11-6).
func (z *Authorizer) Check(_ context.Context, p kit.Principal, a kit.Action, r kit.Resource) error {
	if p.Kind == kit.PrincipalSystem {
		return nil
	}
	for _, l := range r.Labels {
		need, ok := z.labels[l]
		if !ok || !holds(p, need) {
			return apperr.New(apperr.NotFound, r.Type+".not_found", "not found")
		}
	}
	if holds(p, a) {
		return nil
	}
	if read, ok := readOf(a); ok && holds(p, read) {
		return apperr.New(apperr.Forbidden, string(a)+"_denied", "not permitted")
	}
	return apperr.New(apperr.NotFound, r.Type+".not_found", "not found")
}

// Can reports whether Check allows.
func (z *Authorizer) Can(ctx context.Context, p kit.Principal, a kit.Action, r kit.Resource) bool {
	return z.Check(ctx, p, a, r) == nil
}

// readOf is a's resource's read action.
func readOf(a kit.Action) (kit.Action, bool) {
	if _, err := kit.ParseAction(string(a)); err != nil {
		return "", false
	}
	return kit.Action(a.Module() + "." + a.Resource() + ".read"), true
}

// Filter is every row (the tenant) when p holds a, else none.
func (z *Authorizer) Filter(_ context.Context, p kit.Principal, a kit.Action, _ string) (kit.Within, error) {
	return within(holds(p, a)), nil
}

type within bool

func (w within) All() bool              { return bool(w) }
func (w within) IDs(string) []uuid.UUID { return nil }
func (w within) Self() bool             { return false }
func (z *Authorizer) groups(t string) []string {
	out := make([]string, 0, len(z.fields[t]))
	for g := range z.fields[t] {
		out = append(out, g)
	}
	slices.Sort(out)
	return out
}

// Mask hides the field groups of resourceType whose read action p does not
// hold. A group the configuration does not name is not readable.
func (z *Authorizer) Mask(_ context.Context, p kit.Principal, resourceType string) (kit.FieldMask, error) {
	m := mask{readable: map[string]bool{}}
	for _, g := range z.groups(resourceType) {
		if holds(p, z.fields[resourceType][g]) {
			m.readable[g] = true
		} else {
			m.redacted = append(m.redacted, g)
		}
	}
	return m, nil
}

type mask struct {
	readable map[string]bool
	redacted []string
}

func (m mask) Readable(group string) bool { return m.readable[group] }
func (m mask) Redacted() []string         { return slices.Clone(m.redacted) }
