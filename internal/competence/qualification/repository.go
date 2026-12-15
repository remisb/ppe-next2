package qualification

import (
	"context"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/audit"
)

// Mutation computes a card's change from its locked state: the card to write
// and the events. A returned error writes nothing.
type Mutation func(cur Card) (Card, []audit.Event, error)

// Repository stores cards (competence.person_tags, competence.person_cards,
// migration 0093).
type Repository interface {
	// Get is a live person's card (no holdings and version 0 before the
	// first save), or ErrNotFound.
	Get(ctx context.Context, employeeID uuid.UUID) (Card, error)
	// List is every live person's held tags (no card rows), people with none left out.
	List(ctx context.Context) ([]Holdings, error)
	// Update locks the person's card, calls m on it and writes what it
	// returns, the rows added and removed and the events, in one transaction.
	Update(ctx context.Context, employeeID uuid.UUID, m Mutation) (Card, error)
}
