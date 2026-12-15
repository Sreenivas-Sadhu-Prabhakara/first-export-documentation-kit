package exportkit

import (
	"encoding/json"
	"testing"
	"time"
)

func TestParseDateRefusesADayThatIsNotInItsMonth(t *testing.T) {
	for _, bad := range []string{"2026-02-30", "2027-02-29", "2026-13-01", "2026-00-10", "18/11/2026", "2026-11-18T00:00:00Z"} {
		if _, err := ParseDate(bad); err == nil {
			t.Errorf("ParseDate accepted %q", bad)
		}
	}
	if d, err := ParseDate(""); err != nil || !d.Zero() {
		t.Fatalf("an empty date should be the zero date, got %v, %v", d, err)
	}
	if d, err := ParseDate("2024-02-29"); err != nil || d.Day != 29 {
		t.Fatalf("a real leap day was refused: %v, %v", d, err)
	}
}

func TestAddMonthsClampsRatherThanRollingOver(t *testing.T) {
	// 31 May plus nine months is the end of February, not the first or second
	// of March. Go's own AddDate rolls over, which is how a realisation due
	// date lands in the wrong month.
	cases := []struct {
		from   string
		months int
		want   string
	}{
		{"2026-05-31", 9, "2027-02-28"},
		{"2024-05-31", 9, "2025-02-28"},
		{"2026-11-30", 3, "2027-02-28"},
		{"2027-11-30", 3, "2028-02-29"},
		{"2026-01-31", 1, "2026-02-28"},
		{"2026-12-12", 9, "2027-09-12"},
		{"2026-03-15", 0, "2026-03-15"},
	}
	for _, c := range cases {
		got := MustDate(c.from).AddMonths(c.months)
		if got.String() != c.want {
			t.Errorf("%s + %d months = %s, want %s", c.from, c.months, got, c.want)
		}
	}
}

func TestAddDaysAndDaysUntil(t *testing.T) {
	start := MustDate("2026-12-12")
	if got := start.AddDays(-30); got.String() != "2026-11-12" {
		t.Errorf("thirty days before 12 December is %s", got)
	}
	if got := start.AddDays(21); got.String() != "2027-01-02" {
		t.Errorf("twenty-one days after 12 December is %s", got)
	}
	if got := MustDate("2026-11-18").DaysUntil(MustDate("2026-12-12")); got != 24 {
		t.Errorf("18 November to 12 December is %d days, want 24", got)
	}
	if got := MustDate("2026-12-12").DaysUntil(MustDate("2026-11-18")); got != -24 {
		t.Errorf("going backwards gave %d days, want -24", got)
	}
}

func TestDateComparisonsAndRendering(t *testing.T) {
	a, b := MustDate("2026-11-18"), MustDate("2026-12-12")
	if !a.Before(b) || !b.After(a) || a.Equal(b) {
		t.Fatal("date comparison is wrong")
	}
	if a.Long() != "18 November 2026" {
		t.Errorf("Long() gave %q", a.Long())
	}
	if (Date{}).Long() != "" || (Date{}).String() != "" {
		t.Error("the zero date should render as nothing at all")
	}
	if NewDate(2026, time.November, 18) != a {
		t.Error("NewDate and ParseDate disagree")
	}
}

func TestDateJSONIsTheISOString(t *testing.T) {
	raw, err := json.Marshal(MustDate("2026-11-18"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `"2026-11-18"` {
		t.Errorf("a date marshalled as %s", raw)
	}
	if raw, _ = json.Marshal(Date{}); string(raw) != `""` {
		t.Errorf("the zero date marshalled as %s", raw)
	}

	var d Date
	if err := json.Unmarshal([]byte(`"2026-12-12"`), &d); err != nil || d.String() != "2026-12-12" {
		t.Fatalf("unmarshalling the ISO string gave %v, %v", d, err)
	}
	// A data file written by an older build held the three numbers.
	if err := json.Unmarshal([]byte(`{"year":2026,"month":12,"day":12}`), &d); err != nil || d.String() != "2026-12-12" {
		t.Fatalf("unmarshalling the object form gave %v, %v", d, err)
	}
	if err := json.Unmarshal([]byte(`"not a date"`), &d); err == nil {
		t.Error("unmarshalling nonsense was accepted")
	}
}
