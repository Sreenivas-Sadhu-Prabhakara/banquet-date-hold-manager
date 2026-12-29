package holds

// Every default this tool ships lives here. None of them is a statutory figure:
// a banquet date hold is a private commercial arrangement, not a regulated one,
// so there is no rate, form or deadline to cite. These are working conventions
// a venue overrides in its own settings, and the arithmetic always follows the
// venue's own figure once it is set.

const (
	// DefaultHoldDays is how long a tentative hold stands before it expires and
	// the date is offered to the next enquirer, unless a deposit confirms it
	// first. Seven days is a common "we'll hold it for a week" courtesy; a
	// venue sets its own.
	DefaultHoldDays = 7

	// MaxHoldDays caps a hold so a mistyped figure cannot park a date out of
	// reach for years. Two years is already far longer than any venue holds a
	// date without a deposit.
	MaxHoldDays = 730

	// MaxTextLen caps every free-text field (enquirer name, contact, note) so a
	// pasted document cannot bloat the data file.
	MaxTextLen = 500

	// MaxSpaces and MaxSlots cap the venue's configured lists. A banquet venue
	// has a handful of halls and a few time slots, not thousands.
	MaxSpaces = 200
	MaxSlots  = 50

	// MaxEntries caps the ledger so a runaway import or loop cannot fill the
	// disk. A busy venue records a few thousand events a year.
	MaxEntries = 100_000
)

// Currencies this tool labels amounts with. The code is a label only: both have
// two minor digits and the arithmetic is identical.
var Currencies = map[string]string{
	"INR": "\u20b9", // ₹
	"PHP": "\u20b1", // ₱
}

// DefaultSlots is the starting slot list for a new venue: a single whole-day
// slot. A venue that lets a morning and an evening function on the same date
// replaces this under settings.
var DefaultSlots = []string{"Whole day"}
