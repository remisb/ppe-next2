package topology

import (
	"fmt"
	"math"
	"slices"
	"unicode/utf8"
)

// A draft is edited item by item (ADR 0011 decision 13): a group or a tag is
// saved whole, by its code, and the other items stay as they are, so two
// editors of different items never overwrite each other. These are the
// edits, on a body; the service applies them to the draft under its lock.

// clone is a copy of t that shares no list or map with it.
func (t Topology) clone() Topology {
	out := Topology{Format: t.Format, Groups: make([]Group, len(t.Groups)), Tags: make([]Tag, len(t.Tags)), Layout: make(map[string]Point, len(t.Layout))}
	for i, g := range t.Groups {
		g.Groups, g.Tags = slices.Clone(g.Groups), slices.Clone(g.Tags)
		out.Groups[i] = g
	}
	for i, x := range t.Tags {
		x.Opens = slices.Clone(x.Opens)
		out.Tags[i] = x
	}
	for k, v := range t.Layout {
		out.Layout[k] = v
	}
	return out.normalized()
}

// checkGroup refuses a group no draft may hold, whatever Check later finds:
// a code that is not one, or a choice other than one or many, a negative
// minimum, or a list naming an item twice. References to items that do not
// exist yet, and the rest of the rules, are Check draft's.
func checkGroup(g Group) error {
	switch {
	case tooLong(g.Labels, maxLabel) || tooLong(g.Description, maxDescription):
		return fmt.Errorf("%w: a label or description too long", ErrInvalidItem)
	case !codeFormat.MatchString(g.Code):
		return fmt.Errorf("%w: code %q", ErrInvalidItem, g.Code)
	case g.Choice != One && g.Choice != Many:
		return fmt.Errorf("%w: choice %q", ErrInvalidItem, g.Choice)
	case g.Min < 0:
		return fmt.Errorf("%w: min %d", ErrInvalidItem, g.Min)
	case hasDuplicate(g.Groups) || hasDuplicate(g.Tags):
		return fmt.Errorf("%w: an item listed twice", ErrInvalidItem)
	}
	return nil
}

func checkTag(x Tag) error {
	switch {
	case tooLong(x.Labels, maxLabel) || tooLong(x.Description, maxDescription):
		return fmt.Errorf("%w: a label or description too long", ErrInvalidItem)
	case !codeFormat.MatchString(x.Code):
		return fmt.Errorf("%w: code %q", ErrInvalidItem, x.Code)
	case hasDuplicate(x.Opens):
		return fmt.Errorf("%w: a group opened twice", ErrInvalidItem)
	}
	return nil
}

// The longest label and description, in characters, in each language: a
// version's body is at most 1 MB (the table's CHECK).
const (
	maxLabel       = 120
	maxDescription = 1000
)

func tooLong(l Labels, n int) bool {
	return utf8.RuneCountInString(l.EN) > n || utf8.RuneCountInString(l.LT) > n || utf8.RuneCountInString(l.RU) > n
}

func hasDuplicate(codes []string) bool {
	seen := map[string]bool{}
	for _, c := range codes {
		if seen[c] {
			return true
		}
		seen[c] = true
	}
	return false
}

// PutGroup is t with g saved: in its place when its code is there, else last.
func PutGroup(t Topology, g Group) (Topology, error) {
	g.Groups, g.Tags = slices.Clone(g.Groups), slices.Clone(g.Tags)
	if g.Groups == nil {
		g.Groups = []string{}
	}
	if g.Tags == nil {
		g.Tags = []string{}
	}
	if err := checkGroup(g); err != nil {
		return t, err
	}
	out := t.clone()
	if i := slices.IndexFunc(out.Groups, func(x Group) bool { return x.Code == g.Code }); i >= 0 {
		out.Groups[i] = g
	} else {
		out.Groups = append(out.Groups, g)
	}
	return out, nil
}

// PutTag is t with x saved: in its place when its code is there, else last.
func PutTag(t Topology, x Tag) (Topology, error) {
	x.Opens = slices.Clone(x.Opens)
	if x.Opens == nil {
		x.Opens = []string{}
	}
	if err := checkTag(x); err != nil {
		return t, err
	}
	out := t.clone()
	if i := slices.IndexFunc(out.Tags, func(y Tag) bool { return y.Code == x.Code }); i >= 0 {
		out.Tags[i] = x
	} else {
		out.Tags = append(out.Tags, x)
	}
	return out, nil
}

// DeleteGroup is t without the group coded code, nor any list naming it, nor
// its place on the canvas. Only an item new in the draft is deleted; the
// service refuses one that was published (decision 11: retire it).
func DeleteGroup(t Topology, code string) (Topology, error) {
	if _, ok := t.Group(code); !ok {
		return t, ErrItemNotFound
	}
	out := t.clone()
	out.Groups = slices.DeleteFunc(out.Groups, func(g Group) bool { return g.Code == code })
	for i := range out.Groups {
		out.Groups[i].Groups = slices.DeleteFunc(out.Groups[i].Groups, func(c string) bool { return c == code })
	}
	for i := range out.Tags {
		out.Tags[i].Opens = slices.DeleteFunc(out.Tags[i].Opens, func(c string) bool { return c == code })
	}
	delete(out.Layout, code)
	return out, nil
}

// DeleteTag is t without the tag coded code, nor any group listing it.
func DeleteTag(t Topology, code string) (Topology, error) {
	if _, ok := t.Tag(code); !ok {
		return t, ErrItemNotFound
	}
	out := t.clone()
	out.Tags = slices.DeleteFunc(out.Tags, func(x Tag) bool { return x.Code == code })
	for i := range out.Groups {
		out.Groups[i].Tags = slices.DeleteFunc(out.Groups[i].Tags, func(c string) bool { return c == code })
	}
	return out, nil
}

// ProblemPublishedRemoved is a group or tag of the published version the
// draft no longer has: codes are fixed once published (decision 2) and a
// published item is retired, never deleted (decision 11).
const ProblemPublishedRemoved = "published_removed"

// CheckDraft is Check, and every item of published still in draft.
func CheckDraft(draft, published Topology) []Problem {
	out := Check(draft)
	for _, g := range published.Groups {
		if _, ok := draft.Group(g.Code); !ok {
			out = append(out, Problem{Code: ProblemPublishedRemoved, Item: groupItem(g.Code)})
		}
	}
	for _, x := range published.Tags {
		if _, ok := draft.Tag(x.Code); !ok {
			out = append(out, Problem{Code: ProblemPublishedRemoved, Item: tagItem(x.Code)})
		}
	}
	return out
}

// maxPlace bounds a place on the canvas, either way.
const maxPlace = 100_000

// PutLayout is t with the canvas places of the groups in places, the others
// as they were. A place for a group t does not have, or out of bounds, is
// refused. The layout is no part of the rules: Diff never sees it.
func PutLayout(t Topology, places map[string]Point) (Topology, error) {
	for code, p := range places {
		if _, ok := t.Group(code); !ok {
			return t, fmt.Errorf("%w: no group %q", ErrInvalidItem, code)
		}
		if math.IsNaN(p.X) || math.IsNaN(p.Y) || math.Abs(p.X) > maxPlace || math.Abs(p.Y) > maxPlace {
			return t, fmt.Errorf("%w: %q placed at %v", ErrInvalidItem, code, p)
		}
	}
	out := t.clone()
	for code, p := range places {
		out.Layout[code] = p
	}
	return out, nil
}
