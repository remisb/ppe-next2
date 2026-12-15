package topology

import (
	"time"

	"github.com/google/uuid"
)

// Version states: one draft at most, and published versions, which never change.
const (
	Draft     = "draft"
	Published = "published"
)

// SeedNote is version 1's note, which migration 0092 wrote.
const SeedNote = "seeded by migration"

// Summary is a version without its body: the version list's row.
type Summary struct {
	Number int    `json:"number"`
	State  string `json:"state"`
	Note   string `json:"note"`
	// The user fields are nil for the seed, which no user made.
	CreatedAt         time.Time  `json:"created_at"`
	CreatedByUserID   *uuid.UUID `json:"created_by_user_id"`
	UpdatedAt         time.Time  `json:"updated_at"`
	UpdatedByUserID   *uuid.UUID `json:"updated_by_user_id"`
	PublishedAt       *time.Time `json:"published_at"`
	PublishedByUserID *uuid.UUID `json:"published_by_user_id"`
}

// Version is one version of the topology.
type Version struct {
	Summary
	Body Topology `json:"body"`
}
