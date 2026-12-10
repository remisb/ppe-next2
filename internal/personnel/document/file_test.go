package document

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func ptr(s string) *string { return &s }

func savedPassport(t *testing.T, svc *Service) Document {
	t.Helper()
	d, err := svc.Save(context.Background(), passportParams(t, jonas, uuid.Nil), uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestShowRecordsBeforeItOpens(t *testing.T) {
	svc, repo, store := newTestService(t)
	doc := savedPassport(t, svc)
	actor := uuid.New()
	shown, err := svc.Show(context.Background(), doc.ID, actor, EveryDocument)
	if err != nil {
		t.Fatal(err)
	}
	if shown.Fields.Number != "91234567" || shown.Fields.PersonalCode != "33309240064" || shown.Document.ID != doc.ID {
		t.Errorf("shown = %+v", shown)
	}
	last := repo.events[len(repo.events)-1]
	if last.Event != EventShown || *last.ActorUserID != actor || !strings.Contains(string(last.After), `"shown":"fields"`) {
		t.Errorf("event = %s %s", last.Event, last.After)
	}

	jpg, err := svc.ShowCopy(context.Background(), doc.ID, SidePage, actor, EveryDocument)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(jpg, []byte{0xff, 0xd8}) {
		t.Error("the copy did not open to a JPEG")
	}
	if last := repo.events[len(repo.events)-1]; !strings.Contains(string(last.After), `"shown":"page"`) {
		t.Errorf("copy event = %s", last.After)
	}
	if _, err := svc.ShowCopy(context.Background(), doc.ID, SideFront, actor, EveryDocument); !errors.Is(err, ErrNotFound) {
		t.Errorf("a side it has not = %v", err)
	}
	// A changed object does not open, and nothing is recorded as shown.
	for k, v := range store.objects {
		v[len(v)-1] ^= 1
		store.objects[k] = v
	}
	n := len(repo.events)
	if _, err := svc.ShowCopy(context.Background(), doc.ID, SidePage, actor, EveryDocument); !errors.Is(err, ErrUnopenable) {
		t.Errorf("a changed object = %v, want ErrUnopenable", err)
	}
	if len(repo.events) != n {
		t.Error("a copy that did not open was recorded as shown")
	}
	noLeak(t, repo, store, "91234567", "33309240064")
}

// A reader without personnel.document.write sees only the documents on the
// Employee Record (D11): the others are not listed, and are not found to
// show, before anything is opened or recorded.
func TestOnRecordOnlySeesTheEmployeeRecord(t *testing.T) {
	ctx := context.Background()
	svc, repo, _ := newTestService(t)
	doc := savedPassport(t, svc)
	actor := uuid.New()
	n := len(repo.events)
	if docs, err := svc.Documents(ctx, doc.EmployeeID, OnRecordOnly); err != nil || len(docs) != 0 {
		t.Errorf("off the record: %d documents, %v", len(docs), err)
	}
	if _, err := svc.Show(ctx, doc.ID, actor, OnRecordOnly); !errors.Is(err, ErrNotFound) {
		t.Errorf("Show off the record = %v, want not found", err)
	}
	if _, err := svc.ShowCopy(ctx, doc.ID, SidePage, actor, OnRecordOnly); !errors.Is(err, ErrNotFound) {
		t.Errorf("ShowCopy off the record = %v, want not found", err)
	}
	if len(repo.events) != n {
		t.Error("a document not seen was recorded as shown")
	}
	if docs, err := svc.Documents(ctx, doc.EmployeeID, EveryDocument); err != nil || len(docs) != 1 {
		t.Errorf("every document: %d, %v", len(docs), err)
	}
	if err := svc.SetEmployeeRecord(ctx, doc.ID, true, actor); err != nil {
		t.Fatal(err)
	}
	if docs, err := svc.Documents(ctx, doc.EmployeeID, OnRecordOnly); err != nil || len(docs) != 1 {
		t.Errorf("on the record: %d documents, %v", len(docs), err)
	}
	if _, err := svc.Show(ctx, doc.ID, actor, OnRecordOnly); err != nil {
		t.Errorf("Show on the record = %v", err)
	}
}

func TestEmployeeRecordSwitchAndRemove(t *testing.T) {
	svc, repo, store := newTestService(t)
	doc := savedPassport(t, svc)
	actor := uuid.New()
	n := len(repo.events)
	if err := svc.SetEmployeeRecord(context.Background(), doc.ID, false, actor); err != nil || len(repo.events) != n {
		t.Errorf("no change = %v, %d events", err, len(repo.events)-n)
	}
	if err := svc.SetEmployeeRecord(context.Background(), doc.ID, true, actor); err != nil {
		t.Fatal(err)
	}
	if !repo.documents[doc.ID].OnEmployeeRecord || repo.events[len(repo.events)-1].Event != EventUpdated {
		t.Error("Add to Employee Record did not change")
	}
	if err := svc.Remove(context.Background(), doc.ID, actor); err != nil {
		t.Fatal(err)
	}
	if len(store.objects) != 0 || repo.events[len(repo.events)-1].Event != EventRemoved {
		t.Errorf("after Remove: %d objects, last event %s", len(store.objects), repo.events[len(repo.events)-1].Event)
	}
	if _, err := svc.Show(context.Background(), doc.ID, actor, EveryDocument); !errors.Is(err, ErrNotFound) {
		t.Errorf("Show of a removed document = %v", err)
	}
	if err := svc.Remove(context.Background(), doc.ID, actor); !errors.Is(err, ErrNotFound) {
		t.Errorf("removing twice = %v", err)
	}
}

// Mark Employment Ended and the Legal Hold are set here and recorded; the
// shredding they decide is the vault's (internal/vault/document,
// ShredPeopleDue, since A16-5), tested there and in the Postgres tests.
func TestRetentionAndLegalHold(t *testing.T) {
	svc, repo, _ := newTestService(t)
	doc := savedPassport(t, svc)
	emp, actor := doc.EmployeeID, uuid.New()
	ctx := context.Background()

	if _, err := svc.SetEmploymentEnded(ctx, uuid.New(), ptr("2023-01-01"), actor); !errors.Is(err, ErrNotFound) {
		t.Errorf("an employee without a file = %v", err)
	}
	if _, err := svc.SetEmploymentEnded(ctx, emp, ptr("2027-01-01"), actor); !errors.Is(err, ErrInvalid) {
		t.Errorf("an end in the future = %v", err)
	}
	if _, err := svc.SetEmploymentEnded(ctx, emp, ptr("2024-01-01"), actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetEmploymentEnded(ctx, emp, ptr("2023-01-01"), actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetHold(ctx, emp, ptr("2027-06-30"), "", actor); !errors.Is(err, ErrInvalid) {
		t.Errorf("a hold without a reason = %v", err)
	}
	if _, err := svc.SetHold(ctx, emp, ptr("2027-06-30"), "Labour inspectorate check", actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetHold(ctx, emp, nil, "", actor); err != nil {
		t.Fatal(err)
	}
	if r := repo.retention[emp]; r.EmploymentEndedOn == nil || *r.EmploymentEndedOn != "2023-01-01" || r.HoldUntil != nil {
		t.Errorf("retention = %+v", r)
	}
	var names []string
	for _, e := range repo.events {
		names = append(names, e.Event)
	}
	want := []string{EventEmploymentEnded, EventEmploymentEnded, EventHoldSet, EventHoldCleared}
	if got := strings.Join(names[len(names)-len(want):], ","); got != strings.Join(want, ",") {
		t.Errorf("events = %v", names)
	}
}

func TestRemoveErasesTheScanSavedAsTheDocument(t *testing.T) {
	svc, repo, store := newTestService(t)
	scanID := uuid.New()
	p := passportParams(t, jonas, uuid.Nil)
	p.ScanID = scanID
	doc, err := svc.Save(context.Background(), p, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if repo.scans[doc.ID] != scanID {
		t.Fatalf("Save linked scan %v, want %v", repo.scans[doc.ID], scanID)
	}
	scanObject := "personnel-scans/" + scanID.String()
	store.objects[scanObject] = []byte("sealed")
	if err := svc.Remove(context.Background(), doc.ID, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.objects[scanObject]; ok {
		t.Error("the scan saved as the removed document kept its object")
	}
}
