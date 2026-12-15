package exportkit

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Date is a calendar day with no time and no zone. Every date in this tool is
// a day printed on a document — an invoice date, the date on a bill of lading,
// the day a Letter of Undertaking runs to — and a clock or a zone has no
// business near it. Comparing two time.Time values parsed in different zones
// is the classic way to be one day out on a validity.
type Date struct {
	Year  int        `json:"year"`
	Month time.Month `json:"month"`
	Day   int        `json:"day"`
}

// ISO is the only format read or written: YYYY-MM-DD, which is what an
// <input type="date"> sends and what a spreadsheet sorts correctly.
const ISO = "2006-01-02"

// NewDate normalises as it builds. Callers that need the stricter behaviour
// use ParseDate, which refuses a day that is not in its month.
func NewDate(year int, month time.Month, day int) Date {
	return fromTime(time.Date(year, month, day, 0, 0, 0, 0, time.UTC))
}

func fromTime(t time.Time) Date {
	return Date{Year: t.Year(), Month: t.Month(), Day: t.Day()}
}

// Time is the midnight UTC instant of the day, used only as the engine for
// date arithmetic. It never escapes this package as a time.
func (d Date) Time() time.Time {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC)
}

// Zero reports whether the date was never set. "Not recorded" is a meaningful
// state here: a Letter of Undertaking whose validity nobody typed in cannot be
// checked against an invoice date, and the tool says so rather than guessing.
func (d Date) Zero() bool { return d.Year == 0 && d.Month == 0 && d.Day == 0 }

// String renders YYYY-MM-DD, or an empty string for a date never set.
func (d Date) String() string {
	if d.Zero() {
		return ""
	}
	return d.Time().Format(ISO)
}

// Long renders the day the way a document prints it: 8 December 2026.
func (d Date) Long() string {
	if d.Zero() {
		return ""
	}
	return d.Time().Format("2 January 2006")
}

// Before, After and Equal compare calendar days.
func (d Date) Before(o Date) bool { return d.Time().Before(o.Time()) }
func (d Date) After(o Date) bool  { return d.Time().After(o.Time()) }
func (d Date) Equal(o Date) bool  { return d == o }

// AddDays moves the day by n days, forwards or backwards.
func (d Date) AddDays(n int) Date { return fromTime(d.Time().AddDate(0, 0, n)) }

// AddMonths moves the day by n months and clamps to the end of a shorter
// month, so 31 May plus nine months is the end of February rather than the
// first or second of March. Go's AddDate rolls over instead, which would put a
// realisation due date in the wrong month.
func (d Date) AddMonths(n int) Date {
	t := d.Time()
	target := t.AddDate(0, n, 0)
	// Rolled over into the following month: step back to that month's last day.
	if back := target.AddDate(0, -n, 0); back.Day() != t.Day() {
		target = target.AddDate(0, 0, -target.Day())
	}
	return fromTime(target)
}

// DaysUntil is the number of whole days from d to o: positive when o is in
// the future, negative when it has gone by.
func (d Date) DaysUntil(o Date) int {
	return int(o.Time().Sub(d.Time()).Hours() / 24)
}

// ParseDate reads YYYY-MM-DD and refuses a day that does not exist in its
// month, so 2026-02-30 is an error rather than quietly becoming March. An
// empty string parses to the zero date without complaint, because "not
// recorded" is a legitimate answer from a form.
func ParseDate(raw string) (Date, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Date{}, nil
	}
	t, err := time.ParseInLocation(ISO, raw, time.UTC)
	if err != nil {
		return Date{}, fmt.Errorf("%q is not a date in YYYY-MM-DD form", raw)
	}
	// time.Parse normalises an impossible day instead of refusing it, so the
	// only reliable check is to format it back and compare.
	if t.Format(ISO) != raw {
		return Date{}, fmt.Errorf("%q is not a real date", raw)
	}
	return fromTime(t), nil
}

// MustDate is for tests and fixed constants.
func MustDate(raw string) Date {
	d, err := ParseDate(raw)
	if err != nil {
		panic(err)
	}
	return d
}

// Today is the local calendar day.
func Today() Date {
	now := time.Now()
	return NewDate(now.Year(), now.Month(), now.Day())
}

// MarshalJSON writes a date as the ISO string the browser's date input uses,
// and the zero date as an empty string.
func (d Date) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

// UnmarshalJSON reads either the ISO string or the three-number object, so a
// data file written by an older build still loads.
func (d *Date) UnmarshalJSON(raw []byte) error {
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		parsed, err := ParseDate(text)
		if err != nil {
			return err
		}
		*d = parsed
		return nil
	}
	var parts struct {
		Year  int        `json:"year"`
		Month time.Month `json:"month"`
		Day   int        `json:"day"`
	}
	if err := json.Unmarshal(raw, &parts); err != nil {
		return fmt.Errorf("%s is not a date", raw)
	}
	*d = Date{Year: parts.Year, Month: parts.Month, Day: parts.Day}
	return nil
}
