package system

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/audit"
)

// Store is the error list's and the database status's persistence.
// Implementations translate storage errors and never validate.
type Store interface {
	// RecordError adds one occurrence of ev: to the newest row with its
	// fingerprint last seen at or after foldSince (count, last_seen and the
	// last_* columns), else as a new row.
	RecordError(ctx context.Context, ev ErrorEvent, foldSince time.Time) error
	// ListErrors returns up to q.Limit rows matching q, last seen first.
	ListErrors(ctx context.Context, q ErrorQuery) ([]ErrorEvent, error)
	// CountErrors counts the error list's rows by kind; a kind with none is 0.
	CountErrors(ctx context.Context) (map[Kind]int, error)
	// NewErrorKinds counts the fingerprints first seen at or after since and
	// on no row before it.
	NewErrorKinds(ctx context.Context, since time.Time) (int, error)
	// PurgeErrors deletes the rows last seen before before.
	PurgeErrors(ctx context.Context, before time.Time) (int64, error)
	// Database reads the database's status, with the size sample from at
	// least GrowthSpan before now.
	Database(ctx context.Context, now time.Time) (Database, error)
	// SampleSize records the database's size for day (replacing that day's).
	SampleSize(ctx context.Context, day time.Time) error
	// VersionErrors counts, for each version of source's app, the kinds of
	// error whose latest occurrence came from it and their occurrences.
	VersionErrors(ctx context.Context, source string) (map[string]VersionErrors, error)
	// RecordUpkeep adds one upkeep run and deletes those that finished before
	// prune.
	RecordUpkeep(ctx context.Context, run UpkeepRun, prune time.Time) error
	// LastUpkeep is the latest finished upkeep run; false when there is none.
	LastUpkeep(ctx context.Context) (UpkeepRun, bool, error)
}

// UpkeepRun is one run of the hourly upkeep as kept (upkeep_runs): Result is
// what it did (its counts), Tasks each task's time and outcome, both JSON as
// the API writes them.
type UpkeepRun struct {
	ID         uuid.UUID
	Runner     string // api, worker or manual
	StartedAt  time.Time
	FinishedAt time.Time
	Failed     bool
	Result     json.RawMessage
	Tasks      json.RawMessage
}

// UpkeepKept is how long upkeep runs are kept.
const UpkeepKept = 30 * 24 * time.Hour

// VersionErrors is the error list as one version of a published app left it:
// the kinds of error last seen on it (one row each) and how often they came.
type VersionErrors struct {
	Kinds       int `json:"kinds"`
	Occurrences int `json:"occurrences"`
}

// Service records and reads the error list and the database's status.
type Service struct {
	store    Store
	now      func() time.Time
	newID    func() uuid.UUID
	recorded func(Kind)
}

// Option configures a Service.
type Option func(*Service)

// WithClock replaces the clock (UTC, microseconds, as Postgres stores them).
func WithClock(now func() time.Time) Option { return func(s *Service) { s.now = now } }

// WithRecorded calls f with the kind of every error recorded (the metrics).
func WithRecorded(f func(Kind)) Option { return func(s *Service) { s.recorded = f } }

// NewService is the system service over store.
func NewService(store Store, opts ...Option) *Service {
	s := &Service{
		store:    store,
		now:      func() time.Time { return time.Now().UTC().Truncate(time.Microsecond) },
		newID:    uuid.New,
		recorded: func(Kind) {},
	}
	for _, o := range opts {
		o(s)
	}
	return s
}

// Record puts one occurrence of r on the error list, with the request ctx
// carries (audit.RequestFrom): its ID, app, signed-in user and browser.
func (s *Service) Record(ctx context.Context, r Report) error {
	r, err := r.check()
	if err != nil {
		return err
	}
	req := audit.RequestFrom(ctx)
	now := s.now()
	ev := ErrorEvent{
		ID: s.newID(), Fingerprint: fingerprint(r), Kind: r.Kind, Route: r.Route, Method: r.Method,
		Message: r.Message, Stack: r.Stack, FirstSeen: now, LastSeen: now, Count: 1,
	}
	if r.Status != 0 {
		ev.Status = &r.Status
	}
	src := req.Source
	ev.Source = &src
	if req.AppVersion != "" {
		v := req.AppVersion
		ev.AppVersion = &v
	}
	if req.ID != "" {
		ev.LastRequestID = &req.ID
	}
	if req.UserID != uuid.Nil {
		ev.LastUserID = &req.UserID
	}
	if req.UserAgent != "" {
		ua := cut(req.UserAgent, maxAgent)
		ev.LastUserAgent = &ua
	}
	if err := s.store.RecordError(ctx, ev, now.Add(-FoldWithin)); err != nil {
		return err
	}
	s.recorded(r.Kind)
	return nil
}

// Errors is one page of the error list, the latest occurrence first.
// VersionErrors returns the error list by version of a published app
// (App Launcher's Trials view): each kind counts for the version its latest
// occurrence came from, as error_events.app_version keeps only that one.
func (s *Service) VersionErrors(ctx context.Context, app string) (map[string]VersionErrors, error) {
	return s.store.VersionErrors(ctx, app)
}

// Errors is one page of the error list, last seen first; the first page also
// counts the rows by kind.
func (s *Service) Errors(ctx context.Context, f ErrorFilter) (ErrorPage, error) {
	if f.Kind != "" && !IsKind(f.Kind) {
		return ErrorPage{}, fieldError("kind", "is not known")
	}
	limit, err := audit.PageLimit(f.PageSize, fieldError)
	if err != nil {
		return ErrorPage{}, err
	}
	// One more than the page shows tells whether another page follows.
	rows, err := s.store.ListErrors(ctx, ErrorQuery{Kind: f.Kind, After: f.After, Limit: limit + 1})
	if err != nil {
		return ErrorPage{}, err
	}
	page := ErrorPage{}
	page.Errors, page.Next = audit.NextPage(rows, limit, func(e ErrorEvent) audit.Cursor { return audit.Cursor{At: e.LastSeen, ID: e.ID} })
	if f.After == nil {
		counts, err := s.store.CountErrors(ctx)
		if err != nil {
			return ErrorPage{}, err
		}
		page.Counts = &counts
	}
	return page, nil
}

// Error is one row of the error list, or ErrNotFound.
func (s *Service) Error(ctx context.Context, id uuid.UUID) (ErrorEvent, error) {
	rows, err := s.store.ListErrors(ctx, ErrorQuery{ID: &id, Limit: 1})
	if err != nil {
		return ErrorEvent{}, err
	}
	if len(rows) == 0 {
		return ErrorEvent{}, ErrNotFound
	}
	return rows[0], nil
}

// NewErrorKinds counts the kinds of error first seen in the last day.
func (s *Service) NewErrorKinds(ctx context.Context) (int, error) {
	return s.store.NewErrorKinds(ctx, s.now().Add(-24*time.Hour))
}

// Purge deletes the rows last seen over Retention ago.
func (s *Service) Purge(ctx context.Context) (int64, error) {
	return s.store.PurgeErrors(ctx, s.now().Add(-Retention))
}

// Database is the database's status now.
func (s *Service) Database(ctx context.Context) (Database, error) {
	return s.store.Database(ctx, s.now())
}

// SampleSize records today's size of the database (UTC days).
func (s *Service) SampleSize(ctx context.Context) error {
	return s.store.SampleSize(ctx, s.now().Truncate(24*time.Hour))
}

// RecordUpkeep keeps run and lets runs older than UpkeepKept go.
func (s *Service) RecordUpkeep(ctx context.Context, run UpkeepRun) error {
	if run.ID == uuid.Nil {
		run.ID = uuid.New()
	}
	return s.store.RecordUpkeep(ctx, run, run.FinishedAt.Add(-UpkeepKept))
}

// LastUpkeep is the latest upkeep run; false when none has finished yet.
func (s *Service) LastUpkeep(ctx context.Context) (UpkeepRun, bool, error) {
	return s.store.LastUpkeep(ctx)
}
