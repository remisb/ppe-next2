// Package audit writes the append-only audit trail (migration 0002). It is
// infrastructure, not a domain service: services decide what to record and
// build the Event; repositories call Insert inside the same SQL transaction as
// the change, so an event exists exactly when its change committed.
package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

// Event is one audit row. Before and After are JSON snapshots of the changed
// fields; either may be nil (creation has no before).
type Event struct {
	ID          uuid.UUID
	ActorUserID *uuid.UUID // nil only for public, token-authorised actions
	Event       string     // e.g. "catalogue.price_changed"
	EntityType  string     // e.g. "catalogue_item"
	EntityID    uuid.UUID
	OccurredAt  time.Time
	Before      json.RawMessage
	After       json.RawMessage
}

// New builds an Event, marshalling before and after. Pass nil for an absent side.
func New(id uuid.UUID, actor *uuid.UUID, event, entityType string, entityID uuid.UUID, at time.Time, before, after any) (Event, error) {
	b, err := marshal(before)
	if err != nil {
		return Event{}, fmt.Errorf("audit before: %w", err)
	}
	a, err := marshal(after)
	if err != nil {
		return Event{}, fmt.Errorf("audit after: %w", err)
	}
	return Event{
		ID: id, ActorUserID: actor, Event: event, EntityType: entityType,
		EntityID: entityID, OccurredAt: at, Before: b, After: a,
	}, nil
}

// marshal is v as JSON, or nil (SQL NULL) for nil.
func marshal(v any) (json.RawMessage, error) {
	if v == nil {
		return nil, nil
	}
	return json.Marshal(v)
}

// Execer is satisfied by pgx.Tx, *pgxpool.Pool and *pgx.Conn.
type Execer interface {
	// Exec runs sql with args.
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Insert writes ev. Call it with the transaction that makes the audited
// change, and the context of the request that made it: Insert records that
// request's ID, sign-in and source (RequestFrom).
func Insert(ctx context.Context, db Execer, ev Event) error {
	req := RequestFrom(ctx)
	var requestID *string
	if req.ID != "" {
		requestID = &req.ID
	}
	var sessionID *uuid.UUID
	if req.SessionID != uuid.Nil {
		sessionID = &req.SessionID
	}
	_, err := db.Exec(ctx, `
		INSERT INTO audit_events (id, actor_user_id, event, entity_type, entity_id, occurred_at, before, after,
			request_id, session_id, source)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		ev.ID, ev.ActorUserID, ev.Event, ev.EntityType, ev.EntityID, ev.OccurredAt, nullJSON(ev.Before), nullJSON(ev.After),
		requestID, sessionID, string(req.Source))
	return err
}

// InsertAll writes evs in order (see Insert).
func InsertAll(ctx context.Context, db Execer, evs []Event) error {
	for _, ev := range evs {
		if err := Insert(ctx, db, ev); err != nil {
			return err
		}
	}
	return nil
}

// nullJSON keeps an absent side, nil or empty, as SQL NULL rather than the
// JSON literal null.
func nullJSON(b json.RawMessage) any {
	if len(b) == 0 {
		return nil
	}
	return []byte(b)
}
