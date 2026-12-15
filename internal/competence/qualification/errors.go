package qualification

import (
	"github.com/remisb/foundation/kit/apperr"

	"github.com/remisb/ppe-next2/internal/competence/topology"
)

var (
	// ErrNotFound is a person who is not live (missing, deleted or merged away).
	ErrNotFound = apperr.New(apperr.NotFound, "qualification.person_not_found", "person not found")
	// ErrInvalid is a card that breaks the topology's rules (see InvalidError)
	// or a malformed choice.
	ErrInvalid = apperr.New(apperr.Invalid, "qualification.invalid", "the qualifications break the topology's rules")
	// ErrActorNotFound is an acting user the actor foreign keys do not find.
	ErrActorNotFound = apperr.New(apperr.Unauthenticated, "qualification.actor_not_found", "acting user not found")
)

// InvalidError is a save refused by the topology's rules: the problems, which
// the API answers as findings for the card to show beside each choice.
type InvalidError struct{ Findings []topology.Finding }

func (e *InvalidError) Error() string { return ErrInvalid.Error() }
func (e *InvalidError) Unwrap() error { return ErrInvalid }

// QualificationProblems are the findings the API answers.
func (e *InvalidError) QualificationProblems() []topology.Finding { return e.Findings }
