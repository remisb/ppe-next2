package topology

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

// An item being edited in the draft is locked for other editors (ADR 0011
// decision 13, slice Q6). There is no push channel: the editor renews its
// lock every 30 seconds while its form holds unsaved changes, and a lock
// lapses LockTTL after its last renewal (a closed tab included).
const LockTTL = 2 * time.Minute

// Lock is one item's lock: its own id (a renew and a save present it), its
// holder, when it was taken and last renewed. ExpiresAt, Mine and Name are
// the answer's: when it lapses, whether the reader holds it, and the
// holder's name (filled in by the API, which may read users).
type Lock struct {
	Item      string    `json:"item"`
	ID        uuid.UUID `json:"lock"`
	UserID    uuid.UUID `json:"user_id"`
	TakenAt   time.Time `json:"taken_at"`
	RenewedAt time.Time `json:"renewed_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Mine      bool      `json:"mine"`
	Name      string    `json:"name"`
}

// Live reports whether the lock still holds at now.
func (l Lock) Live(now time.Time) bool { return now.Before(l.RenewedAt.Add(LockTTL)) }

// Locks are the draft's locks by item ("group:<code>", "tag:<code>").
type Locks map[string]Lock

// ItemOf is the item a group or tag code names, refused when it is not one.
func ItemOf(kind, code string) (string, error) {
	if (kind != "group" && kind != "tag") || !codeFormat.MatchString(code) {
		return "", fmt.Errorf("%w: item %s:%s", ErrInvalidItem, kind, code)
	}
	return kind + ":" + code, nil
}

// hasItem reports whether the draft has the item.
func hasItem(t Topology, item string) bool {
	switch {
	case len(item) > 6 && item[:6] == "group:":
		_, ok := t.Group(item[6:])
		return ok
	case len(item) > 4 && item[:4] == "tag:":
		_, ok := t.Tag(item[4:])
		return ok
	}
	return false
}

// mayWrite decides a save of item by actor: with lock, it must be the item's
// current lock and actor's (live or lapsed, but not replaced: Take over, a
// lapsed lock taken by another, or a save made over it while lapsed made it
// ErrLockLost); without one, nobody else may hold the item now (ErrLocked).
// A save without a lock ends another's lapsed lock (it reports true), so its
// holder's later renew or save cannot overwrite it unseen.
func mayWrite(locks Locks, item string, lock *uuid.UUID, actor uuid.UUID, now time.Time) (endLapsed bool, err error) {
	cur, ok := locks[item]
	if lock != nil {
		if !ok || cur.ID != *lock || cur.UserID != actor {
			return false, ErrLockLost
		}
		return false, nil
	}
	if ok && cur.UserID != actor {
		if cur.Live(now) {
			return false, ErrLocked
		}
		return true, nil
	}
	return false, nil
}
