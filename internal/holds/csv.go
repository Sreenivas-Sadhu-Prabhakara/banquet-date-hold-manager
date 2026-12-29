package holds

import (
	"encoding/csv"
	"fmt"
	"io"
)

// FormatPlain renders minor units as a plain decimal with no grouping, e.g.
// 5000000 → "50000.00", so an exported figure drops into a spreadsheet as a
// number rather than as text with commas in it.
func FormatPlain(m Money) string {
	neg := m < 0
	if neg {
		m = -m
	}
	out := fmt.Sprintf("%d.%02d", int64(m)/100, int64(m)%100)
	if neg {
		out = "-" + out
	}
	return out
}

// WriteBookingsCSV writes every booking, state resolved for asOf, as one row.
// It is the venue's own backup of its register; the underlying JSON data file is
// the live store. Amounts are in the venue's currency, stated in the header.
func WriteBookingsCSV(w io.Writer, r *Register, asOf Date) error {
	cw := csv.NewWriter(w)
	cur := r.Venue.Currency
	if err := cw.Write([]string{
		"booking", "space", "slot", "event_date", "enquirer", "contact",
		"hold_until", "state", "days_left",
		"required_deposit_" + cur, "net_deposit_" + cur, "note",
	}); err != nil {
		return err
	}
	for _, b := range r.BookingsAsOf(asOf) {
		daysLeft := ""
		if b.State == StateHeld {
			daysLeft = fmt.Sprintf("%d", b.DaysLeft)
		}
		row := []string{
			fmt.Sprintf("%d", b.ID),
			b.Space, b.Slot, b.EventDate.String(), b.Enquirer, b.Contact,
			b.HoldUntil.String(), string(b.State), daysLeft,
			FormatPlain(b.RequiredDeposit), FormatPlain(b.NetDeposit), b.Note,
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
