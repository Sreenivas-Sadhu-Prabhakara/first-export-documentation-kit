package exportkit

import (
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
)

// Money on an export invoice is never a binary float. Every amount in this
// package is an integer count of a currency's minor unit — paise, centavos,
// cents — and every rate is an integer count of a fixed number of decimal
// places. A packing list that disagrees with the invoice by one paise is a
// document a bank can refuse, so the arithmetic is exact by construction.

// Currency is an invoicing currency: its ISO 4217 code, how many decimal
// places its minor unit has, and the words used when an amount is written out
// on the invoice.
type Currency struct {
	Code  string `json:"code"`
	Exp   int    `json:"exp"`
	Major string `json:"major"`
	Minor string `json:"minor"`
}

// currencies is the short list a small craft exporter in India or the
// Philippines actually invoices or is paid in. Anything else is refused rather
// than guessed: a wrong exponent would move every figure on the invoice by a
// factor of a hundred, and a draft that is wrong by a factor of a hundred is
// worse than no draft at all.
var currencies = map[string]Currency{
	"USD": {"USD", 2, "US Dollars", "Cents"},
	"EUR": {"EUR", 2, "Euros", "Cents"},
	"GBP": {"GBP", 2, "Pounds Sterling", "Pence"},
	"AUD": {"AUD", 2, "Australian Dollars", "Cents"},
	"CAD": {"CAD", 2, "Canadian Dollars", "Cents"},
	"SGD": {"SGD", 2, "Singapore Dollars", "Cents"},
	"HKD": {"HKD", 2, "Hong Kong Dollars", "Cents"},
	"AED": {"AED", 2, "UAE Dirhams", "Fils"},
	"SAR": {"SAR", 2, "Saudi Riyals", "Halalas"},
	"CHF": {"CHF", 2, "Swiss Francs", "Rappen"},
	"JPY": {"JPY", 0, "Japanese Yen", ""},
	"INR": {"INR", 2, "Rupees", "Paise"},
	"PHP": {"PHP", 2, "Pesos", "Centavos"},
}

// LookupCurrency finds a currency by its code, case-insensitively.
func LookupCurrency(code string) (Currency, bool) {
	c, ok := currencies[strings.ToUpper(strings.TrimSpace(code))]
	return c, ok
}

// Currencies lists the supported currencies in code order, for the picker.
func Currencies() []Currency {
	out := make([]Currency, 0, len(currencies))
	for _, c := range currencies {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

// Indian reports whether amounts in this currency are grouped and written out
// the Indian way — lakh and crore rather than million and billion.
func (c Currency) Indian() bool { return c.Code == "INR" }

// ErrEmpty marks a decimal field the user left blank, which is a different
// answer from a zero they typed.
var ErrEmpty = errors.New("empty")

// ParseDecimal reads a plain decimal like "1,234.5" into an integer scaled by
// 10^places, exactly. It refuses more decimal places than the field holds
// rather than rounding them away, so a unit price of 12.345 in a two-place
// currency is a question asked of the user and not a silent 12.35.
func ParseDecimal(s string, places int) (int64, error) {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	if s == "" {
		return 0, ErrEmpty
	}
	neg := false
	if s[0] == '-' {
		neg, s = true, s[1:]
	}
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" && frac == "" {
		return 0, fmt.Errorf("%q is not a number", s)
	}
	if len(frac) > places {
		return 0, fmt.Errorf("%q has more than %d decimal places", s, places)
	}
	digits := whole + frac + strings.Repeat("0", places-len(frac))
	if len(digits) > 17 {
		return 0, fmt.Errorf("%q is too large", s)
	}
	var n int64
	for _, r := range digits {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("%q is not a number", s)
		}
		n = n*10 + int64(r-'0')
	}
	if neg {
		n = -n
	}
	return n, nil
}

// FormatDecimal writes an integer scaled by 10^places with thousands
// separators: international grouping (1,234,567.89), or Indian grouping
// (12,34,567.89) when indian is set.
func FormatDecimal(n int64, places int, indian bool) string {
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	digits := fmt.Sprintf("%0*d", places+1, n)
	whole, frac := digits[:len(digits)-places], digits[len(digits)-places:]
	out := group(whole, indian)
	if places > 0 {
		out += "." + frac
	}
	return sign + out
}

func group(whole string, indian bool) string {
	if len(whole) <= 3 {
		return whole
	}
	head, tail := whole[:len(whole)-3], whole[len(whole)-3:]
	step := 3
	if indian {
		step = 2
	}
	var parts []string
	for len(head) > step {
		parts = append([]string{head[len(head)-step:]}, parts...)
		head = head[:len(head)-step]
	}
	parts = append([]string{head}, parts...)
	return strings.Join(append(parts, tail), ",")
}

// Amount renders an amount in minor units as the invoice prints it, with the
// currency code in front: "USD 1,250.00".
func (c Currency) Amount(minor int64) string {
	return c.Code + " " + FormatDecimal(minor, c.Exp, c.Indian())
}

// pow10 is 10^n for the small n used here.
func pow10(n int) int64 {
	p := int64(1)
	for range n {
		p *= 10
	}
	return p
}

// mulDivRound returns a*b/d rounded half away from zero, computed in big
// integers so a large order at a high unit price cannot overflow on the way
// through.
func mulDivRound(a, b, d int64) int64 {
	if d == 0 {
		return 0
	}
	num := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	den := big.NewInt(d)
	q, r := new(big.Int).QuoRem(num, den, new(big.Int))
	if new(big.Int).Mul(new(big.Int).Abs(r), big.NewInt(2)).Cmp(new(big.Int).Abs(den)) >= 0 {
		if num.Sign() < 0 {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	return q.Int64()
}

const (
	// QtyPlaces is how many decimals a quantity is held to. Craft is sold by
	// the piece, the set, the metre and the kilogram, and a metre runs to
	// three decimals often enough to matter.
	QtyPlaces = 3
	// RatePlaces is how many decimals an exchange rate is held to.
	RatePlaces = 4
)

// LineAmount is quantity × unit price, where the quantity is scaled by
// 10^QtyPlaces and both the unit price and the answer are in the currency's
// minor units. Rounded half away from zero to the minor unit, which is what
// an invoice line does.
func LineAmount(qty, unitPriceMinor int64) int64 {
	return mulDivRound(qty, unitPriceMinor, pow10(QtyPlaces))
}

// Convert turns an amount in one currency's minor units into another's, at a
// rate held in 10^RatePlaces units of the home currency per unit of the
// invoice currency. It is used only to state the home-currency value a
// customs declaration asks for; the invoice itself stays in its own currency.
func Convert(minor int64, from Currency, rate int64, to Currency) int64 {
	return mulDivRound(minor, rate*pow10(to.Exp), pow10(from.Exp)*pow10(RatePlaces))
}
