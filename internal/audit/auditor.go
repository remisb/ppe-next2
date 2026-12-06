package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/remisb/foundation/kit"
)

// Auditor is the foundation's kit.Auditor over PPE's one trail: a foundation
// module records its events into audit_events, as rows Insert would write,
// so the seals, the purge and the Audit log treat them as any other.
// PPE's own domains keep calling Insert.
type Auditor struct {
	// Now is the time an event without one gets; nil is the current time.
	Now func() time.Time
}

var _ kit.Auditor = Auditor{}

// errNoTx refuses an event without its change's transaction.
var errNoTx = errors.New("audit: record needs the change's transaction")

// eventName is the foundation's own rule for a name: <module>.<event>. It is
// a copy of github.com/remisb/foundation/audit's eventName at v0.12.0,
// unexported there: when the foundation's tag changes, compare the two, or
// this Auditor refuses names its modules may record.
var eventName = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z]([a-z0-9_.]*[a-z0-9])?$`)

// Record writes events in order with tx, the transaction of the change they
// describe, under ctx's request (RequestFrom). It refuses them all, writing
// none, if one breaks the foundation's rules (check). A failed insert's
// error, Postgres's included, is wrapped. Only a nil interface is caught as
// no transaction; a typed nil pgx.Tx panics in Insert.
func (a Auditor) Record(ctx context.Context, tx pgx.Tx, events ...kit.Event) error {
	if tx == nil {
		return errNoTx
	}
	for _, ev := range events {
		if err := check(ev); err != nil {
			return err
		}
	}
	for _, ev := range events {
		if ev.At.IsZero() && a.Now != nil {
			ev.At = a.Now()
		}
		if err := Insert(ctx, tx, fromKit(ev)); err != nil {
			return fmt.Errorf("audit: record %s: %w", ev.Name, err)
		}
	}
	return nil
}

// check refuses an event as the foundation's own Auditor does: a name that
// is not <module>.<event>, no entity type, or no actor; and, for the trail's
// user key, a person's or token's principal with no user behind it, or a
// kind kit does not name.
func check(ev kit.Event) error {
	switch {
	case !eventName.MatchString(ev.Name):
		return fmt.Errorf("audit: event name %q is not <module>.<event>", ev.Name)
	case ev.EntityType == "":
		return fmt.Errorf("audit: event %s names no entity type", ev.Name)
	case ev.Actor.Kind == "":
		return fmt.Errorf("audit: event %s names no actor", ev.Name)
	}
	switch ev.Actor.Kind {
	case kit.PrincipalUser, kit.PrincipalAPIToken, kit.PrincipalAppToken:
		if actorOf(ev.Actor) == uuid.Nil {
			return fmt.Errorf("audit: event %s: a %s principal names no user", ev.Name, ev.Actor.Kind)
		}
	case kit.PrincipalService, kit.PrincipalSystem:
	default:
		return fmt.Errorf("audit: event %s: unknown principal kind %q", ev.Name, ev.Actor.Kind)
	}
	return nil
}

// actorOf is the user behind p: its UserID, or for a user principal its own
// ID when UserID is not set. Never a token's or a service's ID:
// actor_user_id references users.
func actorOf(p kit.Principal) uuid.UUID {
	if p.UserID == uuid.Nil && p.Kind == kit.PrincipalUser {
		return p.ID
	}
	return p.UserID
}

// fromKit is the audit row of a foundation event. The actor is the user
// behind the principal (actorOf); a system or service principal has none. A
// missing ID or time is filled as the domains fill theirs; an empty or JSON
// null side is NULL. Unexported: Record, after check, is the one way in.
func fromKit(ev kit.Event) Event {
	out := Event{
		ID:         ev.ID,
		Event:      ev.Name,
		EntityType: ev.EntityType,
		EntityID:   ev.EntityID,
		OccurredAt: ev.At,
		Before:     absentAsNil(ev.Before),
		After:      absentAsNil(ev.After),
	}
	if actor := actorOf(ev.Actor); actor != uuid.Nil {
		out.ActorUserID = &actor
	}
	if out.ID == uuid.Nil {
		out.ID = uuid.New()
	}
	if out.OccurredAt.IsZero() {
		out.OccurredAt = time.Now().UTC().Truncate(time.Microsecond)
	}
	return out
}

// absentAsNil is b, or nil for an empty side or the JSON literal null (a
// marshalled nil), so either is stored as SQL NULL.
func absentAsNil(b json.RawMessage) json.RawMessage {
	if t := bytes.TrimSpace(b); len(t) == 0 || bytes.Equal(t, []byte("null")) {
		return nil
	}
	return b
}
