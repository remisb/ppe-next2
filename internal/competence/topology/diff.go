package topology

import "slices"

// The kinds of change a draft makes to the version it was started from, as
// the Publish dialog lists them (ADR 0011 decision 13).
const (
	ChangeNew      = "new"      // an item the published version does not have
	ChangeRetired  = "retired"  // retired in the draft
	ChangeRestored = "restored" // retired in the published version, not in the draft
	ChangeEdited   = "edited"   // its labels or description
	ChangeRule     = "rule"     // a group's choice, minimum, top level or record
	ChangeLinks    = "links"    // a group's tags or child groups, or the groups a tag opens
)

// Change is one change of one item. Fields name what changed (labels,
// description, choice, min, top, record, tags, groups, opens). Holders and
// Affected are the effect on people, filled in by the service when it knows
// whose cards there are: Holders, how many hold a retired tag; Affected, how
// many cards the change breaks (decision 10: they keep their values until
// next saved).
type Change struct {
	Kind     string   `json:"kind"`
	Item     string   `json:"item"`
	Fields   []string `json:"fields,omitempty"`
	Holders  *int     `json:"holders,omitempty"`
	Affected *int     `json:"affected,omitempty"`
}

// Diff lists the changes from old to next, the groups first, each in next's order.
func Diff(old, next Topology) []Change {
	out := []Change{}
	for _, g := range next.Groups {
		was, ok := old.Group(g.Code)
		if !ok {
			out = append(out, Change{Kind: ChangeNew, Item: groupItem(g.Code)})
			continue
		}
		out = append(out, changes(groupItem(g.Code), was.Retired, g.Retired, was.Labels != g.Labels, was.Description != g.Description,
			pick(was.Choice != g.Choice, "choice", was.Min != g.Min, "min", was.Top != g.Top, "top", was.Record != g.Record, "record"),
			pick(!slices.Equal(was.Tags, g.Tags), "tags", !slices.Equal(was.Groups, g.Groups), "groups"))...)
	}
	for _, x := range next.Tags {
		was, ok := old.Tag(x.Code)
		if !ok {
			out = append(out, Change{Kind: ChangeNew, Item: tagItem(x.Code)})
			continue
		}
		out = append(out, changes(tagItem(x.Code), was.Retired, x.Retired, was.Labels != x.Labels, was.Description != x.Description,
			nil, pick(!slices.Equal(was.Opens, x.Opens), "opens"))...)
	}
	return out
}

func changes(item string, wasRetired, retired, labels, description bool, rule, links []string) []Change {
	var out []Change
	switch {
	case retired && !wasRetired:
		out = append(out, Change{Kind: ChangeRetired, Item: item})
	case wasRetired && !retired:
		out = append(out, Change{Kind: ChangeRestored, Item: item})
	}
	if edited := pick(labels, "labels", description, "description"); len(edited) > 0 {
		out = append(out, Change{Kind: ChangeEdited, Item: item, Fields: edited})
	}
	if len(rule) > 0 {
		out = append(out, Change{Kind: ChangeRule, Item: item, Fields: rule})
	}
	if len(links) > 0 {
		out = append(out, Change{Kind: ChangeLinks, Item: item, Fields: links})
	}
	return out
}

// pick is the names whose flag is set, from (flag, name) pairs.
func pick(pairs ...any) []string {
	var out []string
	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i].(bool) {
			out = append(out, pairs[i+1].(string))
		}
	}
	return out
}
