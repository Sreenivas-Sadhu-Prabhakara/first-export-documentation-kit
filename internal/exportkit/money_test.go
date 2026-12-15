package exportkit

import "testing"

func TestParseDecimalExact(t *testing.T) {
	cases := []struct {
		in     string
		places int
		want   int64
	}{
		{"0", 2, 0},
		{"1", 2, 100},
		{"1.5", 2, 150},
		{"1.05", 2, 105},
		{"1,234.56", 2, 123456},
		{"12,34,567.89", 2, 123456789},
		{"-4.20", 2, -420},
		{".5", 2, 50},
		{"600", 3, 600000},
		{"0.125", 3, 125},
		{"1000", 0, 1000},
	}
	for _, c := range cases {
		got, err := ParseDecimal(c.in, c.places)
		if err != nil {
			t.Errorf("ParseDecimal(%q, %d): %v", c.in, c.places, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseDecimal(%q, %d) = %d, want %d", c.in, c.places, got, c.want)
		}
	}
}

func TestParseDecimalRefusesRatherThanRounds(t *testing.T) {
	// 12.345 in a two-place currency is a question, not a 12.35. An invoice
	// that silently rounds a unit price is an invoice whose total nobody can
	// reproduce.
	if _, err := ParseDecimal("12.345", 2); err == nil {
		t.Fatal("ParseDecimal accepted three decimals in a two-place field")
	}
	if _, err := ParseDecimal("", 2); err != ErrEmpty {
		t.Fatalf("an empty field should report ErrEmpty, got %v", err)
	}
	for _, bad := range []string{"abc", "1.2.3", "12a", "-"} {
		if _, err := ParseDecimal(bad, 2); err == nil {
			t.Errorf("ParseDecimal accepted %q", bad)
		}
	}
}

func TestFormatDecimalGrouping(t *testing.T) {
	cases := []struct {
		n      int64
		places int
		indian bool
		want   string
	}{
		{0, 2, false, "0.00"},
		{5, 2, false, "0.05"},
		{123456789, 2, false, "1,234,567.89"},
		{123456789, 2, true, "12,34,567.89"},
		{100000, 2, true, "1,000.00"},
		{-150, 2, false, "-1.50"},
		{1000, 0, false, "1,000"},
		{378000, 3, false, "378.000"},
	}
	for _, c := range cases {
		if got := FormatDecimal(c.n, c.places, c.indian); got != c.want {
			t.Errorf("FormatDecimal(%d, %d, %v) = %q, want %q", c.n, c.places, c.indian, got, c.want)
		}
	}
}

func TestFormatDecimalRoundTrips(t *testing.T) {
	for _, n := range []int64{0, 1, 99, 100, 101, 999999, 1234567890} {
		text := FormatDecimal(n, 2, false)
		back, err := ParseDecimal(text, 2)
		if err != nil {
			t.Fatalf("ParseDecimal(%q): %v", text, err)
		}
		if back != n {
			t.Errorf("%d formatted as %q parsed back as %d", n, text, back)
		}
	}
}

func TestLineAmountRoundsHalfAway(t *testing.T) {
	// 600 pieces at 14.50 is 8700.00 exactly: the quantity is scaled by a
	// thousand and the price is in minor units, so the only way this goes
	// wrong is a float.
	if got := LineAmount(600_000, 1450); got != 870_000 {
		t.Errorf("600 × 14.50 = %d minor units, want 870000", got)
	}
	// A third of a metre at 10.00 is 3.33 and a third, which rounds up to
	// 3.34 at the half, away from zero.
	if got := LineAmount(333, 1000); got != 333 {
		t.Errorf("0.333 × 10.00 = %d, want 333", got)
	}
	if got := LineAmount(1500, 1); got != 2 {
		t.Errorf("1.5 × 0.01 = %d, want 2 (rounded half away from zero)", got)
	}
}

func TestLineAmountDoesNotOverflow(t *testing.T) {
	// A big order at a big price, computed in big integers on the way through.
	got := LineAmount(1_000_000_000*1000, 1_000_000)
	if got != 1_000_000_000*1_000_000 {
		t.Errorf("a large line came out as %d", got)
	}
}

func TestConvertUsesTheRateNotAFloat(t *testing.T) {
	eur, _ := LookupCurrency("EUR")
	inr, _ := LookupCurrency("INR")
	// EUR 12,420.00 at 92.0000 INR per EUR is INR 11,42,640.00.
	if got := Convert(1_242_000, eur, 920_000, inr); got != 114_264_000 {
		t.Errorf("conversion gave %d paise, want 114264000", got)
	}
	// Into a zero-decimal currency the minor unit is the major unit.
	jpy, _ := LookupCurrency("JPY")
	if got := Convert(10_000, eur, 1_600_000, jpy); got != 16_000 {
		t.Errorf("EUR 100.00 at 160 JPY gave %d yen, want 16000", got)
	}
}

func TestCurrencyLookupIsCaseInsensitiveAndRefusesTheUnknown(t *testing.T) {
	if c, ok := LookupCurrency(" php "); !ok || c.Code != "PHP" || c.Minor != "Centavos" {
		t.Fatalf("PHP lookup gave %+v, %v", c, ok)
	}
	if _, ok := LookupCurrency("XYZ"); ok {
		t.Fatal("an unknown currency was accepted; a wrong exponent moves every figure by a hundred")
	}
	if len(Currencies()) < 10 {
		t.Fatal("the currency list is shorter than expected")
	}
}

func TestAmountRendersWithTheCode(t *testing.T) {
	inr, _ := LookupCurrency("INR")
	if got := inr.Amount(114_264_000); got != "INR 11,42,640.00" {
		t.Errorf("rupee amount rendered as %q", got)
	}
	jpy, _ := LookupCurrency("JPY")
	if got := jpy.Amount(16_000); got != "JPY 16,000" {
		t.Errorf("yen amount rendered as %q", got)
	}
}
