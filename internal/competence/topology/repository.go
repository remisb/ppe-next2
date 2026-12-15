package topology

import (
	"context"

	"github.com/remisb/ppe-next2/internal/audit"
)

// Repository stores the versions (competence.topology_versions, migration 0091).
type Repository interface {
	// Latest is the newest published version, or ErrNonePublished.
	Latest(ctx context.Context) (Version, error)
	// List is every version, newest first, without bodies.
	List(ctx context.Context) ([]Summary, error)
	// Get is version n, or ErrNotFound.
	Get(ctx context.Context, n int) (Version, error)
	// Seed writes v when no version exists yet and reports whether it did.
	Seed(ctx context.Context, v Version) (bool, error)
	// Draft is the draft, or ErrNoDraft.
	Draft(ctx context.Context) (Version, error)
	// StartDraft writes the draft start makes from the newest published
	// version (numbered after the last), unless there is a draft already;
	// either way it answers the draft. ErrNonePublished with none published.
	StartDraft(ctx context.Context, start func(latest Version) Version) (Version, error)
	// UpdateDraft locks the draft and its item locks, reads the newest
	// published version, and writes what m makes of the draft (its state,
	// body, updated and published fields) with m's events, in one
	// transaction; a lock m took out of the map is deleted, and a draft
	// published loses its locks. ErrNoDraft.
	UpdateDraft(ctx context.Context, m DraftMutation) (Version, error)
	// Locks are the draft's item locks, live or lapsed. ErrNoDraft.
	Locks(ctx context.Context) (Locks, error)
	// UpdateLocks locks the draft and its item locks and writes what m
	// makes of them: locks put (by item), items whose lock is deleted, and
	// events, in one transaction; it answers the locks after. ErrNoDraft.
	UpdateLocks(ctx context.Context, m LockMutation) (Locks, error)
	// DeleteDraft locks the draft and deletes it with the events m makes. ErrNoDraft.
	DeleteDraft(ctx context.Context, m func(draft Version) ([]audit.Event, error)) error
}

// DraftMutation makes the draft's next state from it, the newest published
// version and the item locks, and the events that record it.
type DraftMutation func(draft, latest Version, locks Locks) (Version, []audit.Event, error)

// LockMutation makes the item locks' next state from the draft and them:
// the locks to put, the items whose lock goes, and the events.
type LockMutation func(draft Version, locks Locks) (put []Lock, del []string, evs []audit.Event, err error)
