package holds

import "testing"

func TestParseDate(t *testing.T) {
	if d, err := ParseDate("2027-02-14"); err != nil || d.String() != "2027-02-14" {
		t.Errorf("valid date: got %v err %v", d, err)
	}
	if d, err := ParseDate(""); err != nil || !d.Zero() {
		t.Errorf("empty date should be the zero date: got %v err %v", d, err)
	}
	for _, bad := range []string{"2027-02-30", "2027-13-01", "14-02-2027", "not a date"} {
		if _, err := ParseDate(bad); err == nil {
			t.Errorf("ParseDate(%q) should have failed", bad)
		}
	}
}

func TestDateArithmetic(t *testing.T) {
	d := MustParseDate("2027-01-10")
	if got := AddDays(d, 7); got.String() != "2027-01-17" {
		t.Errorf("AddDays = %s", got)
	}
	if got := AddDays(MustParseDate("2027-02-28"), 1); got.String() != "2027-03-01" {
		t.Errorf("AddDays across month = %s", got)
	}
	// Leap year: 2028 is a leap year.
	if got := AddDays(MustParseDate("2028-02-28"), 1); got.String() != "2028-02-29" {
		t.Errorf("leap day = %s", got)
	}
	if got := DaysBetween(MustParseDate("2027-01-10"), MustParseDate("2027-01-17")); got != 7 {
		t.Errorf("DaysBetween = %d", got)
	}
	if got := DaysBetween(MustParseDate("2027-01-17"), MustParseDate("2027-01-10")); got != -7 {
		t.Errorf("DaysBetween negative = %d", got)
	}
}

func TestTodayNotZero(t *testing.T) {
	if Today().Zero() {
		t.Fatal("Today() returned the zero date")
	}
}
