package topology

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// TestEdits: what a draft's item saves refuse, deletes clean every list
// naming the item, CheckDraft finds a published item gone, and Diff's kinds.
func TestEdits(t *testing.T) {
	seed := Seed()
	for name, g := range map[string]Group{
		"bad code":       {Code: "Bad", Choice: Many},
		"bad choice":     {Code: "x", Choice: "some"},
		"negative min":   {Code: "x", Choice: Many, Min: -1},
		"tag twice":      {Code: "x", Choice: Many, Tags: []string{"tig", "tig"}},
		"group twice":    {Code: "x", Choice: Many, Groups: []string{"level", "level"}},
		"label too long": {Code: "x", Choice: Many, Labels: Labels{LT: strings.Repeat("ž", maxLabel+1)}},
	} {
		if _, err := PutGroup(seed, g); !errors.Is(err, ErrInvalidItem) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, x := range map[string]Tag{
		"bad code":             {Code: "1x"},
		"opened twice":         {Code: "x", Opens: []string{"level", "level"}},
		"description too long": {Code: "x", Description: Labels{EN: strings.Repeat("a", maxDescription+1)}},
	} {
		if _, err := PutTag(seed, x); !errors.Is(err, ErrInvalidItem) {
			t.Errorf("%s: %v", name, err)
		}
	}

	// A saved item replaces its own in place; the body it came from is untouched.
	level, _ := seed.Group("level")
	level.Min = 1
	next, err := PutGroup(seed, level)
	if got, _ := next.Group("level"); err != nil || got.Min != 1 || slices.IndexFunc(next.Groups, func(g Group) bool { return g.Code == "level" }) != slices.IndexFunc(seed.Groups, func(g Group) bool { return g.Code == "level" }) {
		t.Fatalf("PutGroup = %+v, %v", got, err)
	}
	if was, _ := seed.Group("level"); was.Min != 0 {
		t.Error("PutGroup changed the body it was given")
	}

	// Deleting takes the item out of every list naming it.
	without, err := DeleteGroup(seed, "level")
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range without.Tags {
		if slices.Contains(x.Opens, "level") {
			t.Errorf("%s still opens level", x.Code)
		}
	}
	without, err = DeleteTag(seed, "tig")
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range without.Groups {
		if slices.Contains(g.Tags, "tig") {
			t.Errorf("%s still lists tig", g.Code)
		}
	}
	if _, err := DeleteTag(seed, "nope"); !errors.Is(err, ErrItemNotFound) {
		t.Errorf("delete missing: %v", err)
	}
	// CheckDraft finds the published tag gone (the service never lets it go).
	if p := CheckDraft(without, seed); !slices.Contains(p, Problem{Code: ProblemPublishedRemoved, Item: "tag:tig"}) {
		t.Errorf("CheckDraft = %v", p)
	}

	// Diff: words, links and a rule, each its own change, with their fields.
	pf, _ := seed.Tag("pipefitter")
	pf.Labels.LT, pf.Opens = "Vamzdynininkas", []string{"pf_skills"}
	d, _ := PutTag(seed, pf)
	other, _ := d.Group("other")
	other.Groups, other.Min = []string{"systems", "cutting", "pipes", "driving", "leadership"}, 1
	d, _ = PutGroup(d, other)
	got := Diff(seed, d)
	want := []Change{
		{Kind: ChangeRule, Item: "group:other", Fields: []string{"min"}},
		{Kind: ChangeLinks, Item: "group:other", Fields: []string{"groups"}},
		{Kind: ChangeEdited, Item: "tag:pipefitter", Fields: []string{"labels"}},
		{Kind: ChangeLinks, Item: "tag:pipefitter", Fields: []string{"opens"}},
	}
	if len(got) != len(want) {
		t.Fatalf("Diff = %+v", got)
	}
	for i := range want {
		if got[i].Kind != want[i].Kind || got[i].Item != want[i].Item || !slices.Equal(got[i].Fields, want[i].Fields) {
			t.Errorf("change %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

// TestPutLayout: places only for groups the topology has, within bounds; the
// others kept; no change Diff sees.
func TestPutLayout(t *testing.T) {
	seed := Seed()
	if _, err := PutLayout(seed, map[string]Point{"nope": {}}); !errors.Is(err, ErrInvalidItem) {
		t.Errorf("unknown group: %v", err)
	}
	if _, err := PutLayout(seed, map[string]Point{"level": {X: maxPlace + 1}}); !errors.Is(err, ErrInvalidItem) {
		t.Errorf("out of bounds: %v", err)
	}
	one, err := PutLayout(seed, map[string]Point{"level": {X: 300, Y: 40}})
	if err != nil {
		t.Fatal(err)
	}
	two, err := PutLayout(one, map[string]Point{"methods": {X: 600, Y: 40}})
	if err != nil || two.Layout["level"] != (Point{X: 300, Y: 40}) || two.Layout["methods"] != (Point{X: 600, Y: 40}) {
		t.Fatalf("layout = %v, %v", two.Layout, err)
	}
	if len(seed.Layout) != 0 {
		t.Error("PutLayout changed the body it was given")
	}
	if changes := Diff(seed, two); len(changes) != 0 {
		t.Errorf("a layout is a change: %+v", changes)
	}
	// Deleting a group takes its place with it.
	g, _ := PutGroup(two, Group{Code: "stray", Choice: Many})
	g, _ = PutLayout(g, map[string]Point{"stray": {X: 1, Y: 1}})
	if g, _ = DeleteGroup(g, "stray"); len(g.Layout) != 2 {
		t.Errorf("layout after delete = %v", g.Layout)
	}
}
