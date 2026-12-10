package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/remisb/foundation/jobs"
	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/system"
	"github.com/remisb/ppe-next2/internal/usage"
)

// jobEvery is how often the API runs its upkeep.
const jobEvery = time.Hour

// archiveSweepWindow is how far back the upkeep looks for records whose
// archiving was missed; -vault-backfill looks at all of them.
const archiveSweepWindow = 7 * 24 * time.Hour

// upkeepLock is the advisory lock a run of the upkeep holds (jobs.Leader),
// so the API, the worker and -upkeep never run it at once.
const upkeepLock int64 = 0x5050_4555_504b_4550

// JobRun is one run of the upkeep, as System shows it (upkeep_runs.result).
type JobRun struct {
	At *time.Time `json:"at"`
	// Runner is the process that ran it: api, worker (API_UPKEEP) or manual
	// (-upkeep).
	Runner string `json:"runner,omitempty"`
	// AuthEventsDeleted, ErrorEventsDeleted and AuditEventsDeleted are what
	// the purges deleted; DaysSealed the audit days it sealed, DaysStamped
	// the seals it got a trusted timestamp for.
	AuthEventsDeleted  int64 `json:"auth_events_deleted"`
	ErrorEventsDeleted int64 `json:"error_events_deleted"`
	AuditEventsDeleted int64 `json:"audit_events_deleted"`
	DaysSealed         int   `json:"days_sealed"`
	DaysStamped        int   `json:"days_stamped"`
	// ScansPurged are the kept scans that expired and were erased.
	ScansPurged int `json:"scans_purged"`
	// SharesErased are the shared links that expired and whose rows were erased.
	SharesErased int `json:"shares_erased"`
	// JobsPurged are the worker's finished jobs deleted (done after 7 days, failed after 90).
	JobsPurged int64 `json:"jobs_purged"`
	// Failed is true when a task failed; the log says why.
	Failed bool `json:"failed"`
	// Tasks are its tasks in order, with their times.
	Tasks []jobs.Result `json:"tasks,omitempty"`
	// Verification is what its check of the Audit log's seals found, so a
	// process that did not run it (the API, with API_UPKEEP=worker) still
	// knows (lastVerification).
	Verification *audit.Verification `json:"verification,omitempty"`
}

// runJobs runs the upkeep when the process starts and then every jobEvery,
// until ctx ends, as runner (API_UPKEEP: the API or the worker). Each run
// holds upkeepLock, so of two processes one runs and the other skips.
func runJobs(ctx context.Context, svc services, logger *slog.Logger, runner string) {
	tick := time.NewTicker(jobEvery)
	defer tick.Stop()
	for {
		if _, err := jobs.Leader(ctx, svc.pool, upkeepLock, func(ctx context.Context) {
			upkeep(ctx, svc, logger, runner)
		}); err != nil && ctx.Err() == nil {
			logger.Error("upkeep not run", slog.Any("error", err))
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// upkeep runs the upkeep's tasks once, in order (a task that fails is logged
// and the rest still run), records the run (upkeep_runs, for System and the
// Overview) and says what it did.
func upkeep(ctx context.Context, svc services, logger *slog.Logger, runner string) JobRun {
	started := time.Now().UTC()
	run := JobRun{Runner: runner}
	run.Tasks, run.Failed = jobs.Run(ctx, logger, upkeepTasks(svc, logger, &run))
	if run.AuthEventsDeleted > 0 || run.ErrorEventsDeleted > 0 || run.AuditEventsDeleted > 0 {
		logger.Info("purged", slog.Int64("security_events", run.AuthEventsDeleted), slog.Int64("error_events", run.ErrorEventsDeleted),
			slog.Int64("audit_events", run.AuditEventsDeleted))
	}
	at := time.Now().UTC()
	run.At = &at
	if ctx.Err() == nil {
		if err := recordUpkeep(ctx, svc, run, started); err != nil {
			logger.Error("upkeep run not recorded", slog.Any("error", err))
		}
	}
	return run
}

func recordUpkeep(ctx context.Context, svc services, run JobRun, started time.Time) error {
	result, err := json.Marshal(run)
	if err != nil {
		return err
	}
	tasks, err := json.Marshal(run.Tasks)
	if err != nil {
		return err
	}
	return svc.system.RecordUpkeep(ctx, system.UpkeepRun{
		Runner: run.Runner, StartedAt: started, FinishedAt: *run.At, Failed: run.Failed, Result: result, Tasks: tasks,
	})
}

// lastJobRun is the latest recorded upkeep run, for System; the zero JobRun
// (At nil) when none has finished yet.
func lastJobRun(ctx context.Context, svc services) (JobRun, error) {
	r, ok, err := svc.system.LastUpkeep(ctx)
	if err != nil || !ok {
		return JobRun{}, err
	}
	var run JobRun
	if err := json.Unmarshal(r.Result, &run); err != nil {
		return JobRun{}, err
	}
	return run, nil
}

// lastVerification is the latest check of the Audit log's seals: this
// process's own (Verify, or its upkeep), or the last recorded upkeep run's
// when that is newer, so the Overview and the Seals panel know of a mismatch
// whichever process ran the upkeep.
func lastVerification(ctx context.Context, svc services) *audit.Verification {
	mine := svc.audit.LastVerification()
	run, err := lastJobRun(ctx, svc)
	if err != nil || run.Verification == nil {
		return mine
	}
	if mine == nil || run.Verification.CheckedAt.After(mine.CheckedAt) {
		return run.Verification
	}
	return mine
}

// upkeepTasks are the upkeep's tasks, in the order they run. Each writes its
// counts into run. A task's name is what the log says failed ("audit
// timestamping failed"); a task that logged its own failures returns
// jobs.ErrPartly.
//   - deletes security events older than API_AUTH_EVENTS_RETENTION, used
//     app codes, and published apps' versions no channel opens beyond each
//     app's newest five (with their files);
//   - deletes error list rows not seen for 30 days;
//   - records today's database size, for its growth, and today's setup
//     figures and deletes old activity, for the Usage screen;
//   - seals the audit days that have ended, purges audit events older than
//     API_AUDIT_RETENTION (sealed days only), and verifies every seal, which
//     the Overview reports on;
//   - shreds personnel files whose retention has ended, erases expired kept scans
//     and the rows of expired shared links;
//   - shreds documents past their retention, purges old renders and the
//     worker's finished jobs, queues missed archiving again, and names
//     documents' links as their subjects are called now.
func upkeepTasks(svc services, logger *slog.Logger, run *JobRun) []jobs.Task {
	var tasks []jobs.Task
	add := func(name string, fn func(ctx context.Context) error) {
		tasks = append(tasks, jobs.Task{Name: name, Run: fn})
	}
	add("security events purge", func(ctx context.Context) (err error) {
		run.AuthEventsDeleted, err = svc.security.Purge(ctx)
		return err
	})
	if svc.appCodes != nil {
		// Published apps' one-time codes (A15-2) live a minute; a used or
		// expired one is kept a day, then goes.
		add("app codes purge", func(ctx context.Context) error {
			_, err := svc.appCodes.Purge(ctx, 24*time.Hour)
			return err
		})
	}
	// Published apps' versions no channel opens, beyond each app's newest
	// five, and their files.
	add("published apps prune", func(ctx context.Context) error {
		_, err := svc.launcher.Prune(ctx)
		return err
	})
	add("error list purge", func(ctx context.Context) (err error) {
		run.ErrorEventsDeleted, err = svc.system.Purge(ctx)
		return err
	})
	add("database size sample", func(ctx context.Context) error { return svc.system.SampleSize(ctx) })
	add("usage activity purge", func(ctx context.Context) error {
		_, err := svc.usage.PurgeActivity(ctx)
		return err
	})
	add("data quality sample", func(ctx context.Context) error {
		setup, err := svc.dashboard.Setup(ctx)
		if err != nil {
			return err
		}
		return svc.usage.SampleQuality(ctx, usage.Quality{
			Employees: setup.Employees, EmployeesMissingSizes: setup.EmployeesMissingSizes,
			CatalogueActive: setup.CatalogueActive, CatalogueUnpriced: setup.CatalogueUnpriced, ItemSetsActive: setup.ItemSetsActive,
		})
	})
	add("audit sealing", func(ctx context.Context) (err error) {
		run.DaysSealed, err = svc.audit.SealDays(ctx)
		return err
	})
	add("audit timestamping", func(ctx context.Context) (err error) {
		run.DaysStamped, err = svc.audit.StampDays(ctx)
		return err
	})
	add("audit purge", func(ctx context.Context) (err error) {
		run.AuditEventsDeleted, err = svc.audit.PurgeExpired(ctx)
		return err
	})
	add("audit verification", func(ctx context.Context) error {
		v, err := svc.audit.Verify(ctx)
		if err == nil {
			run.Verification = &v
		}
		if err == nil && !v.OK {
			logger.Error("audit seals do not match", slog.Time("day", v.Mismatch.Day), slog.String("problem", v.Mismatch.Problem))
		}
		return err
	})
	// Personnel files whose retention has ended (D3) are shredded, by the
	// vault since A16-5 (ADR 0010); a rule applied every run, so it shreds
	// again after a restore.
	if svc.vault != nil && svc.personnelRetentionMonths > 0 {
		add("personnel files shredding", func(ctx context.Context) error {
			res, err := svc.vault.ShredPeopleDue(ctx, svc.personnelRetentionMonths, logger)
			switch {
			case err != nil:
				return err
			case res.Failed > 0:
				return jobs.ErrPartly
			case res.People > 0:
				logger.Info("personnel files shredded", slog.Int("files", res.People))
			}
			return nil
		})
	}
	// Kept scans past API_PERSONNEL_SCAN_DAYS are erased: their rows (and
	// keys), then their objects.
	if svc.scans != nil {
		add("kept scans purge", func(ctx context.Context) (err error) {
			if run.ScansPurged, err = svc.scans.PurgeExpired(ctx, logger); err == nil && run.ScansPurged > 0 {
				logger.Info("kept scans purged", slog.Int("scans", run.ScansPurged))
			}
			return err
		})
	}
	// Shared links that have expired lose their rows (WARE-51).
	if svc.shares != nil {
		add("shared links erasing", func(ctx context.Context) (err error) {
			if run.SharesErased, err = svc.shares.EraseExpired(ctx); err == nil && run.SharesErased > 0 {
				logger.Info("shared links erased", slog.Int("shares", run.SharesErased))
			}
			return err
		})
	}
	if svc.vault != nil {
		// Documents past their retention, or removed sealed ones, are shredded unless held (ADR 0008).
		add("document shredding", func(ctx context.Context) error {
			res, err := svc.vault.ShredDue(ctx, logger)
			switch {
			case err != nil:
				return err
			case res.Failed > 0:
				return jobs.ErrPartly
			case res.Documents > 0:
				logger.Info("documents shredded", slog.Int("documents", res.Documents))
			}
			return nil
		})
		// DOCX renders an hour old, with their sealed files (phase 8).
		add("render purge", func(ctx context.Context) error {
			n, err := svc.vault.PurgeRenders(ctx, logger)
			if err == nil && n > 0 {
				logger.Info("renders purged", slog.Int("renders", n))
			}
			return err
		})
	}
	// The worker's finished jobs, and workers long gone.
	if svc.outbox != nil {
		add("outbox purge", func(ctx context.Context) (err error) {
			run.JobsPurged, err = svc.outbox.Purge(ctx)
			return err
		})
	}
	if svc.vault != nil && svc.assets != nil && svc.orders != nil {
		// Stored forms and given orders of the last week whose archiving was
		// missed (a failed queueing, an API stopped mid-way) are queued again.
		add("archive sweep", func(ctx context.Context) error {
			sw, err := sweepArchives(ctx, svc, time.Now().Add(-archiveSweepWindow), true)
			if err == nil && (sw.Forms > 0 || sw.Records > 0) {
				logger.Info("archiving queued by the sweep", slog.Int("forms", sw.Forms), slog.Int("records", sw.Records))
			}
			return err
		})
	}
	if svc.vault != nil {
		// Documents' links are named as their subjects are called now (a renamed
		// employee, asset or company), for the lists and search.
		add("document link names", func(ctx context.Context) error {
			n, err := svc.vault.RefreshLabels(ctx)
			if err == nil && n > 0 {
				logger.Info("document link names refreshed", slog.Int("links", n))
			}
			return err
		})
	}
	return tasks
}

// verifyAudit is the -verify-audit mode, for the restore drill
// (deploy/restore-drill.sh): it checks the Audit log against its seals, as
// the upkeep and Audit log → Verify do, writes what it found to out as JSON,
// and fails on a mismatch.
func verifyAudit(ctx context.Context, a interface {
	Verify(context.Context) (audit.Verification, error)
}, out io.Writer) error {
	v, err := a.Verify(ctx)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	if !v.OK {
		return fmt.Errorf("audit seals do not match from %s: %s", v.Mismatch.Day.Format(time.DateOnly), v.Mismatch.Problem)
	}
	return nil
}
