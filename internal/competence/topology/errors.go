package topology

import "github.com/remisb/foundation/kit/apperr"

var (
	// ErrNotFound is a version number that does not exist.
	ErrNotFound = apperr.New(apperr.NotFound, "topology.not_found", "topology version not found")
	// ErrNonePublished is a database with no published version; migration 0092
	// seeds version 1 and the API's start-up puts it back in an emptied one.
	ErrNonePublished = apperr.New(apperr.NotFound, "topology.none_published", "no topology version is published")
)
