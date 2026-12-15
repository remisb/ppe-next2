package employee

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/remisb/foundation/kit"

	"github.com/remisb/ppe-next2/internal/audit"
)

// An employee's data is two field groups (ResourceType's, as the Authorizer
// masks them): the size defaults (FieldSizes, read with employee.size.read)
// and the profile (FieldProfile: code, notes, preferred language, photos,
// Migris, and the birth date, nationality and sex from an identity document; read with
// employee.profile.read). The name is everyone's: Create Order, Orders and
// search need it. Changing either takes its write action. A third group,
// FieldQualifications (read with competence.qualification.read), is the
// Competence context's (ADR 0011): its events show on the person's Changes
// only to its readers, and a merge's count of them likewise. cmd/api configures
// the Authorizer's groups and TestDomainActionsAreTheCatalogues keeps these
// names the catalogue's.
const (
	ResourceType = "employee"
	FieldProfile = "profile"
	FieldSizes   = "size"
	// FieldQualifications is a person's qualifications, which Competence keeps.
	FieldQualifications = "qualification"
	// qualificationEvents is the prefix of Competence's events on a person.
	qualificationEvents = "competence.qualification"

	ActionProfileWrite kit.Action = "employee.profile.write"
	ActionSizesWrite   kit.Action = "employee.size.write"
)

// sight is what of an employee's data a reader's mask lets them see.
type sight struct {
	Sizes          bool
	Profile        bool
	Qualifications bool
}

func sightOf(m kit.FieldMask) sight {
	return sight{Sizes: m.Readable(FieldSizes), Profile: m.Readable(FieldProfile), Qualifications: m.Readable(FieldQualifications)}
}

// Show is e as a reader with mask m may see it: what they may not see is
// blank, as if never recorded.
func Show(e Employee, m kit.FieldMask) Employee {
	s := sightOf(m)
	if !s.Sizes {
		e.HeightCm, e.ClothingSize, e.ShoeSize = nil, nil, nil
	}
	if !s.Profile {
		e.Code, e.Notes, e.PreferredLanguage, e.DefaultPhotoID = nil, "", nil, nil
		e.BirthDate, e.Nationality, e.Sex, e.Migris = nil, nil, nil, nil
	}
	return e
}

// profileDetails are employee.updated's keys that are the profile's; the
// name's are everyone's.
var profileDetails = []string{"code", "preferred_language", "notes_changed"}

// sizeDetails are employee.merged's keys that are the size defaults'.
var sizeDetails = []string{"height_cm", "clothing_size", "shoe_size"}

// Changes is an employee's Changes as the reader may see them: without
// Sizes, no size changes and no sizes on employee.created; without Profile,
// no code, language or notes in employee.updated (an event left with nothing
// is left out), and none of the photos' or Migris's events. employee.merged keeps only
// what the reader may see of the fields it changed, and the moved photos' ids
// only with Profile. Personnel files' events
// (personnel.*) are theirs to decide (ADR 0007) and pass as they are.
func Changes(es []audit.Entry, m kit.FieldMask) []audit.Entry {
	s := sightOf(m)
	out := make([]audit.Entry, 0, len(es))
	for _, e := range es {
		switch {
		case e.Event == EventSizesChanged && !s.Sizes:
			continue
		case e.Event == EventCreated && !s.Sizes:
			e.Before, e.After = nil, nil
		case e.Event == EventUpdated && !s.Profile:
			before, after := withoutKeys(e.Before, profileDetails), withoutKeys(e.After, profileDetails)
			if isEmptyObject(after) {
				continue
			}
			e.Before, e.After = before, after
		case !s.Profile && (strings.HasPrefix(e.Event, "employee.photo_") || strings.HasPrefix(e.Event, "employee.migris_")):
			continue
		case !s.Qualifications && strings.HasPrefix(e.Event, qualificationEvents):
			continue
		case e.Event == EventMerged:
			var hidden []string
			if !s.Profile {
				hidden = append(hidden, profileDetails...)
				hidden = append(hidden, "photos", "migris_submitted_on")
			}
			if !s.Sizes {
				hidden = append(hidden, sizeDetails...)
			}
			if !s.Qualifications {
				hidden = append(hidden, "qualifications")
			}
			e.Before, e.After = withoutKeys(e.Before, hidden), withoutKeys(e.After, hidden)
		}
		out = append(out, e)
	}
	return out
}

// withoutKeys is the JSON object raw without keys; anything else is returned as it is.
func withoutKeys(raw json.RawMessage, keys []string) json.RawMessage {
	var m map[string]json.RawMessage
	if len(raw) == 0 || json.Unmarshal(raw, &m) != nil || m == nil {
		return raw
	}
	for _, k := range keys {
		delete(m, k)
	}
	b, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return b
}

// isEmptyObject says whether raw is empty or the JSON object {}.
func isEmptyObject(raw json.RawMessage) bool {
	var m map[string]json.RawMessage
	return len(raw) == 0 || (json.Unmarshal(raw, &m) == nil && len(m) == 0)
}

// rights is which of an employee's data a writer may change: the size
// defaults with employee.size.write, the profile and name with
// employee.profile.write (Add New Employee, Edit Employee, photos).
type rights struct {
	Sizes   bool
	Profile bool
}

// rightsOf is what who may change, as the Authorizer answers it.
func (s *Service) rightsOf(ctx context.Context, who kit.Principal) rights {
	r := kit.Resource{Type: ResourceType}
	return rights{Sizes: s.authz.Can(ctx, who, ActionSizesWrite, r), Profile: s.authz.Can(ctx, who, ActionProfileWrite, r)}
}
