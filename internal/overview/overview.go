// Package overview decides Administration's attention items: what needs an
// administrator now, worst first, from figures the API gathers from the
// backups, the security log, the request window and the database. The rules
// are here, pure and tested; cmd/api gathers the figures each reader may see.
package overview

import (
	"slices"
	"time"
)

// Severity orders the items: critical first.
type Severity string

const (
	Critical Severity = "critical"
	Warning  Severity = "warning"
	Info     Severity = "info"
)

var order = []Severity{Critical, Warning, Info}

// The items, by key. The apps word each one and link to where it is resolved.
const (
	// BackupsNotRunning: no recent successful backup, or the agent is silent.
	BackupsNotRunning = "backups_not_running"
	// LastBackupFailed: the newest backup run failed (backups are still recent).
	LastBackupFailed = "last_backup_failed"
	// CopiedSignIn: a replaced refresh token came back in the last week.
	CopiedSignIn = "copied_sign_in"
	// FailedSignIns: many failed sign-ins in the last hour, overall or at one account.
	FailedSignIns = "failed_sign_ins"
	// ErrorRate: at least ErrorRateShare of the last hour's requests failed.
	ErrorRate = "error_rate"
	// NewErrors: kinds of error first seen in the last day.
	NewErrors = "new_errors"
	// ReviewOverdue: access has not been reviewed within ReviewEvery.
	ReviewOverdue = "review_overdue"
	// DatabaseGrowth: the database grew over GrowthShare in GrowthSpan days.
	DatabaseGrowth = "database_growth"
	// SealMismatch: Verify found an audit day that does not match its seal.
	SealMismatch = "audit_seal_mismatch"
	// OwnerRights: the API connects as a role that could switch the trails'
	// triggers off, not the least-privilege ppe_app.
	OwnerRights = "database_owner_rights"
	// NotTimestamped: seals have waited for their trusted timestamp longer
	// than audit.StampOverdue (the timestamp service does not answer).
	NotTimestamped = "audit_not_timestamped"
	// StableBehind: a published app's Preview has been newer than its Stable
	// for StableBehindAfter, with Stable follows deploys off: no one has made
	// the deployed build Stable.
	StableBehind = "stable_behind"
	// WorkerSilent: jobs have waited WorkerSilentAfter with no worker alive
	// (documents' text is not being read).
	WorkerSilent = "worker_silent"
	// JobsFailed: jobs failed for good in the last 7 days.
	JobsFailed = "jobs_failed"
	// UpkeepStale: no run of the hourly upkeep has finished for
	// UpkeepStaleAfter (the process API_UPKEEP names is down, or cannot run
	// it): purges, the audit trail's sealing and retention are not happening.
	UpkeepStale = "upkeep_stale"
)

// keys is every item, in the order Attention can list them; @ppe/api-client's
// ATTENTION_KEYS mirrors it (TestWebClientListsTheKeys).
var allKeys = []string{
	SealMismatch, BackupsNotRunning, LastBackupFailed, CopiedSignIn, FailedSignIns,
	ErrorRate, NewErrors, ReviewOverdue, OwnerRights, NotTimestamped, WorkerSilent, UpkeepStale, JobsFailed, DatabaseGrowth, StableBehind,
}

// Keys returns every item's key.
func Keys() []string { return slices.Clone(allKeys) }

// The rules' thresholds.
const (
	CopiedSignInWithin = 7 * 24 * time.Hour
	// FailedPerHour failed sign-ins in the last hour, or FailedPerAccount at
	// one account, raise FailedSignIns.
	FailedPerHour    = 20
	FailedPerAccount = 5
	// ErrorRateShare of the last hour's requests failing raises ErrorRate,
	// once there are ErrorRateMinRequests to judge by.
	ErrorRateShare       = 0.01
	ErrorRateMinRequests = 50
	ReviewEvery          = 90 * 24 * time.Hour
	GrowthShare          = 0.20
	// StableBehindAfter is how long Preview may be ahead (testers trying it)
	// before the Overview says so.
	StableBehindAfter = 3 * 24 * time.Hour
	// WorkerSilentAfter is how long a due job may wait with no worker alive.
	WorkerSilentAfter = 5 * time.Minute
	// UpkeepStaleAfter is how long the upkeep, hourly, may go without a run.
	UpkeepStaleAfter = 2 * time.Hour
	// WorkerAliveWithin is how recent a heartbeat must be (outbox.Alive's).
	WorkerAliveWithin = 2 * time.Minute
)

// Item is one thing that needs attention. Count, Percent and Days carry the
// figure the words need; Since is when the condition started, where known.
type Item struct {
	Key      string     `json:"key"`
	Severity Severity   `json:"severity"`
	Count    int        `json:"count,omitempty"`
	Percent  float64    `json:"percent,omitempty"`
	Days     int        `json:"days,omitempty"`
	Since    *time.Time `json:"since,omitempty"`
}

// Backups are the backup status's verdicts (backup.Status).
type Backups struct {
	Stale, AgentOffline, LastRunFailed bool
}

// Security is the security log's recent figures.
type Security struct {
	CopiedSignIns int // refresh_reused in the last CopiedSignInWithin
	// FailedLastHour counts failed sign-ins, wrong authenticator or recovery
	// codes and failed confirmations in the last hour; MostAtOneAccount is
	// the most at one email.
	FailedLastHour   int
	MostAtOneAccount int
	// LastReview is the latest access_review.completed; nil for never.
	LastReview *time.Time
}

// Errors are the request window's last hour and the error list's new kinds.
type Errors struct {
	LastHourRequests, LastHourErrors int
	NewKinds                         int
}

// Database is the database's size now and earlier (system.Database), and
// whether the API connects with the owner's rights.
type Database struct {
	Bytes        int64
	EarlierBytes int64
	EarlierDay   time.Time // zero when there is no earlier sample
	OwnerRights  bool
}

// Audit is the latest verification of the Audit log's seals.
type Audit struct {
	// Mismatch is the first day that did not match; zero when all did.
	MismatchDay time.Time
	// StampsOverdue are the seals waiting for their timestamp too long.
	StampsOverdue int
}

// Apps are App Launcher's published apps whose Stable is behind their
// Preview: since when, for each (launcher.Service.StableBehind).
type Apps struct {
	BehindSince []time.Time
}

// Worker is the outbox's state (outbox.Status).
type Worker struct {
	// LastSeen is the newest heartbeat; nil for never.
	LastSeen *time.Time
	// OldestWaiting is when the oldest due job became due; nil for none.
	OldestWaiting *time.Time
	// FailedRecently are the jobs that failed for good in the last 7 days.
	FailedRecently int
}

// Inputs are the figures the reader may see; nil leaves an area out.
type Inputs struct {
	Backups  *Backups
	Security *Security
	Errors   *Errors
	Database *Database
	Audit    *Audit
	Apps     *Apps
	Worker   *Worker
	Upkeep   *Upkeep
}

// Upkeep is when the upkeep last finished a run (nil for never) and when the
// process reading it started, which a first run cannot be expected before.
type Upkeep struct {
	LastFinished *time.Time
	Started      time.Time
}

// Attention is what needs attention at now, critical first.
func Attention(in Inputs, now time.Time) []Item {
	out := make([]Item, 0)
	if a := in.Audit; a != nil && !a.MismatchDay.IsZero() {
		day := a.MismatchDay
		out = append(out, Item{Key: SealMismatch, Severity: Critical, Since: &day})
	}
	if b := in.Backups; b != nil {
		switch {
		case b.Stale || b.AgentOffline:
			out = append(out, Item{Key: BackupsNotRunning, Severity: Critical})
		case b.LastRunFailed:
			out = append(out, Item{Key: LastBackupFailed, Severity: Warning})
		}
	}
	if s := in.Security; s != nil {
		if s.CopiedSignIns > 0 {
			out = append(out, Item{Key: CopiedSignIn, Severity: Critical, Count: s.CopiedSignIns})
		}
		if s.FailedLastHour > FailedPerHour || s.MostAtOneAccount > FailedPerAccount {
			out = append(out, Item{Key: FailedSignIns, Severity: Warning, Count: s.FailedLastHour})
		}
		switch {
		case s.LastReview == nil:
			out = append(out, Item{Key: ReviewOverdue, Severity: Warning})
		case now.Sub(*s.LastReview) > ReviewEvery:
			at := *s.LastReview
			out = append(out, Item{Key: ReviewOverdue, Severity: Warning, Days: int(now.Sub(at).Hours() / 24), Since: &at})
		}
	}
	if e := in.Errors; e != nil {
		if e.LastHourRequests >= ErrorRateMinRequests && float64(e.LastHourErrors) >= ErrorRateShare*float64(e.LastHourRequests) {
			out = append(out, Item{
				Key: ErrorRate, Severity: Warning, Count: e.LastHourErrors,
				Percent: float64(int(1000*float64(e.LastHourErrors)/float64(e.LastHourRequests))) / 10,
			})
		}
		if e.NewKinds > 0 {
			out = append(out, Item{Key: NewErrors, Severity: Warning, Count: e.NewKinds})
		}
	}
	if d := in.Database; d != nil && d.OwnerRights {
		out = append(out, Item{Key: OwnerRights, Severity: Warning})
	}
	if a := in.Audit; a != nil && a.StampsOverdue > 0 {
		out = append(out, Item{Key: NotTimestamped, Severity: Warning, Count: a.StampsOverdue})
	}
	if d := in.Database; d != nil && !d.EarlierDay.IsZero() && d.EarlierBytes > 0 && now.Sub(d.EarlierDay) >= 7*24*time.Hour {
		if grew := float64(d.Bytes-d.EarlierBytes) / float64(d.EarlierBytes); grew > GrowthShare {
			day := d.EarlierDay
			out = append(out, Item{
				Key: DatabaseGrowth, Severity: Info, Percent: float64(int(grew*1000)) / 10,
				Days: int(now.Sub(day).Hours() / 24), Since: &day,
			})
		}
	}
	if w := in.Worker; w != nil {
		alive := w.LastSeen != nil && now.Sub(*w.LastSeen) < WorkerAliveWithin
		if !alive && w.OldestWaiting != nil && now.Sub(*w.OldestWaiting) >= WorkerSilentAfter {
			since := *w.OldestWaiting
			out = append(out, Item{Key: WorkerSilent, Severity: Warning, Since: &since})
		}
		if w.FailedRecently > 0 {
			out = append(out, Item{Key: JobsFailed, Severity: Warning, Count: w.FailedRecently})
		}
	}
	if u := in.Upkeep; u != nil {
		since := u.Started
		if u.LastFinished != nil {
			since = *u.LastFinished
		}
		if now.Sub(since) >= UpkeepStaleAfter {
			out = append(out, Item{Key: UpkeepStale, Severity: Warning, Since: &since})
		}
	}
	if a := in.Apps; a != nil {
		var oldest *time.Time
		count := 0
		for _, since := range a.BehindSince {
			if now.Sub(since) < StableBehindAfter {
				continue
			}
			count++
			if oldest == nil || since.Before(*oldest) {
				at := since
				oldest = &at
			}
		}
		if count > 0 {
			out = append(out, Item{Key: StableBehind, Severity: Info, Count: count, Days: int(now.Sub(*oldest).Hours() / 24), Since: oldest})
		}
	}
	slices.SortStableFunc(out, func(a, b Item) int {
		return slices.Index(order, a.Severity) - slices.Index(order, b.Severity)
	})
	return out
}
