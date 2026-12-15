// Package topology is the qualifications topology (ADR 0011): the groups and
// tags a person's qualifications are chosen from, kept as versions that never
// change once published, and the rules that check a topology (Check) and a
// person's choices against it (Validate). @ppe/topology is its TypeScript twin;
// both read the cases in testdata/topology.
package topology

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
)

// Format names the shape of a version's body (competence.topology_versions.body).
const Format = "ppe.topology.v1"

// Choice rules: a person holds at most one tag of a group, or any number.
const (
	One  = "one"
	Many = "many"
)

// Codes the rules are tied to (ADR 0011 decision 7): the Positions group,
// whose tags are Main or Additional, the Welder position, and the Welding
// Capability group a Welder is warned to have a record of.
const (
	PositionsGroup = "positions"
	WelderTag      = "welder"
	WeldingGroup   = "welding"
)

// MaxDepth is how many groups deep a chain may go, the top-level group the first.
const MaxDepth = 5

// Labels are a text in the app's languages; English is required and stands
// in for a missing Lithuanian or Russian one.
type Labels struct {
	EN string `json:"en,omitempty"`
	LT string `json:"lt,omitempty"`
	RU string `json:"ru,omitempty"`
}

// In is the text in lang (en, lt or ru), English when that one is missing.
func (l Labels) In(lang string) string {
	switch {
	case lang == "lt" && l.LT != "":
		return l.LT
	case lang == "ru" && l.RU != "":
		return l.RU
	}
	return l.EN
}

// Group is a named set of choices with a rule. It holds tags and may hold
// child groups, both in card order.
type Group struct {
	Code        string   `json:"code"`
	Labels      Labels   `json:"labels"`
	Description Labels   `json:"description"`
	Choice      string   `json:"choice"`
	Min         int      `json:"min"`
	Top         bool     `json:"top"`
	Record      bool     `json:"record"`
	Groups      []string `json:"groups"`
	Tags        []string `json:"tags"`
	Retired     bool     `json:"retired"`
}

// Tag is one choice; holding it opens the groups in Opens, in card order.
type Tag struct {
	Code        string   `json:"code"`
	Labels      Labels   `json:"labels"`
	Description Labels   `json:"description"`
	Opens       []string `json:"opens"`
	Retired     bool     `json:"retired"`
}

// Point is a group's place on the editor's canvas.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Topology is one version's body: the groups (the top-level ones in card
// order), the tags, and the canvas layout, which is no part of the rules.
type Topology struct {
	Format string           `json:"format"`
	Groups []Group          `json:"groups"`
	Tags   []Tag            `json:"tags"`
	Layout map[string]Point `json:"layout"`
}

// Parse reads a body, refusing unknown fields and another format.
func Parse(b []byte) (Topology, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var t Topology
	if err := dec.Decode(&t); err != nil {
		return Topology{}, fmt.Errorf("topology: %w", err)
	}
	if t.Format != Format {
		return Topology{}, fmt.Errorf("topology: format %q, want %q", t.Format, Format)
	}
	return t.normalized(), nil
}

// normalized has no nil lists or maps, so a body always marshals the same.
func (t Topology) normalized() Topology {
	for i := range t.Groups {
		if t.Groups[i].Groups == nil {
			t.Groups[i].Groups = []string{}
		}
		if t.Groups[i].Tags == nil {
			t.Groups[i].Tags = []string{}
		}
	}
	for i := range t.Tags {
		if t.Tags[i].Opens == nil {
			t.Tags[i].Opens = []string{}
		}
	}
	if t.Layout == nil {
		t.Layout = map[string]Point{}
	}
	return t
}

// Group is the group coded code.
func (t Topology) Group(code string) (Group, bool) {
	i := slices.IndexFunc(t.Groups, func(g Group) bool { return g.Code == code })
	if i < 0 {
		return Group{}, false
	}
	return t.Groups[i], true
}

// Tag is the tag coded code.
func (t Topology) Tag(code string) (Tag, bool) {
	i := slices.IndexFunc(t.Tags, func(g Tag) bool { return g.Code == code })
	if i < 0 {
		return Tag{}, false
	}
	return t.Tags[i], true
}

// TopGroups are the top-level groups, in card order.
func (t Topology) TopGroups() []Group {
	var out []Group
	for _, g := range t.Groups {
		if g.Top {
			out = append(out, g)
		}
	}
	return out
}

//go:embed seed.json
var seedJSON []byte

// Seed is version 1, as migration 0092 seeded it (ADR 0011 decision 12).
func Seed() Topology {
	t, err := Parse(seedJSON)
	if err != nil {
		panic(err)
	}
	return t
}
