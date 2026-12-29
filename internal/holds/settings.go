package holds

import (
	"fmt"
	"strings"
)

// Validate checks a proposed venue setting block before it replaces the current
// one. It never silently drops a bad value — a mistyped hold period or an
// unknown currency is refused, not clamped to a guess.
func (v Venue) Validate() error {
	if _, ok := Currencies[v.Currency]; !ok {
		return fmt.Errorf("%q is not a currency this tool serves (use INR or PHP)", v.Currency)
	}
	if v.DefaultHoldDays <= 0 || v.DefaultHoldDays > MaxHoldDays {
		return fmt.Errorf("the default hold period must be between 1 and %d days", MaxHoldDays)
	}
	if v.DefaultRequiredDeposit < 0 || v.DefaultRequiredDeposit > MaxMinor {
		return fmt.Errorf("the default required deposit is out of range")
	}
	if len(v.Spaces) > MaxSpaces {
		return fmt.Errorf("that is more than %d spaces", MaxSpaces)
	}
	if len(v.Slots) == 0 {
		return fmt.Errorf("the venue needs at least one slot (for example \"Whole day\")")
	}
	if len(v.Slots) > MaxSlots {
		return fmt.Errorf("that is more than %d slots", MaxSlots)
	}
	if err := noFoldDuplicates(v.Spaces, "space"); err != nil {
		return err
	}
	if err := noFoldDuplicates(v.Slots, "slot"); err != nil {
		return err
	}
	return nil
}

// noFoldDuplicates refuses a list where two entries fold to the same key —
// "Hall A" and "hall-a" would otherwise be two choices that clash on the same
// slot, so the tool cannot tell them apart and must not accept both.
func noFoldDuplicates(items []string, what string) error {
	seen := map[string]string{}
	for _, it := range items {
		if strings.TrimSpace(it) == "" {
			return fmt.Errorf("a %s cannot be blank", what)
		}
		k := fold(it)
		if k == "" {
			return fmt.Errorf("a %s needs a letter or digit in its name", what)
		}
		if prev, ok := seen[k]; ok {
			return fmt.Errorf("%q and %q are the same %s to this tool; use one spelling", prev, it, what)
		}
		seen[k] = it
	}
	return nil
}

// Clean trims and clips every setting string. It does not reorder or dedupe —
// Validate reports duplicates rather than hiding them.
func (v *Venue) Clean() {
	v.Name = clip(v.Name)
	spaces := make([]string, 0, len(v.Spaces))
	for _, s := range v.Spaces {
		if c := clip(s); c != "" {
			spaces = append(spaces, c)
		}
	}
	v.Spaces = spaces
	slots := make([]string, 0, len(v.Slots))
	for _, s := range v.Slots {
		if c := clip(s); c != "" {
			slots = append(slots, c)
		}
	}
	v.Slots = slots
}

// Counts is a tally of bookings by state for a day, for the board header.
type Counts struct {
	Held      int `json:"held"`
	Confirmed int `json:"confirmed"`
	Expired   int `json:"expired"`
	Released  int `json:"released"`
	Cancelled int `json:"cancelled"`
}

// Summarise counts bookings by state. Superseded bookings are left out: they
// are corrected mistakes, not live records.
func Summarise(bs []Booking) Counts {
	var c Counts
	for _, b := range bs {
		switch b.State {
		case StateHeld:
			c.Held++
		case StateConfirmed:
			c.Confirmed++
		case StateExpired:
			c.Expired++
		case StateReleased:
			c.Released++
		case StateCancelled:
			c.Cancelled++
		}
	}
	return c
}
