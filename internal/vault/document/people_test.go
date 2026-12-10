package document

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/vault/identity"
)

// fakePersons holds people with their end day, hold and documents' object
// keys, as the person scope's storage would.
type fakePersons struct {
	mu     sync.Mutex
	people map[uuid.UUID]identity.Retained
	keys   map[uuid.UUID][]string
	events []audit.Event
	// heldSince: a hold set after the listing, through this day (ShredPerson's re-read).
	heldSince map[uuid.UUID]string
	// goneSince: a person shredded by another run after the listing.
	goneSince map[uuid.UUID]bool
}

func newFakePersons() *fakePersons {
	return &fakePersons{people: map[uuid.UUID]identity.Retained{}, keys: map[uuid.UUID][]string{},
		heldSince: map[uuid.UUID]string{}, goneSince: map[uuid.UUID]bool{}}
}

func (f *fakePersons) add(ended string, hold *string, keys ...string) uuid.UUID {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := uuid.New()
	f.people[id] = identity.Retained{EmployeeID: id, EndedOn: ended, HoldUntil: hold}
	f.keys[id] = keys
	return id
}

func (f *fakePersons) RetainedPeople(context.Context) ([]identity.Retained, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]identity.Retained, 0, len(f.people))
	for _, p := range f.people {
		out = append(out, p)
	}
	return out, nil
}

func (f *fakePersons) ShredPerson(_ context.Context, employee uuid.UUID, day string, events func(int) ([]audit.Event, error)) ([]string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.goneSince[employee] {
		return nil, false, nil
	}
	if h, ok := f.heldSince[employee]; ok && h >= day {
		return nil, false, identity.ErrHeld
	}
	keys := f.keys[employee]
	evs, err := events(len(keys))
	if err != nil {
		return nil, false, err // rolled back: nothing shredded
	}
	f.events = append(f.events, evs...)
	delete(f.people, employee)
	delete(f.keys, employee)
	return keys, true, nil
}

// forgetter is the AI usage ledger: whom it cleared, or an error.
type forgetter struct {
	mu      sync.Mutex
	cleared []uuid.UUID
	err     error
}

func (f *forgetter) ClearEmployee(_ context.Context, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.cleared = append(f.cleared, id)
	return nil
}

func ptrTo(s string) *string { return &s }

// A person is shredded on the exact day their period ends (36 months after
// the day their employment ended), not the day before, and a Legal Hold keeps
// them through its last day (today is 2026-11-24): Personnel files' rule
// (ADR 0010 decision 4). Month ends and leap days are pinned against the
// database by TestPostgresRetentionDueDays (internal/personnel/document).
func TestShredPeopleDueEdges(t *testing.T) {
	for _, tc := range []struct {
		name  string
		ended string
		hold  *string
		want  int
	}{
		{"due today", "2023-11-24", nil, 1},
		{"due tomorrow", "2023-11-25", nil, 0},
		{"held through today", "2023-11-24", ptrTo("2026-11-24"), 0},
		{"a hold that ended yesterday", "2023-11-24", ptrTo("2026-11-23"), 1},
		{"long since due", "2020-02-29", nil, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture()
			persons := newFakePersons()
			f.svc.persons = persons
			persons.add(tc.ended, tc.hold, "personnel/a")
			res, err := f.svc.ShredPeopleDue(context.Background(), 36, slog.New(slog.NewTextHandler(io.Discard, nil)))
			if err != nil || res.People != tc.want || res.Failed != 0 {
				t.Errorf("shredded %+v (%v), want %d", res, err, tc.want)
			}
		})
	}
}

// Shredding a person records personnel.file_shredded on the employee by no
// one, with the documents and the period (the A16-1 payload), deletes their
// objects (copies and kept scans) and clears them from AI usage; run again,
// it finds nothing. A hold set or a person shredded since the listing is
// skipped, neither counted nor cleared; a failed clearing is logged, not
// counted.
func TestShredPeopleDue(t *testing.T) {
	ctx := context.Background()
	f := newFixture()
	persons := newFakePersons()
	ai := &forgetter{}
	WithPersonRetention(persons, ai)(f.svc)
	f.store.files["personnel/1"], f.store.files["personnel-scans/2"] = []byte("x"), []byte("y")
	due := persons.add("2020-01-01", nil, "personnel/1", "personnel-scans/2")
	held := persons.add("2020-01-01", nil, "personnel/3")
	persons.heldSince[held] = "2027-01-01"
	gone := persons.add("2020-01-01", nil, "personnel/4")
	persons.goneSince[gone] = true
	persons.add("2026-01-01", nil, "personnel/5") // not due

	var log bytes.Buffer
	res, err := f.svc.ShredPeopleDue(ctx, 36, slog.New(slog.NewTextHandler(&log, nil)))
	if err != nil || res.People != 1 || res.Failed != 0 {
		t.Fatalf("shredded %+v, %v", res, err)
	}
	if len(f.store.files) != 0 {
		t.Errorf("objects left: %v", f.store.files)
	}
	if len(ai.cleared) != 1 || ai.cleared[0] != due {
		t.Errorf("AI usage cleared %v, want only %v", ai.cleared, due)
	}
	if len(persons.events) != 1 {
		t.Fatalf("events %+v", persons.events)
	}
	ev := persons.events[0]
	if ev.Event != identity.EventFileShredded || ev.EntityType != "employee" || ev.EntityID != due || ev.ActorUserID != nil ||
		ev.Before != nil || string(ev.After) != `{"documents":2,"retention_months":36}` {
		t.Errorf("event = %s %s %v %v %s %s", ev.Event, ev.EntityType, ev.EntityID, ev.ActorUserID, ev.Before, ev.After)
	}
	if res, _ := f.svc.ShredPeopleDue(ctx, 36, slog.New(slog.NewTextHandler(io.Discard, nil))); res.People != 0 || res.Failed != 0 {
		t.Errorf("run again = %+v", res)
	}

	// Clearing AI usage failing: logged, the person still shredded and counted.
	ai.err = errors.New("ledger down")
	persons.add("2020-01-01", nil)
	log.Reset()
	if res, err := f.svc.ShredPeopleDue(ctx, 36, slog.New(slog.NewTextHandler(&log, nil))); err != nil || res.People != 1 || res.Failed != 0 {
		t.Errorf("with the ledger down = %+v, %v", res, err)
	}
	if !strings.Contains(log.String(), "clearing a shredded person from AI usage failed") {
		t.Errorf("log = %s", log.String())
	}

	if _, err := f.svc.ShredPeopleDue(ctx, 0, slog.New(slog.NewTextHandler(io.Discard, nil))); err == nil {
		t.Error("a period of no months was taken")
	}
	// Without the person scope's storage the run fails, never reporting
	// nothing to do while people are due.
	if _, err := newFixture().svc.ShredPeopleDue(ctx, 36, slog.New(slog.NewTextHandler(io.Discard, nil))); err == nil {
		t.Error("without persons: no error")
	}
}
