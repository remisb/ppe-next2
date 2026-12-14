package employee

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/remisb/ppe-next2/internal/audit"
)

// Submit for Migris, then Update Migris with the answer (WARE-70).
func TestMigris(t *testing.T) {
	svc, repo := newTestService()
	ctx := context.Background()
	e, err := svc.Create(ctx, Params{FirstName: "Ravi", LastName: "Kumar"}, everything, testActor)
	if err != nil {
		t.Fatal(err)
	}
	if e.Migris != nil {
		t.Fatalf("new person has Migris %+v", e.Migris)
	}

	// Nothing to update before a submission.
	if _, err := svc.UpdateMigris(ctx, e.ID, MigrisParams{Status: MigrisApproved}, everything, testActor); !errors.Is(err, ErrMigrisNotSubmitted) {
		t.Errorf("update before submit: %v, want ErrMigrisNotSubmitted", err)
	}
	for _, day := range []string{"", "  ", "2026-13-01", "12/01/2026"} {
		if _, err := svc.SubmitMigris(ctx, e.ID, day, everything, testActor); !errors.Is(err, ErrInvalid) {
			t.Errorf("submit on %q: %v, want ErrInvalid", day, err)
		}
	}
	if _, err := svc.SubmitMigris(ctx, e.ID, "2026-12-01", writer(ActionSizesWrite), testActor); !errors.Is(err, ErrNotPermitted) {
		t.Errorf("submit without Profile: %v, want ErrNotPermitted", err)
	}

	got, err := svc.SubmitMigris(ctx, e.ID, " 2026-12-01 ", writer(ActionProfileWrite), testActor)
	if err != nil || got.Migris == nil || got.Migris.SubmittedOn != "2026-12-01" || got.Migris.Status != MigrisWaiting {
		t.Fatalf("submitted = %+v, %v", got.Migris, err)
	}
	if lastEvent(repo) != EventMigrisSubmitted {
		t.Errorf("event = %s", lastEvent(repo))
	}

	// The answer: a day before the submission is refused, a status must be known.
	if _, err := svc.UpdateMigris(ctx, e.ID, MigrisParams{Status: MigrisApproved, RespondedOn: sp2("2026-11-30")}, everything, testActor); !errors.Is(err, ErrInvalid) {
		t.Errorf("answer before submission: %v, want ErrInvalid", err)
	}
	if _, err := svc.UpdateMigris(ctx, e.ID, MigrisParams{Status: "maybe"}, everything, testActor); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown status: %v, want ErrInvalid", err)
	}
	if _, err := svc.UpdateMigris(ctx, e.ID, MigrisParams{Status: MigrisApproved, Notes: strings.Repeat("x", 2001)}, everything, testActor); !errors.Is(err, ErrInvalid) {
		t.Errorf("long notes: %v, want ErrInvalid", err)
	}
	if _, err := svc.UpdateMigris(ctx, e.ID, MigrisParams{Status: MigrisWaiting, Notes: strings.Repeat("ж", 2000)}, everything, testActor); err != nil {
		t.Errorf("2,000 Cyrillic letters: %v, want them taken", err)
	}
	n := len(repo.events)
	got, err = svc.UpdateMigris(ctx, e.ID, MigrisParams{Status: MigrisApproved, RespondedOn: sp2("2026-12-10"), Notes: " Permit until 2028 "}, everything, testActor)
	if err != nil || got.Migris.Status != MigrisApproved || *got.Migris.RespondedOn != "2026-12-10" ||
		got.Migris.Notes != "Permit until 2028" || got.Migris.SubmittedOn != "2026-12-01" {
		t.Fatalf("updated = %+v, %v", got.Migris, err)
	}
	if len(repo.events) != n+1 || lastEvent(repo) != EventMigrisUpdated {
		t.Fatalf("events = %d, last %s", len(repo.events)-n, lastEvent(repo))
	}
	ev := repo.events[len(repo.events)-1]
	if strings.Contains(string(ev.After), "Permit") || !strings.Contains(string(ev.After), `"notes_changed":true`) ||
		!strings.Contains(string(ev.After), `"status":"approved"`) || !strings.Contains(string(ev.Before), `"status":"waiting"`) {
		t.Errorf("updated event = %s / %s", ev.Before, ev.After)
	}

	// The same answer again records nothing.
	if _, err := svc.UpdateMigris(ctx, e.ID, MigrisParams{Status: MigrisApproved, RespondedOn: sp2("2026-12-10"), Notes: "Permit until 2028"}, everything, testActor); err != nil || len(repo.events) != n+1 {
		t.Errorf("unchanged: %v, %d events", err, len(repo.events)-n)
	}

	// Editing the person keeps Migris.
	if got, err = svc.Update(ctx, e.ID, Params{FirstName: "Ravi", LastName: "Kumaras"}, everything, testActor); err != nil || got.Migris == nil || got.Migris.Status != MigrisApproved {
		t.Errorf("after Edit = %+v, %v", got.Migris, err)
	}

	// Submitting again starts over: waiting, the answer cleared.
	got, err = svc.SubmitMigris(ctx, e.ID, "2027-01-05", everything, testActor)
	if err != nil || got.Migris.Status != MigrisWaiting || got.Migris.RespondedOn != nil || got.Migris.Notes != "" {
		t.Fatalf("resubmitted = %+v, %v", got.Migris, err)
	}
	ev = repo.events[len(repo.events)-1]
	if !strings.Contains(string(ev.Before), `"2026-12-01"`) || !strings.Contains(string(ev.After), `"2027-01-05"`) {
		t.Errorf("resubmitted event = %s / %s", ev.Before, ev.After)
	}
}

// Migris is the profile's: hidden, events and all, from a reader without it.
func TestMigrisIsTheProfiles(t *testing.T) {
	e := Employee{FirstName: "A", LastName: "B", Migris: &Migris{SubmittedOn: "2026-12-01", Status: MigrisWaiting}}
	if Show(e, seeing(true, false)).Migris != nil {
		t.Error("Migris shown without the profile")
	}
	if Show(e, seeing(false, true)).Migris == nil {
		t.Error("Migris hidden from a profile reader")
	}
	es := []audit.Entry{{Event: EventMigrisSubmitted}, {Event: EventMigrisUpdated}, {Event: EventMerged,
		After: json.RawMessage(`{"migris_submitted_on":"2026-12-01","orders":[]}`)}}
	got := Changes(es, seeing(true, false))
	if len(got) != 1 || strings.Contains(string(got[0].After), "migris") {
		t.Errorf("without the profile: %v", got)
	}
	if got := Changes(es, seeing(false, true)); len(got) != 3 || !strings.Contains(string(got[2].After), "migris") {
		t.Errorf("with the profile: %v", got)
	}
}

// A submission only the record removed has is kept; the kept record's own wins.
func TestMergeKeepsMigris(t *testing.T) {
	svc, repo := newTestService()
	ctx := context.Background()
	keep, remove := productionPair(t, svc)
	if _, err := svc.SubmitMigris(ctx, remove.ID, "2026-11-02", everything, testActor); err != nil {
		t.Fatal(err)
	}
	repo.events = nil
	chosen := Params{FirstName: keep.FirstName, LastName: keep.LastName}
	got, err := svc.Merge(ctx, keep.ID, remove.ID, chosen, everything, testActor)
	if err != nil || got.Migris == nil || got.Migris.SubmittedOn != "2026-11-02" {
		t.Fatalf("kept = %+v, %v", got.Migris, err)
	}
	if !strings.Contains(string(repo.events[0].After), `"migris_submitted_on":"2026-11-02"`) {
		t.Errorf("merged event = %s", repo.events[0].After)
	}

	svc, _ = newTestService()
	keep, remove = productionPair(t, svc)
	if _, err := svc.SubmitMigris(ctx, keep.ID, "2026-10-01", everything, testActor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SubmitMigris(ctx, remove.ID, "2026-11-02", everything, testActor); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.Merge(ctx, keep.ID, remove.ID, chosen, everything, testActor); err != nil || got.Migris.SubmittedOn != "2026-10-01" {
		t.Errorf("both submitted: kept %+v, %v; want the kept record's", got.Migris, err)
	}
}

// Migris is for candidates only (WARE-71): an employee and a former employee
// are refused, and a candidate's submission stays once they are employed.
func TestMigrisOnlyForCandidates(t *testing.T) {
	svc, repo := newTestService()
	ctx := context.Background()
	company := employer(repo, "UAB A")
	emp, err := svc.Create(ctx, Params{FirstName: "Ona", LastName: "K", Employment: &EmployParams{CompanyID: company, StartedOn: sp2("2026-01-10")}}, everything, testActor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SubmitMigris(ctx, emp.ID, "2026-12-01", everything, testActor); !errors.Is(err, ErrMigrisNotCandidate) {
		t.Errorf("employee: %v, want ErrMigrisNotCandidate", err)
	}

	cand, err := svc.Create(ctx, Params{FirstName: "Ravi", LastName: "Kumar"}, everything, testActor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SubmitMigris(ctx, cand.ID, "2026-12-01", everything, testActor); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Employ(ctx, cand.ID, EmployParams{CompanyID: company, StartedOn: sp2("2026-12-10")}, everything, testActor)
	if err != nil || got.Migris == nil || got.Migris.SubmittedOn != "2026-12-01" {
		t.Fatalf("employed: Migris %+v, %v; want it kept", got.Migris, err)
	}
	n := len(repo.events)
	if _, err := svc.UpdateMigris(ctx, cand.ID, MigrisParams{Status: MigrisApproved}, everything, testActor); !errors.Is(err, ErrMigrisNotCandidate) {
		t.Errorf("update once employed: %v, want ErrMigrisNotCandidate", err)
	}
	if _, err := svc.SubmitMigris(ctx, cand.ID, "2026-12-11", everything, testActor); !errors.Is(err, ErrMigrisNotCandidate) {
		t.Errorf("submit once employed: %v, want ErrMigrisNotCandidate", err)
	}
	if len(repo.events) != n {
		t.Errorf("a refusal recorded %d events", len(repo.events)-n)
	}

	// A former employee is not a candidate either.
	got, _ = svc.Get(ctx, cand.ID)
	if _, err := svc.EndEmployment(ctx, cand.ID, got.Employments[0].ID, "2026-12-12", everything, testActor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateMigris(ctx, cand.ID, MigrisParams{Status: MigrisApproved}, everything, testActor); !errors.Is(err, ErrMigrisNotCandidate) {
		t.Errorf("former employee: %v, want ErrMigrisNotCandidate", err)
	}
}
