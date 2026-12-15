package topology

import (
	"regexp"
	"slices"
)

// Problem is one reason a topology cannot be published, or a person's
// choices saved: a code (the apps say it in words) and the item it is about.
type Problem struct {
	Code string `json:"code"`
	// Item is "group:<code>" or "tag:<code>" for Check, empty for the whole.
	Item string `json:"item,omitempty"`
}

// Check's problem codes (docs/specs/qualification-topology-service.md, "Check").
const (
	ProblemFormat            = "format"
	ProblemBadCode           = "bad_code"
	ProblemDuplicateCode     = "duplicate_code"
	ProblemNoLabel           = "no_label"
	ProblemBadRule           = "bad_rule"
	ProblemUnknownGroup      = "unknown_group"
	ProblemUnknownTag        = "unknown_tag"
	ProblemAmbiguous         = "ambiguous"
	ProblemTopReferenced     = "top_referenced"
	ProblemRecordRule        = "record_rule"
	ProblemPositionsRequired = "positions_required"
	ProblemEmptyGroup        = "empty_group"
	ProblemLoop              = "loop"
	ProblemTooDeep           = "too_deep"
	ProblemUnreachable       = "unreachable"
)

var codeFormat = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

func groupItem(code string) string { return "group:" + code }
func tagItem(code string) string   { return "tag:" + code }

// Check lists what keeps t from being published (ADR 0011 decisions 1–7):
// codes, labels and rules, references, the top-level and record groups, the
// Positions group, loops, depth and reachability. None is a topology that
// may be published.
func Check(t Topology) []Problem {
	c := checker{t: t}
	c.run()
	if c.out == nil {
		return []Problem{}
	}
	return c.out
}

type checker struct {
	t    Topology
	out  []Problem
	seen map[Problem]bool
}

func (c *checker) add(code, item string) {
	p := Problem{Code: code, Item: item}
	if c.seen == nil {
		c.seen = map[Problem]bool{}
	}
	if !c.seen[p] {
		c.seen[p] = true
		c.out = append(c.out, p)
	}
}

func (c *checker) run() {
	t := c.t
	if t.Format != Format {
		c.add(ProblemFormat, "")
	}
	groups := map[string]Group{}
	tags := map[string]Tag{}
	for _, g := range t.Groups {
		if !codeFormat.MatchString(g.Code) {
			c.add(ProblemBadCode, groupItem(g.Code))
		}
		if _, dup := groups[g.Code]; dup {
			c.add(ProblemDuplicateCode, groupItem(g.Code))
			continue
		}
		groups[g.Code] = g
	}
	for _, tg := range t.Tags {
		if !codeFormat.MatchString(tg.Code) {
			c.add(ProblemBadCode, tagItem(tg.Code))
		}
		if _, dup := tags[tg.Code]; dup {
			c.add(ProblemDuplicateCode, tagItem(tg.Code))
			continue
		}
		tags[tg.Code] = tg
	}

	referenced := map[string]bool{}
	for _, g := range t.Groups {
		item := groupItem(g.Code)
		if g.Labels.EN == "" {
			c.add(ProblemNoLabel, item)
		}
		active := 0
		for _, code := range g.Tags {
			tg, ok := tags[code]
			if !ok {
				c.add(ProblemUnknownTag, item)
				continue
			}
			if !tg.Retired {
				active++
			}
			if slices.Contains(g.Groups, code) {
				c.add(ProblemAmbiguous, item)
			}
		}
		if (g.Choice != One && g.Choice != Many) || g.Min < 0 || (g.Choice == One && g.Min > 1) || g.Min > active {
			c.add(ProblemBadRule, item)
		}
		for _, code := range g.Groups {
			if _, ok := groups[code]; !ok {
				c.add(ProblemUnknownGroup, item)
				continue
			}
			referenced[code] = true
		}
		if len(g.Tags) == 0 && len(g.Groups) == 0 {
			c.add(ProblemEmptyGroup, item)
		}
		if g.Record && (!g.Top || len(g.Tags) > 0) {
			c.add(ProblemRecordRule, item)
		}
	}
	for _, tg := range t.Tags {
		if tg.Labels.EN == "" {
			c.add(ProblemNoLabel, tagItem(tg.Code))
		}
		for _, code := range tg.Opens {
			if _, ok := groups[code]; !ok {
				c.add(ProblemUnknownGroup, tagItem(tg.Code))
				continue
			}
			referenced[code] = true
		}
	}
	for _, g := range t.Groups {
		if g.Top && referenced[g.Code] {
			c.add(ProblemTopReferenced, groupItem(g.Code))
		}
	}
	if p, ok := groups[PositionsGroup]; !ok || !p.Top || p.Record || p.Retired {
		c.add(ProblemPositionsRequired, groupItem(PositionsGroup))
	}

	// next is a group's children in the graph: its child groups, then the
	// groups its tags open, in card order; unknown codes are left out.
	next := func(code string) []string {
		g := groups[code]
		var out []string
		for _, child := range g.Groups {
			if _, ok := groups[child]; ok {
				out = append(out, child)
			}
		}
		for _, tc := range g.Tags {
			for _, opened := range tags[tc].Opens {
				if _, ok := groups[opened]; ok {
					out = append(out, opened)
				}
			}
		}
		return out
	}

	// Loops, from every group in order: a child already on the path.
	const (
		white = iota
		grey
		black
	)
	colour := map[string]int{}
	var visit func(code string)
	visit = func(code string) {
		colour[code] = grey
		for _, n := range next(code) {
			switch colour[n] {
			case grey:
				c.add(ProblemLoop, groupItem(n))
			case white:
				visit(n)
			}
		}
		colour[code] = black
	}
	for _, g := range t.Groups {
		if _, ok := groups[g.Code]; ok && colour[g.Code] == white {
			visit(g.Code)
		}
	}

	// Depth and reachability, from each top-level group; a loop is not walked
	// twice, nor a group again at a depth it was walked at or below.
	reached := map[string]bool{}
	reachedTags := map[string]bool{}
	onPath := map[string]bool{}
	deepest := map[string]int{}
	var walk func(code string, depth int)
	walk = func(code string, depth int) {
		if onPath[code] || depth <= deepest[code] {
			return
		}
		deepest[code] = depth
		reached[code] = true
		for _, tc := range groups[code].Tags {
			reachedTags[tc] = true
		}
		if depth > MaxDepth {
			c.add(ProblemTooDeep, groupItem(code))
		}
		onPath[code] = true
		for _, n := range next(code) {
			walk(n, depth+1)
		}
		onPath[code] = false
	}
	for _, g := range t.Groups {
		if g.Top {
			walk(g.Code, 1)
		}
	}
	for _, g := range t.Groups {
		if !reached[g.Code] {
			c.add(ProblemUnreachable, groupItem(g.Code))
		}
	}
	for _, tg := range t.Tags {
		if !reachedTags[tg.Code] {
			c.add(ProblemUnreachable, tagItem(tg.Code))
		}
	}
}
