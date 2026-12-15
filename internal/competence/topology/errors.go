package topology

import "github.com/remisb/foundation/kit/apperr"

var (
	// ErrNotFound is a version number that does not exist.
	ErrNotFound = apperr.New(apperr.NotFound, "topology.not_found", "topology version not found")
	// ErrNonePublished is a database with no published version; migration 0092
	// seeds version 1 and the API's start-up puts it back in an emptied one.
	ErrNonePublished = apperr.New(apperr.NotFound, "topology.none_published", "no topology version is published")
	// ErrNoDraft is an edit, Check, Publish or Discard with no draft: Edit draft starts one.
	ErrNoDraft = apperr.New(apperr.NotFound, "topology.no_draft", "there is no draft of the qualifications topology")
	// ErrItemNotFound is a group or tag the draft does not have.
	ErrItemNotFound = apperr.New(apperr.NotFound, "topology.item_not_found", "no such group or tag in the draft")
	// ErrInvalidItem is a group or tag no draft may hold (a bad code, choice or minimum, an item listed twice).
	ErrInvalidItem = apperr.New(apperr.Invalid, "topology.invalid_item", "the group or tag is not valid")
	// ErrPublishedItem is deleting an item a published version has: it is retired instead (decision 11).
	ErrPublishedItem = apperr.New(apperr.Conflict, "topology.published_item", "a published group or tag is retired, never deleted")
	// ErrDraftChanged is a Publish of a draft changed since its editor last read it.
	ErrDraftChanged = apperr.New(apperr.Conflict, "topology.draft_changed", "the draft changed since you last read it")
	// ErrNotPublishable is a Publish refused by Check draft (see NotPublishableError).
	ErrNotPublishable = apperr.New(apperr.Invalid, "topology.not_publishable", "the draft does not pass Check draft")
	// ErrNoChanges is a Publish of a draft that changes nothing.
	ErrNoChanges = apperr.New(apperr.Invalid, "topology.no_changes", "the draft changes nothing")
	// ErrLocked is an item another editor holds (Q6): Take over, or wait for them.
	ErrLocked = apperr.New(apperr.Conflict, "topology.locked", "another editor is changing this item")
	// ErrLockLost is a renew or save with a lock that is no longer the item's: taken over, or lapsed and taken.
	ErrLockLost = apperr.New(apperr.Conflict, "topology.lock_lost", "your lock on this item was taken over")
	// ErrActorNotFound is an acting user the actor foreign keys do not find.
	ErrActorNotFound = apperr.New(apperr.Unauthenticated, "topology.actor_not_found", "acting user not found")
)

// NotPublishableError is a Publish Check draft refuses: its problems, which
// the API answers for Administration to show beside each item.
type NotPublishableError struct{ Problems []Problem }

func (e *NotPublishableError) Error() string { return ErrNotPublishable.Error() }
func (e *NotPublishableError) Unwrap() error { return ErrNotPublishable }

// TopologyProblems are the problems the API answers.
func (e *NotPublishableError) TopologyProblems() []Problem { return e.Problems }
