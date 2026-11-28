package retention

import (
	"testing"
	"time"
)

func TestDueDay(t *testing.T) {
	for _, tc := range []struct {
		class Class
		day   string
		want  string
	}{
		{Class{36, ExactDay}, "2026-11-28", "2029-11-28"},
		{Class{1, ExactDay}, "2026-01-31", "2026-02-28"}, // the month lacks the 31st: its last day
		{Class{1, ExactDay}, "2028-01-31", "2028-02-29"}, // a leap year
		{Class{12, ExactDay}, "2028-02-29", "2029-02-28"},
		{Class{3, ExactDay}, "2026-11-30", "2027-02-28"},
		{Class{0, ExactDay}, "2026-12-31", "2026-12-31"},
		{Class{120, NextJanuary1}, "2026-11-28", "2037-01-01"},
		{Class{36, NextJanuary1}, "2026-12-31", "2030-01-01"},
		{Class{12, NextJanuary1}, "2027-01-01", "2029-01-01"},
	} {
		got, err := tc.class.DueDay(tc.day)
		if err != nil || got != tc.want {
			t.Errorf("%+v from %s = %s, %v; want %s", tc.class, tc.day, got, err, tc.want)
		}
	}
	if _, err := (Class{12, ExactDay}).DueDay("28.11.2026"); err == nil {
		t.Error("a day not ISO must be an error")
	}
}

func TestAddMonthsNeverSpillsIntoTheNextMonth(t *testing.T) {
	for d := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC); d.Year() < 2029; d = d.AddDate(0, 0, 1) {
		for _, n := range []int{1, 2, 11, 12, 13, 36, 600} {
			got := AddMonths(d, n)
			wantMonth := time.Date(d.Year(), d.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
			if got.Year() != wantMonth.Year() || got.Month() != wantMonth.Month() || got.Day() > d.Day() {
				t.Fatalf("%s + %d months = %s", d.Format(time.DateOnly), n, got.Format(time.DateOnly))
			}
		}
	}
}

func TestHeldAndDue(t *testing.T) {
	day := func(s string) *string { return &s }
	if !Held(day("2026-11-28"), "2026-11-28") || Held(day("2026-11-27"), "2026-11-28") || Held(nil, "2026-11-28") {
		t.Error("a hold keeps through its last day, not after")
	}
	if !IsDue(day("2026-11-28"), "2026-11-28") || IsDue(day("2026-11-29"), "2026-11-28") || IsDue(nil, "2026-11-28") {
		t.Error("due on its day and after; never when not known")
	}
}
