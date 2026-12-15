// Package qualification is a person's qualifications (ADR 0011 decisions 14
// to 16): the tags they hold from the qualifications topology, one row per
// tag by path, checked against the newest published version when saved.
package qualification

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/competence/topology"
)

// The audit event a save writes, on the person (entity "employee", the shared
// kernel's), shown on their Changes to readers of qualifications.
const (
	EventChanged = "competence.qualifications_changed"
	// Entity is the person's audit entity type: People's.
	Entity = "employee"
)

// Events are every event this package writes.
func Events() []string { return []string{EventChanged} }

// Card is a person's qualifications as last saved.
type Card struct {
	EmployeeID uuid.UUID          `json:"employee_id"`
	Holdings   []topology.Holding `json:"holdings"`
	// TopologyVersion is the version the card was last saved against; 0 before the first save.
	TopologyVersion int        `json:"topology_version"`
	UpdatedAt       *time.Time `json:"updated_at"`
	UpdatedByUserID *uuid.UUID `json:"updated_by_user_id"`
}

// Holdings are a person's held tags, as the Employees list reads them for
// its compact line and its filters (Q3).
type Holdings struct {
	EmployeeID uuid.UUID          `json:"employee_id"`
	Holdings   []topology.Holding `json:"holdings"`
}

// View is a card with what the newest published version finds in it: a card
// saved against an older version may break a rule that has tightened since
// (decision 10); it keeps its values until it is next saved.
type View struct {
	Card
	LatestVersion int                `json:"latest_version"`
	Problems      []topology.Finding `json:"problems"`
	Warnings      []topology.Finding `json:"warnings"`
}

var (
	pathFormat = regexp.MustCompile(`^[a-z][a-z0-9_]*(/[a-z][a-z0-9_]*)*$`)
	tagFormat  = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
)

// MaxHoldings is how many tags one card may hold: far more than the topology offers.
const MaxHoldings = 500

// normalize checks each choice's shape (the rules are the topology's) and
// writes a record id in its canonical form.
func normalize(hs []topology.Holding) ([]topology.Holding, error) {
	if len(hs) > MaxHoldings {
		return nil, fmt.Errorf("%w: more than %d choices", ErrInvalid, MaxHoldings)
	}
	out := make([]topology.Holding, 0, len(hs))
	for i, h := range hs {
		h.Path, h.Tag = strings.TrimSpace(h.Path), strings.TrimSpace(h.Tag)
		if !pathFormat.MatchString(h.Path) || len(h.Path) > 400 || !tagFormat.MatchString(h.Tag) {
			return nil, fmt.Errorf("%w: choice %d is malformed", ErrInvalid, i)
		}
		if h.Record != "" {
			id, err := uuid.Parse(h.Record)
			if err != nil {
				return nil, fmt.Errorf("%w: choice %d's record is not an id", ErrInvalid, i)
			}
			h.Record = id.String()
		}
		if h.Role != "" && h.Role != topology.RoleMain && h.Role != topology.RoleAdditional {
			return nil, fmt.Errorf("%w: choice %d's role is neither main nor additional", ErrInvalid, i)
		}
		out = append(out, h)
	}
	return out, nil
}

// key is a choice as compared between two saves: a changed role is a change.
func key(h topology.Holding) string {
	return h.Path + "\x00" + h.Tag + "\x00" + h.Record + "\x00" + h.Role
}

// diff is what next adds to cur and what it removes, each in next's or cur's order.
func diff(cur, next []topology.Holding) (added, removed []topology.Holding) {
	had := map[string]bool{}
	for _, h := range cur {
		had[key(h)] = true
	}
	has := map[string]bool{}
	for _, h := range next {
		has[key(h)] = true
		if !had[key(h)] {
			added = append(added, h)
		}
	}
	for _, h := range cur {
		if !has[key(h)] {
			removed = append(removed, h)
		}
	}
	return added, removed
}

// Described is a choice as the audit trail records it, by codes (they never
// change once published): "positions: pipefitter (main)",
// "positions/pipefitter/level: l1", "welding/process: tig [record 1a2b3c4d]".
func Described(h topology.Holding) string {
	s := h.Path + ": " + h.Tag
	if h.Role != "" {
		s += " (" + h.Role + ")"
	}
	if h.Record != "" {
		s += " [record " + h.Record[:min(8, len(h.Record))] + "]"
	}
	return s
}

func described(hs []topology.Holding) []string {
	out := make([]string, 0, len(hs))
	for _, h := range hs {
		out = append(out, Described(h))
	}
	return out
}

// changedEvent records a save that changed the card: the choices removed and
// added (each left out when there are none), and the version it was checked against.
func changedEvent(employeeID, actor uuid.UUID, at time.Time, added, removed []topology.Holding, version int) (audit.Event, error) {
	before, after := map[string]any{}, map[string]any{"topology_version": version}
	if len(removed) > 0 {
		before["qualifications_removed"] = described(removed)
	}
	if len(added) > 0 {
		after["qualifications_added"] = described(added)
	}
	return audit.New(uuid.New(), &actor, EventChanged, Entity, employeeID, at, before, after)
}

// sorted is hs in a stable order: by path, then record, then tag.
func sorted(hs []topology.Holding) []topology.Holding {
	out := slices.Clone(hs)
	slices.SortStableFunc(out, func(a, b topology.Holding) int {
		return strings.Compare(a.Path+"\x00"+a.Record+"\x00"+a.Tag, b.Path+"\x00"+b.Record+"\x00"+b.Tag)
	})
	return out
}
