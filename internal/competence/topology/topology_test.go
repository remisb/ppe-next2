package topology

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

// TestMigrationSeedIsTheSeed keeps migration 0092's body and seed.json, which
// EnsureSeeded writes into an emptied database, the same.
func TestMigrationSeedIsTheSeed(t *testing.T) {
	sql, err := os.ReadFile("../../db/migrations/0092_competence_topology_seed.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	parts := bytes.Split(sql, []byte("$seed$"))
	if len(parts) != 3 {
		t.Fatalf("want one $seed$-quoted body, found %d parts", len(parts))
	}
	got, err := Parse(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(Seed())
	if !bytes.Equal(a, b) {
		t.Error("migration 0092's body differs from seed.json")
	}
}

func TestSeedIsTheClientsLists(t *testing.T) {
	s := Seed()
	var tops []string
	for _, g := range s.TopGroups() {
		tops = append(tops, g.Code)
	}
	if want := []string{"positions", "welding", "other"}; !sameSet(tops, want) || tops[0] != "positions" {
		t.Errorf("top-level groups %v, want %v in that order", tops, want)
	}
	steel, _ := s.Tag("steel_fitter")
	if want := []string{"work_type", "level", "sf_skills"}; !sameSet(steel.Opens, want) || steel.Opens[0] != "work_type" {
		t.Errorf("Steel Fitter opens %v, want Work Type first", steel.Opens)
	}
	methods, _ := s.Group("methods")
	process, _ := s.Group("process")
	if methods.Tags[0] != "mma" || process.Tags[0] != "mig_mag" || !sameSet(methods.Tags, process.Tags) {
		t.Errorf("Methods %v and Process %v share their tags in their own order", methods.Tags, process.Tags)
	}
	iso, _ := s.Tag("isometric")
	if iso.Labels.EN != "Iso Drawing" {
		t.Errorf("isometric is labelled %q", iso.Labels.EN)
	}
}

func TestLabelsFallBackToEnglish(t *testing.T) {
	l := Labels{EN: "Level", LT: "Lygis"}
	for lang, want := range map[string]string{"en": "Level", "lt": "Lygis", "ru": "Level", "": "Level"} {
		if got := l.In(lang); got != want {
			t.Errorf("In(%q) = %q, want %q", lang, got, want)
		}
	}
}

func TestParseRefusesAnotherFormatAndUnknownFields(t *testing.T) {
	for _, body := range []string{
		`{"format":"ppe.topology.v2","groups":[],"tags":[]}`,
		`{"format":"ppe.topology.v1","groups":[],"tags":[],"colour":"red"}`,
	} {
		if _, err := Parse([]byte(body)); err == nil {
			t.Errorf("Parse(%s) took it", body)
		}
	}
}
