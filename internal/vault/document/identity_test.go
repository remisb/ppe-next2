package document

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/vault"
)

// stubIdentity holds employees' current identity documents.
type stubIdentity struct {
	docs  map[uuid.UUID][]IdentityDocument
	asked []uuid.UUID
}

func (s *stubIdentity) Of(_ context.Context, id uuid.UUID) ([]IdentityDocument, error) {
	s.asked = append(s.asked, id)
	return s.docs[id], nil
}

func TestNameMatches(t *testing.T) {
	for _, c := range []struct {
		name, words string
		want        bool
	}{
		{"Ana Žukauskaitė", "zuk", true},
		{"Ana Žukauskaitė", "ANA žukausk", true},
		{"Ana Žukauskaitė", "kauskaite", false},
		{"Ana Žukauskaitė", "ana petr", false},
		{"Анна Петрова", "петр", true},
		{"Ana Žukauskaitė", "  ", false},
	} {
		if got := NameMatches(c.name, c.words); got != c.want {
			t.Errorf("NameMatches(%q, %q) = %v", c.name, c.words, got)
		}
	}
}

// A search about an employee lists their current identity documents beside
// the vault's own, to a reader who may not list them (ADR 0010): by the
// employee's name, or filtered by them; never on a later page, filtered by
// type, for words that name no linked employee, or to a reader who finds
// them all among the documents (Personnel files' write permission).
func TestSearchListsIdentityDocuments(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	ids := &stubIdentity{docs: map[uuid.UUID][]IdentityDocument{ana: {
		{ID: uuid.New(), Kind: "passport", IssuingState: "LTU", ExpiresOn: "2030-03-01"},
	}}}
	WithIdentityDocuments(ids)(f.svc)
	if _, err := f.svc.Upload(ctx, manager, "employee.certificate", certificate(LinkRef{vault.Employee, ana}), Upload{FileName: "c.pdf", Data: pdf}); err != nil {
		t.Fatal(err)
	}

	p, err := f.svc.Search(ctx, reader, Query{Words: "zukausk", Page: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Identity) != 1 || p.Identity[0].EmployeeID != ana || p.Identity[0].Holder != "Ana Žukauskaitė" ||
		p.Identity[0].Kind != "passport" || p.Total != 1 {
		t.Fatalf("identity = %+v, total %d", p.Identity, p.Total)
	}
	if p, _ := f.svc.Search(ctx, reader, Query{Subject: &LinkRef{vault.Employee, ana}, Page: 1}); len(p.Identity) != 1 {
		t.Fatalf("by subject = %+v", p.Identity)
	}

	asked := len(ids.asked)
	for name, q := range map[string]Query{
		"page 2":           {Words: "zukausk", Page: 2},
		"a type":           {Words: "zukausk", Types: []string{"employee.certificate"}, Page: 1},
		"other words":      {Words: "heights", Page: 1},
		"no words":         {Page: 1},
		"an asset subject": {Subject: &LinkRef{vault.Asset, equipment}, Page: 1},
	} {
		p, err := f.svc.Search(ctx, reader, q)
		if err != nil || len(p.Identity) != 0 || p.Identity == nil {
			t.Errorf("%s: identity %v, %v", name, p.Identity, err)
		}
	}
	if len(ids.asked) != asked {
		t.Errorf("the identity documents asked %d more times", len(ids.asked)-asked)
	}
	personnel := readerOf(uuid.New(), vault.PermRead, vault.PermPersonnelRead, vault.PermPersonnelWrite)
	if p, err := f.svc.Search(ctx, personnel, Query{Words: "zukausk", Page: 1}); err != nil || len(p.Identity) != 0 || p.Identity == nil {
		t.Errorf("a Personnel reader who finds them all: identity %v, %v", p.Identity, err)
	}
	// One who reads but may not change them gets those the hits do not list
	// (here none is a hit: the fake lists no identity document).
	readOnly := readerOf(uuid.New(), vault.PermRead, vault.PermPersonnelRead)
	if p, err := f.svc.Search(ctx, readOnly, Query{Words: "zukausk", Page: 1}); err != nil || len(p.Identity) != 1 {
		t.Errorf("a read-only Personnel reader: identity %v, %v", p.Identity, err)
	}
}
