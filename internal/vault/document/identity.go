package document

import (
	"context"
	"slices"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"

	"github.com/remisb/ppe-next2/internal/vault"
)

// Identity documents (ADR 0010; docs/specs/vault-service.md, "Identity
// documents"): Personnel files keeps passports, ID cards and residence
// permits in the vault's tables, sealed per person. A reader who holds their
// label (PermPersonnelRead) finds them among the documents (with
// PermPersonnelWrite all of them, else those on the Employee Record); any
// other vault reader gets, beside the employees a search is about, what
// everyone signed in sees on the employee page for those it does not find: the
// current ones' kind, issuing state and expiry. Nothing of them is opened here: a row opens the employee page's
// Identity section.

// maxIdentityEmployees caps how many employees a search lists identity
// documents for.
const maxIdentityEmployees = 10

// IdentityDocument is one current identity document: its kind, issuing
// state and expiry.
type IdentityDocument struct {
	ID           uuid.UUID `json:"id"`
	Kind         string    `json:"kind"`
	IssuingState string    `json:"issuing_state"`
	ExpiresOn    string    `json:"expires_on"`
}

// IdentityDocuments are an employee's current identity documents (not
// removed, not superseded); PostgresRepository.IdentityDocuments reads them.
type IdentityDocuments interface {
	Of(ctx context.Context, employeeID uuid.UUID) ([]IdentityDocument, error)
}

// WithIdentityDocuments lets searches list, beside their hits, employees'
// current identity documents that the hits do not (identityRows).
func WithIdentityDocuments(p IdentityDocuments) Option {
	return func(s *Service) { s.identity = p }
}

// IdentityRow is an identity document in a search's answer, with its holder.
type IdentityRow struct {
	IdentityDocument
	EmployeeID uuid.UUID `json:"employee_id"`
	Holder     string    `json:"holder"`
}

// identityRows are the current identity documents of the employees a search
// is about: the subject it is filtered by, else, when it has words, the
// employees linked to its hits whose names the words match (at most
// maxIdentityEmployees). Only the first page, unfiltered by type, has them,
// and never one the hits list: none for a reader who finds every identity
// document among them (PermPersonnelWrite); for one who finds only those on
// the Employee Record (D11), the others, as the employee page's validity line
// shows everyone.
func (s *Service) identityRows(ctx context.Context, reader Reader, q Query, hits []Hit) ([]IdentityRow, error) {
	out := make([]IdentityRow, 0)
	if s.identity == nil || q.Page > 1 || len(q.Types) > 0 || s.holds(ctx, reader, vault.PermPersonnelWrite) {
		return out, nil
	}
	type person struct {
		id   uuid.UUID
		name string
	}
	var people []person
	add := func(id uuid.UUID, name string) {
		if len(people) < maxIdentityEmployees && !slices.ContainsFunc(people, func(p person) bool { return p.id == id }) {
			people = append(people, person{id, name})
		}
	}
	switch {
	case q.Subject != nil:
		if q.Subject.Kind != vault.Employee {
			return out, nil
		}
		name := ""
		if s.subjects != nil {
			if info, err := s.subjects.Describe(ctx, vault.Employee, q.Subject.ID); err == nil {
				name = info.Label
			}
		}
		for _, h := range hits {
			for _, l := range h.Links {
				if l.Kind == vault.Employee && l.ID == q.Subject.ID && name == "" {
					name = l.Label
				}
			}
		}
		add(q.Subject.ID, name)
	case strings.TrimSpace(q.Words) != "":
		for _, h := range hits {
			for _, l := range h.Links {
				if l.Kind == vault.Employee && NameMatches(l.Label, q.Words) {
					add(l.ID, l.Label)
				}
			}
		}
	}
	for _, p := range people {
		docs, err := s.identity.Of(ctx, p.id)
		if err != nil {
			return nil, err
		}
		for _, d := range docs {
			if !slices.ContainsFunc(hits, func(h Hit) bool { return h.ID == d.ID }) {
				out = append(out, IdentityRow{IdentityDocument: d, EmployeeID: p.id, Holder: p.name})
			}
		}
	}
	return out, nil
}

// NameMatches says whether every word of words begins a word of name, case
// and accents aside ("zuk" matches "Žukauskaitė"), as search matches words.
func NameMatches(name, words string) bool {
	nameWords := strings.Fields(fold(name))
	ws := strings.Fields(fold(words))
	if len(ws) == 0 {
		return false
	}
	for _, w := range ws {
		if !slices.ContainsFunc(nameWords, func(n string) bool { return strings.HasPrefix(n, w) }) {
			return false
		}
	}
	return true
}

// fold lowercases s and drops its accents.
func fold(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
