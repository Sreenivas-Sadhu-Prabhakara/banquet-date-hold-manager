package holds

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Money is an amount in minor units — paise in India, centavos in the
// Philippines — held as a whole number so that no deposit is ever a binary
// float. Both currencies this tool serves have exactly two minor digits, so one
// integer type covers both; the currency itself is a label on the venue, never
// a factor in the arithmetic.
type Money int64

// minorDigits is 2 for both the rupee and the peso.
const minorDigits = 2

// MaxMinor caps a single amount at ten million major units, far beyond any real
// banquet deposit and low enough that a mistyped string of digits is refused
// rather than stored.
const MaxMinor Money = 10_000_000 * 100

// grouping patterns for the integer part of a typed amount. A comma is accepted
// ONLY as a well-formed thousands separator, never as a decimal mark and never
// in a group of the wrong size — the catalog has three tools that read "1,5" as
// 15 and "80,50" as 8,050. Anything that is not one of these two shapes is
// refused, naming what was typed.
var (
	// International: first group 1-3 digits, then groups of exactly 3. 100,000
	intlGroup = regexp.MustCompile(`^[0-9]{1,3}(,[0-9]{3})+$`)
	// Indian: a final group of 3, every earlier group exactly 2, first 1-2. 1,00,000
	indianGroup = regexp.MustCompile(`^[0-9]{1,2}(,[0-9]{2})*,[0-9]{3}$`)
	// Plain, no separators at all.
	plainInt = regexp.MustCompile(`^[0-9]+$`)
)

// ParseMoney reads a typed amount into minor units. An empty string is zero, so
// a blank "required deposit" means none; callers that need a positive amount
// check for one themselves. A leading rupee or peso sign and surrounding spaces
// are tolerated. The decimal mark is a point: a comma is only ever a thousands
// separator, and a decimal comma is refused.
func ParseMoney(raw string) (Money, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "\u20b9") // ₹
	s = strings.TrimPrefix(s, "\u20b1") // ₱
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return 0, nil
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("%q is a negative amount; a deposit or refund cannot be negative", raw)
	}

	intPart, fracPart := s, ""
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		intPart, fracPart = s[:dot], s[dot+1:]
		if strings.ContainsRune(fracPart, '.') {
			return 0, fmt.Errorf("%q has more than one decimal point", raw)
		}
	}
	if intPart == "" {
		intPart = "0" // ".50" means half a unit
	}

	if strings.Contains(intPart, ",") {
		if !intlGroup.MatchString(intPart) && !indianGroup.MatchString(intPart) {
			return 0, fmt.Errorf("%q is not a well-formed number: group digits as 100,000 or 1,00,000, and use a point for the decimal", raw)
		}
	} else if !plainInt.MatchString(intPart) {
		return 0, fmt.Errorf("%q is not a number", raw)
	}
	digits := strings.ReplaceAll(intPart, ",", "")

	// The fractional part is at most two digits, left-padded to minor units.
	if fracPart != "" && !plainInt.MatchString(fracPart) {
		return 0, fmt.Errorf("%q is not a number", raw)
	}
	if len(fracPart) > minorDigits {
		return 0, fmt.Errorf("%q has more than %d decimal places; amounts are to the paise or centavo", raw, minorDigits)
	}
	for len(fracPart) < minorDigits {
		fracPart += "0"
	}

	major, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is too large an amount", raw)
	}
	// Bound the whole-unit part before multiplying by 100: a digit string that
	// fits in int64 can still overflow in major*100 and wrap to a wrong (even
	// positive or zero) value that would slip past the ceiling check below. Rs
	// 1.84e17 silently read as 0 before this guard.
	if major > int64(MaxMinor)/100 {
		return 0, fmt.Errorf("%q is larger than this tool will hold (%s)", raw, FormatMinor(MaxMinor))
	}
	minor, _ := strconv.ParseInt(fracPart, 10, 64)
	total := Money(major*100 + minor)
	if total > MaxMinor {
		return 0, fmt.Errorf("%q is larger than this tool will hold (%s)", raw, FormatMinor(MaxMinor))
	}
	return total, nil
}

// FormatMinor renders minor units with international grouping and two decimals,
// e.g. 10000000 → "100,000.00". Every string this produces parses back through
// ParseMoney unchanged, so a pre-filled or exported amount round-trips.
func FormatMinor(m Money) string {
	neg := m < 0
	if neg {
		m = -m
	}
	major := int64(m) / 100
	minor := int64(m) % 100
	grouped := groupThousands(major)
	out := fmt.Sprintf("%s.%02d", grouped, minor)
	if neg {
		out = "-" + out
	}
	return out
}

// groupThousands inserts commas every three digits (international grouping,
// which this tool's own output always uses so it round-trips predictably).
func groupThousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	lead := len(s) % 3
	if lead > 0 {
		b.WriteString(s[:lead])
	}
	for i := lead; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}
