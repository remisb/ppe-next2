package overview

import (
	"os"
	"regexp"
	"slices"
	"testing"
	"time"
)

func keys(items []Item) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = string(it.Severity) + ":" + it.Key
	}
	return out
}

func TestAttention(t *testing.T) {
	now := time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC)
	recent := now.Add(-10 * 24 * time.Hour)
	old := now.Add(-100 * 24 * time.Hour)

	if got := Attention(Inputs{}, now); len(got) != 0 {
		t.Errorf("nothing to see = %v", got)
	}
	calm := Inputs{
		Backups:  &Backups{},
		Security: &Security{FailedLastHour: 20, MostAtOneAccount: 5, LastReview: &recent},
		Errors:   &Errors{LastHourRequests: 1000, LastHourErrors: 9},
		Database: &Database{Bytes: 120, EarlierBytes: 100, EarlierDay: now.Add(-30 * 24 * time.Hour)},
	}
	if got := Attention(calm, now); len(got) != 0 {
		t.Errorf("at every threshold, not over it: %v", keys(got))
	}

	busy := Inputs{
		Audit:    &Audit{MismatchDay: now.Add(-5 * 24 * time.Hour).Truncate(24 * time.Hour), StampsOverdue: 2},
		Backups:  &Backups{LastRunFailed: true},
		Security: &Security{CopiedSignIns: 1, FailedLastHour: 3, MostAtOneAccount: 6, LastReview: &old},
		Errors:   &Errors{LastHourRequests: 200, LastHourErrors: 3, NewKinds: 2},
		Database: &Database{Bytes: 130, EarlierBytes: 100, EarlierDay: now.Add(-30 * 24 * time.Hour), OwnerRights: true},
	}
	busy.Apps = &Apps{BehindSince: []time.Time{now.Add(-5 * 24 * time.Hour), now.Add(-24 * time.Hour), now.Add(-4 * 24 * time.Hour)}}
	got := Attention(busy, now)
	want := []string{
		"critical:audit_seal_mismatch", "critical:copied_sign_in", "warning:last_backup_failed", "warning:failed_sign_ins",
		"warning:review_overdue", "warning:error_rate", "warning:new_errors", "warning:database_owner_rights", "warning:audit_not_timestamped",
		"info:database_growth", "info:stable_behind",
	}
	if !slices.Equal(keys(got), want) {
		t.Fatalf("items = %v\nwant %v", keys(got), want)
	}
	// Two apps behind for over StableBehindAfter (one only a day, testers may still be trying it), the oldest five days.
	if last := got[len(got)-1]; last.Count != 2 || last.Days != 5 {
		t.Errorf("stable_behind = %+v", last)
	}
	if got[4].Days != 100 || got[5].Percent != 1.5 || got[5].Count != 3 || got[8].Count != 2 || got[9].Percent != 30 || got[9].Days != 30 || got[0].Since == nil {
		t.Errorf("figures = %+v", got)
	}

	// Not running outranks a failed run; never reviewed is overdue; a young
	// database or a quiet hour raises nothing.
	got = Attention(Inputs{
		Backups:  &Backups{AgentOffline: true, LastRunFailed: true},
		Security: &Security{},
		Errors:   &Errors{LastHourRequests: 10, LastHourErrors: 10},
		Audit:    &Audit{},
		Database: &Database{Bytes: 500, EarlierBytes: 100, EarlierDay: now.Add(-2 * 24 * time.Hour)},
	}, now)
	if !slices.Equal(keys(got), []string{"critical:backups_not_running", "warning:review_overdue"}) {
		t.Errorf("items = %v", keys(got))
	}
}

// The web's list of keys, which its words are typed against, is this one.
func TestWebClientListsTheKeys(t *testing.T) {
	src, err := os.ReadFile("../../web/packages/api-client/src/overview.ts")
	if err != nil {
		t.Fatal(err)
	}
	list := regexp.MustCompile(`(?s)ATTENTION_KEYS = \[(.*?)\] as const`).FindSubmatch(src)
	if list == nil {
		t.Fatal("no ATTENTION_KEYS in overview.ts")
	}
	var web []string
	for _, m := range regexp.MustCompile(`'([^']+)'`).FindAllSubmatch(list[1], -1) {
		web = append(web, string(m[1]))
	}
	if !slices.Equal(web, Keys()) {
		t.Errorf("overview.ts lists %v, Go %v", web, Keys())
	}
}

func TestWorkerAttention(t *testing.T) {
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) *time.Time { at := now.Add(-d); return &at }
	for name, c := range map[string]struct {
		in   Worker
		want []string
	}{
		"idle, no worker yet":        {Worker{}, nil},
		"a job waiting, just now":    {Worker{OldestWaiting: ago(time.Minute)}, nil},
		"waiting, the worker alive":  {Worker{LastSeen: ago(30 * time.Second), OldestWaiting: ago(time.Hour)}, nil},
		"waiting, never a worker":    {Worker{OldestWaiting: ago(10 * time.Minute)}, []string{"warning:worker_silent"}},
		"waiting, the worker silent": {Worker{LastSeen: ago(3 * time.Minute), OldestWaiting: ago(6 * time.Minute)}, []string{"warning:worker_silent"}},
		"failures":                   {Worker{LastSeen: ago(time.Second), FailedRecently: 3}, []string{"warning:jobs_failed"}},
	} {
		got := Attention(Inputs{Worker: &c.in}, now)
		if !slices.Equal(keys(got), c.want) && !(len(c.want) == 0 && len(got) == 0) {
			t.Errorf("%s: %v, want %v", name, keys(got), c.want)
		}
	}
}

// The upkeep runs hourly: two hours without a finished run, counted from
// the process's start when there was none yet, needs attention.
func TestUpkeepAttention(t *testing.T) {
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) *time.Time { at := now.Add(-d); return &at }
	for name, c := range map[string]struct {
		in   Upkeep
		want []string
	}{
		"ran an hour ago":                 {Upkeep{LastFinished: ago(time.Hour), Started: *ago(48 * time.Hour)}, nil},
		"ran two hours ago":               {Upkeep{LastFinished: ago(2 * time.Hour), Started: *ago(48 * time.Hour)}, []string{"warning:upkeep_stale"}},
		"never ran, just started":         {Upkeep{Started: *ago(10 * time.Minute)}, nil},
		"never ran, started 3 hours ago":  {Upkeep{Started: *ago(3 * time.Hour)}, []string{"warning:upkeep_stale"}},
		"ran in another process just now": {Upkeep{LastFinished: ago(time.Minute), Started: *ago(time.Minute)}, nil},
	} {
		got := Attention(Inputs{Upkeep: &c.in}, now)
		if !slices.Equal(keys(got), c.want) && !(len(c.want) == 0 && len(got) == 0) {
			t.Errorf("%s: %v, want %v", name, keys(got), c.want)
		}
	}
}
