package topology

import (
	"context"
	"slices"
	"strings"
)

// People answers whose cards there are, for a draft's effects: every live
// person's held tags. It is a port onto the qualification module (wired in
// cmd/api), which reads the topology, so the topology may not import it.
type People interface {
	Holdings(ctx context.Context) ([][]Holding, error)
}

// effects fills in each change's effect on the cards, and answers how many
// cards publishing draft would leave needing a fix: those whose choices
// draft finds a problem in that published does not (decision 10: they keep
// their values until the card is next saved, which then asks for a fix).
// A retired tag counts its holders; any other change, the cards whose new
// problems lie under its item (a path naming its code), the item itself.
func effects(published, draft Topology, cards [][]Holding, changes []Change) int {
	holders := map[string]int{}
	var broken [][]Finding
	for _, hs := range cards {
		seen := map[string]bool{}
		for _, h := range hs {
			if !seen[h.Tag] {
				seen[h.Tag] = true
				holders[h.Tag]++
			}
		}
		before := Validate(published, hs, hs).Problems
		var fresh []Finding
		for _, f := range Validate(draft, hs, hs).Problems {
			if !slices.Contains(before, f) {
				fresh = append(fresh, f)
			}
		}
		if len(fresh) > 0 {
			broken = append(broken, fresh)
		}
	}
	for i, c := range changes {
		kind, code, _ := strings.Cut(c.Item, ":")
		if c.Kind == ChangeRetired && kind == "tag" {
			n := holders[code]
			changes[i].Holders = &n
			continue
		}
		if c.Kind == ChangeNew || c.Kind == ChangeEdited || c.Kind == ChangeRestored {
			continue
		}
		n := 0
		for _, fs := range broken {
			if slices.ContainsFunc(fs, func(f Finding) bool { return mentions(f, kind, code) }) {
				n++
			}
		}
		changes[i].Affected = &n
	}
	return len(broken)
}

// mentions reports whether finding f lies under the group or tag code: a
// segment of its path is the code (groups and tags may share one, as Driving
// does: such a finding counts for both), or it is about the tag itself.
func mentions(f Finding, kind, code string) bool {
	return slices.Contains(strings.Split(f.Path, "/"), code) || (kind == "tag" && f.Tag == code)
}
