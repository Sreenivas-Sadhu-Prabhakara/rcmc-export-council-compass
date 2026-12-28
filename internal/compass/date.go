// Package compass is the pure logic of the RCMC & Export-Council Compass: it
// maps an exporter's product lines and target schemes to the export promotion
// council, commodity board or development authority they need a registration
// with, and tracks the validity of the IEC and every registration held.
//
// Nothing here touches the network, the disk or the clock except Today. Every
// function takes the date it is asked about, so every answer can be tested.
package compass

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Date is a calendar day with no time and no zone. Registrations are valid
// through the whole of their last day, so a day is the right unit.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// NewDate builds a date, normalising overflow the way time.Date does.
func NewDate(year int, month time.Month, day int) Date {
	return fromTime(time.Date(year, month, day, 0, 0, 0, 0, time.UTC))
}

func fromTime(t time.Time) Date { return Date{t.Year(), t.Month(), t.Day()} }

// Today is the local calendar date on this machine.
func Today() Date {
	now := time.Now()
	return Date{now.Year(), now.Month(), now.Day()}
}

// ParseDate reads YYYY-MM-DD. An empty string is the zero date, meaning "not
// recorded".
func ParseDate(raw string) (Date, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Date{}, nil
	}
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return Date{}, fmt.Errorf("%q is not a date in the form YYYY-MM-DD", raw)
	}
	return fromTime(t), nil
}

// Zero reports whether the date was never set.
func (d Date) Zero() bool { return d.Year == 0 }

func (d Date) time() time.Time { return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC) }

// String is YYYY-MM-DD, or empty for the zero date.
func (d Date) String() string {
	if d.Zero() {
		return ""
	}
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, int(d.Month), d.Day)
}

// AddMonths moves the date by n calendar months.
// shortcut: a month-end day overflows the way time.AddDate does (31 August + 6 months = 3 March); fine for a membership-period check.
func (d Date) AddMonths(n int) Date { return fromTime(d.time().AddDate(0, n, 0)) }

// AddDays moves the date by n days.
func (d Date) AddDays(n int) Date { return fromTime(d.time().AddDate(0, 0, n)) }

// Before reports whether d is strictly earlier than other.
func (d Date) Before(other Date) bool { return d.time().Before(other.time()) }

// After reports whether d is strictly later than other.
func (d Date) After(other Date) bool { return d.time().After(other.time()) }

// DaysUntil is the number of whole days from d to other; negative if other is
// earlier.
func (d Date) DaysUntil(other Date) int {
	return int(other.time().Sub(d.time()).Hours() / 24)
}

// FYStart is the year in which the Indian financial year containing d began
// (April to March). 15 March 2025 is in FY 2024-25, so it returns 2024.
func (d Date) FYStart() int {
	if d.Month >= time.April {
		return d.Year
	}
	return d.Year - 1
}

// FYLabel names the financial year containing d, e.g. "2024-25".
func (d Date) FYLabel() string {
	start := d.FYStart()
	return fmt.Sprintf("%d-%02d", start, (start+1)%100)
}

// MarshalJSON writes the date as "YYYY-MM-DD", or "" when unset.
func (d Date) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

// UnmarshalJSON reads "YYYY-MM-DD" or "".
func (d *Date) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return fmt.Errorf("a date must be a string: %w", err)
	}
	parsed, err := ParseDate(s)
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}
