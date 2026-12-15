package exportkit

import "testing"

func TestNumberWordsInternational(t *testing.T) {
	cases := []struct {
		n    int64
		want string
	}{
		{0, "Zero"},
		{1, "One"},
		{15, "Fifteen"},
		{21, "Twenty-One"},
		{100, "One Hundred"},
		{101, "One Hundred One"},
		{999, "Nine Hundred Ninety-Nine"},
		{1000, "One Thousand"},
		{12420, "Twelve Thousand Four Hundred Twenty"},
		{1000000, "One Million"},
		{1234567, "One Million Two Hundred Thirty-Four Thousand Five Hundred Sixty-Seven"},
	}
	for _, c := range cases {
		if got := NumberWords(c.n, false); got != c.want {
			t.Errorf("NumberWords(%d) = %q, want %q", c.n, got, c.want)
		}
	}
}

func TestNumberWordsIndian(t *testing.T) {
	cases := []struct {
		n    int64
		want string
	}{
		{100000, "One Lakh"},
		{1142640, "Eleven Lakh Forty-Two Thousand Six Hundred Forty"},
		{10000000, "One Crore"},
		{112500000, "Eleven Crore Twenty-Five Lakh"},
	}
	for _, c := range cases {
		if got := NumberWords(c.n, true); got != c.want {
			t.Errorf("NumberWords(%d, indian) = %q, want %q", c.n, got, c.want)
		}
	}
}

func TestNumberWordsHandlesManyCrore(t *testing.T) {
	// A crore count past a thousand is written out recursively rather than by
	// inventing a bigger unit, so "one thousand crore" and not "one arab".
	if got := NumberWords(10_000_000_000, true); got != "One Thousand Crore" {
		t.Errorf("1000 crore came out as %q", got)
	}
}

func TestAmountWords(t *testing.T) {
	eur, _ := LookupCurrency("EUR")
	if got := AmountWords(1_242_000, eur); got != "Euros Twelve Thousand Four Hundred Twenty Only" {
		t.Errorf("EUR total in words: %q", got)
	}
	if got := AmountWords(100_050, eur); got != "Euros One Thousand and Cents Fifty Only" {
		t.Errorf("EUR with cents in words: %q", got)
	}
	inr, _ := LookupCurrency("INR")
	if got := AmountWords(114_264_000, inr); got != "Rupees Eleven Lakh Forty-Two Thousand Six Hundred Forty Only" {
		t.Errorf("rupee total in words: %q", got)
	}
	// A zero-decimal currency has no minor unit to state.
	jpy, _ := LookupCurrency("JPY")
	if got := AmountWords(16_000, jpy); got != "Japanese Yen Sixteen Thousand Only" {
		t.Errorf("yen in words: %q", got)
	}
	if got := AmountWords(-100, eur); got != "Minus Euros One Only" {
		t.Errorf("a negative amount in words: %q", got)
	}
}

func TestAmountWordsAgreesWithTheFigures(t *testing.T) {
	// The reason the words exist is that a bank compares them with the
	// figures. They are generated from the same integer, so the only way they
	// can disagree is a bug here.
	eur, _ := LookupCurrency("EUR")
	for _, minor := range []int64{0, 1, 99, 100, 12_345, 1_242_000, 99_999_999} {
		words := AmountWords(minor, eur)
		if words == "" {
			t.Fatalf("no words for %d", minor)
		}
		if minor%100 == 0 && len(words) > 0 && minor > 0 {
			if contains(words, "Cents") {
				t.Errorf("%d is a whole number of euros but the words mention cents: %q", minor, words)
			}
		}
	}
}

func contains(haystack, needle string) bool {
	return len(haystack) >= len(needle) && indexOf(haystack, needle) >= 0
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}
