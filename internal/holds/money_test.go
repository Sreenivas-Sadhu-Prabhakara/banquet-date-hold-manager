package holds

import "testing"

func TestParseMoneyValid(t *testing.T) {
	cases := map[string]Money{
		"":                0,
		"0":               0,
		"100000":          10000000,   // plain
		"100,000":         10000000,   // international grouping
		"1,00,000":        10000000,   // Indian grouping, same value
		"1,00,00,000":     1000000000, // one crore, the boundary of what we hold
		"50,000.50":       5000050,    // grouping with a decimal
		"50000.5":         5000050,    // one decimal digit is padded
		".5":              50,         // half a unit, no integer part
		"\u20b950,000":    5000000,    // a rupee sign is tolerated
		"\u20b1 1,250.00": 125000,     // a peso sign and a space
		"  1,250  ":       125000,     // surrounding space
	}
	for in, want := range cases {
		got, err := ParseMoney(in)
		if err != nil {
			t.Errorf("ParseMoney(%q) errored: %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("ParseMoney(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestParseMoneyRejects(t *testing.T) {
	// Every one of these has bitten a tool in this catalog by being silently
	// coerced into a wrong number.
	bad := []string{
		"1,5",            // group of one digit — would have read as 15
		"1,00,00",        // malformed Indian group — would have read as 10,000
		"80,50",          // a decimal comma — would have read as 8,050
		"50,0000",        // group of four digits
		"1,000,00",       // trailing two-digit group in international form
		"5.555",          // three decimal places
		"5.5.5",          // two decimal points
		"-500",           // negative
		"abc",            // not a number
		"12,34,5",        // last group not three digits
		"99999999999999", // far past the ceiling
		// Digit strings that fit in int64 but overflow major*100 and used to
		// wrap to a wrong value (0 or negative) that slipped past the ceiling.
		"184467440737095516.16",
		"92233720368547758.08",
		"99999999999999999",
	}
	for _, in := range bad {
		if got, err := ParseMoney(in); err == nil {
			t.Errorf("ParseMoney(%q) should have been refused, got %d", in, got)
		}
	}
}

func TestMoneyRoundTrip(t *testing.T) {
	// Every amount the tool writes into a field or an export must read back
	// through the same parser, grouped form and plain form alike.
	vals := []Money{0, 5, 50, 100, 125000, 5000050, 10000000, 1000000000}
	for _, v := range vals {
		g := FormatMinor(v)
		back, err := ParseMoney(g)
		if err != nil || back != v {
			t.Errorf("FormatMinor(%d)=%q did not round-trip: back=%d err=%v", v, g, back, err)
		}
		p := FormatPlain(v)
		backP, err := ParseMoney(p)
		if err != nil || backP != v {
			t.Errorf("FormatPlain(%d)=%q did not round-trip: back=%d err=%v", v, p, backP, err)
		}
	}
}

func TestFormatMinorGrouping(t *testing.T) {
	cases := map[Money]string{
		0:          "0.00",
		50:         "0.50",
		125000:     "1,250.00",
		10000000:   "100,000.00",
		1000000000: "10,000,000.00",
	}
	for in, want := range cases {
		if got := FormatMinor(in); got != want {
			t.Errorf("FormatMinor(%d) = %q, want %q", in, got, want)
		}
	}
}
