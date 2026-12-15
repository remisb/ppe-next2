package topology

import "context"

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
}
