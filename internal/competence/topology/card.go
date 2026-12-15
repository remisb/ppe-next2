package topology

import (
	"slices"
	"strings"
)

// Holding is one tag a person holds (ADR 0011 decision 14): the path of the
// group it is held in, the tag, the record inside a record group, and Main or
// Additional for a position.
type Holding struct {
	// Path is the top-level group's code, then each step down to the group:
	// a child group's code, or a held tag's code and the code of a group it
	// opens ("positions/steel_fitter/level", "other/cutting").
	Path string `json:"path"`
	Tag  string `json:"tag"`
	// Record is a record's id inside a record group (Welding Capability), else empty.
	Record string `json:"record,omitempty"`
	// Role is Main or Additional on a position (a tag of the Positions group), else empty.
	Role string `json:"role,omitempty"`
}

// Roles of a held position.
const (
	RoleMain       = "main"
	RoleAdditional = "additional"
)

// Finding is a problem (saving is refused) or a warning (saving goes ahead)
// about a person's choices.
type Finding struct {
	Code   string `json:"code"`
	Path   string `json:"path,omitempty"`
	Tag    string `json:"tag,omitempty"`
	Record string `json:"record,omitempty"`
}

// Validate's finding codes (docs/specs/qualification-topology-service.md, "A person's choices").
const (
	FindingUnknownPath      = "unknown_path"
	FindingUnknownTag       = "unknown_tag"
	FindingRetired          = "retired"
	FindingNotOpened        = "not_opened"
	FindingDuplicate        = "duplicate"
	FindingRecordMissing    = "record_missing"
	FindingRecordUnexpected = "record_unexpected"
	FindingRoleMissing      = "role_missing"
	FindingRoleUnexpected   = "role_unexpected"
	FindingMainMissing      = "main_missing"
	FindingMainTwice        = "main_twice"
	FindingTooMany          = "too_many"
	FindingTooFew           = "too_few"
	// Warnings.
	FindingNoPosition          = "no_position"
	FindingWelderWithoutRecord = "welder_without_welding"
)

// Result is what Validate found: problems refuse the save, warnings do not.
type Result struct {
	Problems []Finding `json:"problems"`
	Warnings []Finding `json:"warnings"`
}

// OK reports whether the choices may be saved.
func (r Result) OK() bool { return len(r.Problems) == 0 }

type place struct{ path, record string }

type held struct {
	place
	tag string
}

// step is a tag a path goes through: it must be held at that place.
type step struct {
	at  place
	tag string
}

// resolve walks path from its top-level group: the group it ends at, the
// held tags it goes through, whether it crosses a retired item, and whether
// it is inside a record group.
func (t Topology) resolve(path string) (g Group, via []step, retired, inRecord, ok bool) {
	segs := strings.Split(path, "/")
	g, found := t.Group(segs[0])
	if !found || !g.Top {
		return Group{}, nil, false, false, false
	}
	inRecord, retired = g.Record, g.Retired
	at := segs[0]
	for i := 1; i < len(segs); i++ {
		s := segs[i]
		switch {
		case slices.Contains(g.Groups, s):
			at += "/" + s
		case slices.Contains(g.Tags, s) && i+1 < len(segs):
			tg, _ := t.Tag(s)
			if !slices.Contains(tg.Opens, segs[i+1]) {
				return Group{}, nil, false, false, false
			}
			via = append(via, step{place{path: at}, s})
			retired = retired || tg.Retired
			i++
			at += "/" + s + "/" + segs[i]
			s = segs[i]
		default:
			return Group{}, nil, false, false, false
		}
		g, found = t.Group(s)
		if !found || len(via) > MaxDepth*2 {
			return Group{}, nil, false, false, false
		}
		retired = retired || g.Retired
	}
	return g, via, retired, inRecord, true
}

// Validate checks a person's choices against t (ADR 0011 decisions 7, 10, 11,
// 14; the card's rules). kept are the choices as last saved: a retired tag
// may stay held only if it was held before.
func Validate(t Topology, hs []Holding, kept []Holding) Result {
	r := Result{Problems: []Finding{}, Warnings: []Finding{}}
	problem := func(code string, h Holding) {
		r.Problems = append(r.Problems, Finding{Code: code, Path: h.Path, Tag: h.Tag, Record: h.Record})
	}
	wasKept := map[held]bool{}
	for _, h := range kept {
		wasKept[held{place{h.Path, h.Record}, h.Tag}] = true
	}
	holding := map[held]bool{}
	for _, h := range hs {
		holding[held{place{h.Path, h.Record}, h.Tag}] = true
	}

	seen := map[held]bool{}
	counts := map[place]int{}
	mains, positions := 0, 0
	welder, records := false, false
	for _, h := range hs {
		key := held{place{h.Path, h.Record}, h.Tag}
		if seen[key] {
			problem(FindingDuplicate, h)
			continue
		}
		seen[key] = true
		g, via, retiredPath, inRecord, ok := t.resolve(h.Path)
		if !ok {
			problem(FindingUnknownPath, h)
			continue
		}
		if !slices.Contains(g.Tags, h.Tag) {
			problem(FindingUnknownTag, h)
			continue
		}
		tg, _ := t.Tag(h.Tag)
		if (retiredPath || tg.Retired) && !wasKept[key] {
			problem(FindingRetired, h)
		}
		switch {
		case inRecord && h.Record == "":
			problem(FindingRecordMissing, h)
		case !inRecord && h.Record != "":
			problem(FindingRecordUnexpected, h)
		}
		for _, v := range via {
			if !holding[held{place{v.at.path, h.Record}, v.tag}] {
				problem(FindingNotOpened, h)
				break
			}
		}
		if h.Path == PositionsGroup {
			positions++
			switch h.Role {
			case RoleMain:
				mains++
			case RoleAdditional:
			default:
				problem(FindingRoleMissing, h)
			}
			if h.Tag == WelderTag && !tg.Retired {
				welder = true
			}
		} else if h.Role != "" {
			problem(FindingRoleUnexpected, h)
		}
		if inRecord && strings.SplitN(h.Path, "/", 2)[0] == WeldingGroup {
			records = true
		}
		counts[place{h.Path, h.Record}]++
	}

	if mains > 1 {
		r.Problems = append(r.Problems, Finding{Code: FindingMainTwice, Path: PositionsGroup})
	}
	if positions > 0 && mains == 0 {
		r.Problems = append(r.Problems, Finding{Code: FindingMainMissing, Path: PositionsGroup})
	}

	// Each group shown on the card, with each record of a record group.
	recordsOf := map[string][]string{}
	for _, h := range hs {
		if h.Record == "" {
			continue
		}
		top := strings.SplitN(h.Path, "/", 2)[0]
		if !slices.Contains(recordsOf[top], h.Record) {
			recordsOf[top] = append(recordsOf[top], h.Record)
		}
	}
	var walk func(g Group, path, record string, depth int)
	walk = func(g Group, path, record string, depth int) {
		if g.Retired || depth > MaxDepth {
			return
		}
		n := counts[place{path, record}]
		if g.Choice == One && n > 1 {
			r.Problems = append(r.Problems, Finding{Code: FindingTooMany, Path: path, Record: record})
		}
		if n < g.Min {
			r.Problems = append(r.Problems, Finding{Code: FindingTooFew, Path: path, Record: record})
		}
		for _, code := range g.Groups {
			if child, ok := t.Group(code); ok {
				walk(child, path+"/"+code, record, depth+1)
			}
		}
		for _, tc := range g.Tags {
			if !holding[held{place{path, record}, tc}] {
				continue
			}
			tg, _ := t.Tag(tc)
			for _, code := range tg.Opens {
				if opened, ok := t.Group(code); ok {
					walk(opened, path+"/"+tc+"/"+code, record, depth+1)
				}
			}
		}
	}
	for _, g := range t.TopGroups() {
		if g.Record {
			for _, rec := range recordsOf[g.Code] {
				walk(g, g.Code, rec, 1)
			}
			continue
		}
		walk(g, g.Code, "", 1)
	}

	if positions == 0 {
		r.Warnings = append(r.Warnings, Finding{Code: FindingNoPosition, Path: PositionsGroup})
	}
	if welder && !records {
		r.Warnings = append(r.Warnings, Finding{Code: FindingWelderWithoutRecord, Path: PositionsGroup, Tag: WelderTag})
	}
	return r
}
