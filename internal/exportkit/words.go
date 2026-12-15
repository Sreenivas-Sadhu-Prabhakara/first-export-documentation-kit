package exportkit

import "strings"

// An export invoice states the total in words as well as in figures, because
// a documentary credit is examined against both and a bank will refuse a
// document where they disagree. The words are generated from the same integer
// as the figures, so they cannot disagree.

var ones = []string{"", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine",
	"Ten", "Eleven", "Twelve", "Thirteen", "Fourteen", "Fifteen", "Sixteen", "Seventeen", "Eighteen", "Nineteen"}

var tens = []string{"", "", "Twenty", "Thirty", "Forty", "Fifty", "Sixty", "Seventy", "Eighty", "Ninety"}

// under1000 writes 0 < n < 1000.
func under1000(n int64) string {
	var parts []string
	if n >= 100 {
		parts = append(parts, ones[n/100], "Hundred")
		n %= 100
	}
	if n >= 20 {
		w := tens[n/10]
		if n%10 != 0 {
			w += "-" + ones[n%10]
		}
		parts = append(parts, w)
	} else if n > 0 {
		parts = append(parts, ones[n])
	}
	return strings.Join(parts, " ")
}

type scale struct {
	size int64
	name string
}

var international = []scale{{1_000_000_000_000, "Trillion"}, {1_000_000_000, "Billion"}, {1_000_000, "Million"}, {1_000, "Thousand"}}

var indianScales = []scale{{10_000_000, "Crore"}, {100_000, "Lakh"}, {1_000, "Thousand"}}

// NumberWords writes a non-negative whole number in English words, in the
// international system (million, billion) or the Indian one (lakh, crore).
func NumberWords(n int64, indian bool) string {
	if n <= 0 {
		return "Zero"
	}
	scales := international
	if indian {
		scales = indianScales
	}
	var parts []string
	for _, s := range scales {
		if n >= s.size {
			// A crore count can itself run past a thousand, so it is written
			// out recursively rather than by inventing a larger unit.
			parts = append(parts, NumberWords(n/s.size, indian), s.name)
			n %= s.size
		}
	}
	if n > 0 {
		parts = append(parts, under1000(n))
	}
	return strings.Join(parts, " ")
}

// AmountWords writes an amount in a currency's minor units the way an export
// invoice states it: "US Dollars One Thousand and Cents Fifty Only". Rupee
// amounts use lakh and crore; every other currency uses million and billion.
func AmountWords(minor int64, c Currency) string {
	if minor < 0 {
		return "Minus " + AmountWords(-minor, c)
	}
	major, frac := minor, int64(0)
	if c.Exp > 0 {
		major, frac = minor/pow10(c.Exp), minor%pow10(c.Exp)
	}
	out := c.Major + " " + NumberWords(major, c.Indian())
	if frac > 0 && c.Minor != "" {
		out += " and " + c.Minor + " " + NumberWords(frac, false)
	}
	return out + " Only"
}
