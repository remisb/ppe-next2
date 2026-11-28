// Package retention is the one rule for when kept records are due to be
// shredded (docs/privacy/document-retention-policy.md): a period in months
// counted from an event's day, a Legal Hold that keeps a record while it
// lasts. Personnel files and the Document Vault both decide by it; each keeps
// its own records, events and shredding.
//
// Days are ISO dates (2006-01-02), the organisation's calendar days.
package retention

import "time"

// Count is where a period starts from its event's day.
type Count int

const (
	// ExactDay counts from the event's day itself (Personnel files).
	ExactDay Count = iota
	// NextJanuary1 counts from 1 January of the year after the event, as
	// Lithuania's archive rules count (the Document Vault's types).
	NextJanuary1
)

// Class is a kind of record's retention: its period and where it counts from.
type Class struct {
	Months int
	Count  Count
}

// DueDay is the day a record of class c whose event fell on day is due.
func (c Class) DueDay(day string) (string, error) {
	at, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return "", err
	}
	if c.Count == NextJanuary1 {
		at = time.Date(at.Year()+1, time.January, 1, 0, 0, 0, 0, time.UTC)
	}
	return AddMonths(at, c.Months).Format(time.DateOnly), nil
}

// AddMonths adds n months to t's date the way Postgres adds an interval of
// months: a day the target month lacks becomes its last day (31 January plus
// one month is 28 or 29 February), never a day of the month after, as
// time.AddDate would make it.
func AddMonths(t time.Time, n int) time.Time {
	y, m, d := t.Date()
	first := time.Date(y, m+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return time.Date(first.Year(), first.Month(), min(d, last), 0, 0, 0, 0, time.UTC)
}

// Held reports whether a Legal Hold until holdUntil still keeps a record on
// today: it does through its last day.
func Held(holdUntil *string, today string) bool {
	return holdUntil != nil && *holdUntil >= today
}

// IsDue reports whether a record due on due (nil: not known yet, or never)
// is due on today.
func IsDue(due *string, today string) bool {
	return due != nil && *due <= today
}
