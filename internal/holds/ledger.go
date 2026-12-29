package holds

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// A Banquet Date-Hold Manager keeps an append-only ledger of what happened to a
// date: a tentative hold was placed, a deposit came in, a hold was released, a
// booking was cancelled. Nothing in the ledger is ever edited or deleted — a
// mistake is corrected by a new entry that supersedes the old one and says so.
// Every status the tool shows, and every rupee it says is held, is DERIVED by
// replaying the ledger; nothing is a stored running total that could drift out
// of step with the entries behind it.
//
// This matters because the ledger decides whether a date is free. A date shown
// free that is not is a double booking; a date shown taken that is actually
// free is lost business. Both come from reading the log wrongly, so the reading
// is the part that is tested hardest.

// Entry is one event in the ledger. The same struct carries every event type;
// which fields matter depends on Type. RecordedAt is the wall-clock moment the
// venue entered it (set by the server); every other date is a day the venue
// asserts — the function date, the day a hold lapses, the day a deposit was
// received — and the two are kept deliberately separate.
type Entry struct {
	Seq        int    `json:"seq"`
	Type       string `json:"type"` // hold | deposit | release | cancel
	RecordedAt string `json:"recordedAt"`

	// hold fields
	Space           string `json:"space,omitempty"`
	Slot            string `json:"slot,omitempty"`
	EventDate       Date   `json:"eventDate"`
	Enquirer        string `json:"enquirer,omitempty"`
	Contact         string `json:"contact,omitempty"`
	HoldUntil       Date   `json:"holdUntil"`
	RequiredDeposit Money  `json:"requiredDeposit,omitempty"`
	Supersedes      int    `json:"supersedes,omitempty"` // a correction points at the booking it replaces

	// deposit / release / cancel fields
	Booking int    `json:"booking,omitempty"` // the Seq of the hold this refers to
	Amount  Money  `json:"amount,omitempty"`  // a deposit received, or a refund on cancel
	On      Date   `json:"on"`                // the day a deposit was received
	Note    string `json:"note,omitempty"`

	// tamper-evident chain
	PrevHash string `json:"prevHash"`
	Hash     string `json:"hash"`
}

// Entry types.
const (
	TypeHold    = "hold"
	TypeDeposit = "deposit"
	TypeRelease = "release"
	TypeCancel  = "cancel"
)

// chainVersion tags the canonical form the hash is taken over. If a later
// build adds a field to Entry it uses a new tag and keeps old entries hashing
// under this one, so adding a field never makes an existing ledger read as
// tampered.
const chainVersion = "banquet-hold-v1"

const (
	fieldSep = "\x1f" // unit separator, between fields of one entry
	linkSep  = "\x1e" // record separator, between prevHash and this entry
)

// canonical renders the entry to the exact bytes the hash is taken over: a
// fixed field order, the version tag first, money as integer minor units and
// dates as ISO. It never depends on JSON key ordering.
func canonical(e Entry) string {
	return strings.Join([]string{
		chainVersion,
		strconv.Itoa(e.Seq),
		e.Type,
		e.RecordedAt,
		e.Space,
		e.Slot,
		e.EventDate.String(),
		e.Enquirer,
		e.Contact,
		e.HoldUntil.String(),
		strconv.FormatInt(int64(e.RequiredDeposit), 10),
		strconv.Itoa(e.Supersedes),
		strconv.Itoa(e.Booking),
		strconv.FormatInt(int64(e.Amount), 10),
		e.On.String(),
		e.Note,
	}, fieldSep)
}

// hashEntry is sha256 over the previous entry's hash and this entry's canonical
// form, so each entry commits to the whole chain before it.
func hashEntry(prevHash string, e Entry) string {
	sum := sha256.Sum256([]byte(prevHash + linkSep + canonical(e)))
	return hex.EncodeToString(sum[:])
}

// Register is the whole ledger plus the venue's own settings.
type Register struct {
	Venue   Venue   `json:"venue"`
	Entries []Entry `json:"entries"`
}

// Venue holds the settings a venue configures once. The spaces and slots are
// the lists a new hold is chosen from, so a date is never typed two ways.
type Venue struct {
	Name                   string   `json:"name"`
	Currency               string   `json:"currency"` // INR | PHP
	Spaces                 []string `json:"spaces"`
	Slots                  []string `json:"slots"`
	DefaultHoldDays        int      `json:"defaultHoldDays"`
	DefaultRequiredDeposit Money    `json:"defaultRequiredDeposit"`
}

// New returns an empty register with sensible venue defaults.
func New() *Register {
	return &Register{
		Venue: Venue{
			Currency:        "INR",
			Spaces:          []string{},
			Slots:           append([]string{}, DefaultSlots...),
			DefaultHoldDays: DefaultHoldDays,
		},
		Entries: []Entry{},
	}
}

// Normalise fills nil slices and clamps obviously bad settings so the rest of
// the code can assume a well-formed register. It never invents a space or slot.
func (r *Register) Normalise() {
	if r.Entries == nil {
		r.Entries = []Entry{}
	}
	if r.Venue.Spaces == nil {
		r.Venue.Spaces = []string{}
	}
	if len(r.Venue.Slots) == 0 {
		r.Venue.Slots = append([]string{}, DefaultSlots...)
	}
	if _, ok := Currencies[r.Venue.Currency]; !ok {
		r.Venue.Currency = "INR"
	}
	if r.Venue.DefaultHoldDays <= 0 || r.Venue.DefaultHoldDays > MaxHoldDays {
		r.Venue.DefaultHoldDays = DefaultHoldDays
	}
	if r.Venue.DefaultRequiredDeposit < 0 {
		r.Venue.DefaultRequiredDeposit = 0
	}
}

// ---------- normalising a space + slot + date into one key ----------

// slotKey folds case, spaces and punctuation out of a space-and-slot-and-date so
// that "Grand Hall" and "grand  hall." land on the same slot. Two enquiries for
// the same date typed slightly differently must never read as two free slots.
func slotKey(space, slot string, date Date) string {
	return fold(space) + "|" + fold(slot) + "|" + date.String()
}

func fold(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// ---------- derived state ----------

// BookingState is what a booking amounts to on the day being asked about.
type BookingState string

const (
	StateHeld       BookingState = "held"       // tentative, still within its hold period
	StateConfirmed  BookingState = "confirmed"  // deposit received meets the required amount
	StateExpired    BookingState = "expired"    // tentative hold ran out with no deposit
	StateReleased   BookingState = "released"   // the venue let the hold go
	StateCancelled  BookingState = "cancelled"  // a confirmed booking was cancelled
	StateSuperseded BookingState = "superseded" // corrected by a later entry
)

// Payment is one deposit or refund line, kept for the booking's money trail.
type Payment struct {
	Amount Money  `json:"amount"`
	On     Date   `json:"on"`
	Seq    int    `json:"seq"`
	Note   string `json:"note,omitempty"`
}

// Booking is the replayed view of one date hold: the hold entry plus everything
// recorded against it, with the state and money totals derived, never stored.
type Booking struct {
	ID              int          `json:"id"`
	Space           string       `json:"space"`
	Slot            string       `json:"slot"`
	EventDate       Date         `json:"eventDate"`
	Enquirer        string       `json:"enquirer"`
	Contact         string       `json:"contact"`
	HoldUntil       Date         `json:"holdUntil"`
	RequiredDeposit Money        `json:"requiredDeposit"`
	Note            string       `json:"note"`
	RecordedAt      string       `json:"recordedAt"`
	Supersedes      int          `json:"supersedes,omitempty"`
	SupersededBy    int          `json:"supersededBy,omitempty"`
	Deposits        []Payment    `json:"deposits"`
	Refunds         []Payment    `json:"refunds"`
	NetDeposit      Money        `json:"netDeposit"`
	State           BookingState `json:"state"`
	DaysLeft        int          `json:"daysLeft"` // holdUntil minus the day asked about; negative once past
}

// bookings replays the ledger into one Booking per hold entry, with every
// deposit, release and cancellation attached. State is NOT set here — it
// depends on the day being asked about and is computed by stateAt.
func (r *Register) bookings() map[int]*Booking {
	out := make(map[int]*Booking, len(r.Entries))
	// First pass: create a booking for every hold.
	for _, e := range r.Entries {
		if e.Type != TypeHold {
			continue
		}
		out[e.Seq] = &Booking{
			ID:              e.Seq,
			Space:           e.Space,
			Slot:            e.Slot,
			EventDate:       e.EventDate,
			Enquirer:        e.Enquirer,
			Contact:         e.Contact,
			HoldUntil:       e.HoldUntil,
			RequiredDeposit: e.RequiredDeposit,
			Note:            e.Note,
			RecordedAt:      e.RecordedAt,
			Supersedes:      e.Supersedes,
			Deposits:        []Payment{},
			Refunds:         []Payment{},
		}
	}
	// Second pass: attach everything else. Order of these entries does not
	// change the result — deposits are summed and the terminal events are
	// independent of when they were recorded.
	for _, e := range r.Entries {
		switch e.Type {
		case TypeHold:
			if e.Supersedes != 0 {
				if old := out[e.Supersedes]; old != nil {
					old.SupersededBy = e.Seq
				}
			}
		case TypeDeposit:
			if b := out[e.Booking]; b != nil {
				b.Deposits = append(b.Deposits, Payment{Amount: e.Amount, On: e.On, Seq: e.Seq, Note: e.Note})
			}
		case TypeRelease:
			if b := out[e.Booking]; b != nil {
				b.State = StateReleased // provisional marker; stateAt respects it
			}
		case TypeCancel:
			if b := out[e.Booking]; b != nil {
				b.State = StateCancelled
				if e.Amount > 0 {
					b.Refunds = append(b.Refunds, Payment{Amount: e.Amount, On: e.On, Seq: e.Seq, Note: e.Note})
				}
			}
		}
	}
	// Totals.
	for _, b := range out {
		var dep, ref Money
		for _, p := range b.Deposits {
			dep += p.Amount
		}
		for _, p := range b.Refunds {
			ref += p.Amount
		}
		b.NetDeposit = dep - ref
		sort.Slice(b.Deposits, func(i, j int) bool { return b.Deposits[i].Seq < b.Deposits[j].Seq })
		sort.Slice(b.Refunds, func(i, j int) bool { return b.Refunds[i].Seq < b.Refunds[j].Seq })
	}
	return out
}

// stateAt resolves a booking's state on a given day. The order of precedence is
// what keeps the answer honest: a correction, a cancellation or a release is a
// decision the venue made and holds whatever the clock says; only a live
// tentative hold turns on the date, and it stays held through the whole of its
// hold-until day, expiring the day after.
func stateAt(b *Booking, asOf Date) {
	switch {
	case b.SupersededBy != 0:
		b.State = StateSuperseded
	case b.State == StateCancelled || b.State == StateReleased:
		// already set in the replay; leave it
	case len(b.Deposits) > 0 && b.NetDeposit >= b.RequiredDeposit:
		b.State = StateConfirmed
	case !b.HoldUntil.Zero() && asOf.After(b.HoldUntil):
		b.State = StateExpired
	default:
		b.State = StateHeld
	}
	b.DaysLeft = DaysBetween(asOf, b.HoldUntil)
}

// occupies reports whether a booking actively holds its slot on the day asked
// about — a confirmed booking or a live tentative hold. Expired, released,
// cancelled and superseded bookings do not.
func (b *Booking) occupies() bool {
	return b.State == StateConfirmed || b.State == StateHeld
}

// BookingsAsOf returns every booking with its state resolved for the given day,
// newest hold first.
func (r *Register) BookingsAsOf(asOf Date) []Booking {
	m := r.bookings()
	out := make([]Booking, 0, len(m))
	for _, b := range m {
		stateAt(b, asOf)
		out = append(out, *b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out
}

// FindBooking returns the replayed, state-resolved booking for one id.
func (r *Register) FindBooking(id int, asOf Date) (Booking, bool) {
	m := r.bookings()
	b, ok := m[id]
	if !ok {
		return Booking{}, false
	}
	stateAt(b, asOf)
	return *b, true
}

// activeOnSlot returns the booking currently occupying a slot on a date, if any,
// ignoring one booking id (used so a correction does not clash with the very
// booking it is replacing).
func (r *Register) activeOnSlot(space, slot string, date, asOf Date, ignore int) (Booking, bool) {
	key := slotKey(space, slot, date)
	m := r.bookings()
	for id, b := range m {
		if id == ignore {
			continue
		}
		if slotKey(b.Space, b.Slot, b.EventDate) != key {
			continue
		}
		stateAt(b, asOf)
		if b.occupies() {
			return *b, true
		}
	}
	return Booking{}, false
}

// ---------- availability (the public view: no enquirer identity) ----------

// SlotStatus is the public availability of one slot on one date. It carries no
// enquirer name, contact or deposit — only whether the date can be asked for.
type SlotStatus struct {
	Space  string       `json:"space"`
	Slot   string       `json:"slot"`
	Date   Date         `json:"date"`
	Status string       `json:"status"` // available | held | booked
	state  BookingState // internal, for the staff board to read identity separately
}

// DayAvailability groups the slots of one date for one space.
type DayAvailability struct {
	Date  Date         `json:"date"`
	Slots []SlotStatus `json:"slots"`
}

// Availability returns, for one space across an inclusive date range, the
// public status of every slot — available, held or booked — with no personal
// data of any kind. This is what an enquirer may see.
func (r *Register) Availability(space string, from, to, asOf Date) []DayAvailability {
	if from.Zero() || to.Zero() || to.Before(from) {
		return []DayAvailability{}
	}
	m := r.bookings()
	for _, b := range m {
		stateAt(b, asOf)
	}
	out := []DayAvailability{}
	for d := from; !d.After(to); d = AddDays(d, 1) {
		day := DayAvailability{Date: d, Slots: []SlotStatus{}}
		for _, slot := range r.Venue.Slots {
			st := SlotStatus{Space: space, Slot: slot, Date: d, Status: "available"}
			key := slotKey(space, slot, d)
			for _, b := range m {
				if slotKey(b.Space, b.Slot, b.EventDate) != key {
					continue
				}
				if b.State == StateConfirmed {
					st.Status = "booked"
					st.state = StateConfirmed
					break // confirmed is the strongest; stop looking
				}
				if b.State == StateHeld {
					st.Status = "held"
					st.state = StateHeld
				}
			}
			day.Slots = append(day.Slots, st)
		}
		out = append(out, day)
	}
	return out
}

// ---------- appending events (the only way the ledger changes) ----------

// append seals an entry into the chain: it stamps the sequence number and the
// hash, links it to the previous entry, and adds it. Nothing else may add to
// Entries.
func (r *Register) append(e Entry) Entry {
	e.Seq = len(r.Entries) + 1
	prev := ""
	if n := len(r.Entries); n > 0 {
		prev = r.Entries[n-1].Hash
	}
	e.PrevHash = prev
	e.Hash = hashEntry(prev, e)
	r.Entries = append(r.Entries, e)
	return e
}

// knownSpace / knownSlot check a chosen value against the venue's configured
// lists by the same folded match used for clashes, so a hold can never be filed
// against a space or slot the venue did not set up (and an empty <option> label
// can never slip through as a value).
func (r *Register) knownSpace(space string) (string, bool) {
	f := fold(space)
	if f == "" {
		return "", false
	}
	for _, s := range r.Venue.Spaces {
		if fold(s) == f {
			return s, true
		}
	}
	return "", false
}

func (r *Register) knownSlot(slot string) (string, bool) {
	f := fold(slot)
	if f == "" {
		return "", false
	}
	for _, s := range r.Venue.Slots {
		if fold(s) == f {
			return s, true
		}
	}
	return "", false
}

// HoldRequest is a new tentative hold (or a correction of one).
type HoldRequest struct {
	Space           string `json:"space"`
	Slot            string `json:"slot"`
	EventDate       Date   `json:"eventDate"`
	Enquirer        string `json:"enquirer"`
	Contact         string `json:"contact"`
	HoldUntil       Date   `json:"holdUntil"`
	RequiredDeposit Money  `json:"requiredDeposit"`
	Note            string `json:"note"`
	Supersedes      int    `json:"supersedes"`
}

// PlaceHold validates a hold against the venue's settings and the live state of
// the date, then appends it. recordedAt is the server's wall-clock stamp; today
// is the venue's local day, used for the clash check and for the default
// hold-until. A clash — any live hold or confirmed booking already on the slot —
// is refused loudly, because the whole point of the tool is that it does not
// hand the same slot to two parties.
func (r *Register) PlaceHold(req HoldRequest, today Date, recordedAt string) (Booking, error) {
	if len(r.Entries) >= MaxEntries {
		return Booking{}, fmt.Errorf("the ledger is full (%d entries)", MaxEntries)
	}
	space, ok := r.knownSpace(req.Space)
	if !ok {
		return Booking{}, fmt.Errorf("%q is not one of the venue's spaces; add it under settings first", req.Space)
	}
	slot, ok := r.knownSlot(req.Slot)
	if !ok {
		return Booking{}, fmt.Errorf("%q is not one of the venue's slots; add it under settings first", req.Slot)
	}
	if req.EventDate.Zero() {
		return Booking{}, fmt.Errorf("a hold needs the date of the function")
	}
	enquirer := clip(req.Enquirer)
	if enquirer == "" {
		return Booking{}, fmt.Errorf("a hold needs the enquirer's name, so you know whose hold it is")
	}
	holdUntil := req.HoldUntil
	if holdUntil.Zero() {
		holdUntil = AddDays(today, r.Venue.DefaultHoldDays)
	}
	if DaysBetween(today, holdUntil) > MaxHoldDays {
		return Booking{}, fmt.Errorf("a hold cannot run more than %d days ahead", MaxHoldDays)
	}
	if req.RequiredDeposit < 0 || req.RequiredDeposit > MaxMinor {
		return Booking{}, fmt.Errorf("the required deposit is out of range")
	}

	// A correction supersedes a tentative hold with no money on it. Anything
	// with a deposit, or already confirmed/released/cancelled, is refused so a
	// money trail is never quietly detached from its booking.
	if req.Supersedes != 0 {
		old, found := r.FindBooking(req.Supersedes, today)
		if !found {
			return Booking{}, fmt.Errorf("there is no booking #%d to correct", req.Supersedes)
		}
		if len(old.Deposits) > 0 || len(old.Refunds) > 0 {
			return Booking{}, fmt.Errorf("booking #%d has a deposit recorded; cancel it (recording any refund) and place a fresh hold instead of correcting it", req.Supersedes)
		}
		if old.State == StateConfirmed || old.State == StateReleased || old.State == StateCancelled || old.State == StateSuperseded {
			return Booking{}, fmt.Errorf("booking #%d is %s and cannot be corrected", req.Supersedes, old.State)
		}
	}

	if clash, busy := r.activeOnSlot(space, slot, req.EventDate, today, req.Supersedes); busy {
		return Booking{}, fmt.Errorf("%s on %s for %q is already %s by %s (booking #%d) — release or cancel it first",
			slot, req.EventDate, space, clash.State, nameOrSomeone(clash.Enquirer), clash.ID)
	}

	e := r.append(Entry{
		Type:            TypeHold,
		RecordedAt:      recordedAt,
		Space:           space,
		Slot:            slot,
		EventDate:       req.EventDate,
		Enquirer:        enquirer,
		Contact:         clip(req.Contact),
		HoldUntil:       holdUntil,
		RequiredDeposit: req.RequiredDeposit,
		Note:            clip(req.Note),
		Supersedes:      req.Supersedes,
	})
	b, _ := r.FindBooking(e.Seq, today)
	return b, nil
}

// RecordDeposit adds a deposit received against a booking. It refuses a deposit
// on a booking that is no longer live — expired, released, cancelled or
// superseded — because the date may have been given to someone else; the venue
// places a fresh hold in that case rather than silently reviving a dead one.
func (r *Register) RecordDeposit(bookingID int, amount Money, on Date, note string, today Date, recordedAt string) (Booking, error) {
	if amount <= 0 {
		return Booking{}, fmt.Errorf("a deposit must be more than nothing")
	}
	if amount > MaxMinor {
		return Booking{}, fmt.Errorf("that deposit is larger than this tool will hold")
	}
	b, found := r.FindBooking(bookingID, today)
	if !found {
		return Booking{}, fmt.Errorf("there is no booking #%d", bookingID)
	}
	if b.State == StateExpired {
		return Booking{}, fmt.Errorf("booking #%d expired on %s; place a fresh hold before taking a deposit", bookingID, b.HoldUntil)
	}
	if b.State == StateReleased || b.State == StateCancelled || b.State == StateSuperseded {
		return Booking{}, fmt.Errorf("booking #%d is %s; a deposit cannot be recorded against it", bookingID, b.State)
	}
	if on.Zero() {
		on = today
	}
	r.append(Entry{Type: TypeDeposit, RecordedAt: recordedAt, Booking: bookingID, Amount: amount, On: on, Note: clip(note)})
	out, _ := r.FindBooking(bookingID, today)
	return out, nil
}

// ReleaseHold lets a tentative hold go — the enquirer passed, or the venue needs
// the date back. A confirmed booking is cancelled, not released.
func (r *Register) ReleaseHold(bookingID int, note string, today Date, recordedAt string) (Booking, error) {
	b, found := r.FindBooking(bookingID, today)
	if !found {
		return Booking{}, fmt.Errorf("there is no booking #%d", bookingID)
	}
	if b.State == StateConfirmed {
		return Booking{}, fmt.Errorf("booking #%d has a deposit and is confirmed; cancel it instead of releasing it", bookingID)
	}
	if b.State == StateReleased || b.State == StateCancelled || b.State == StateSuperseded {
		return Booking{}, fmt.Errorf("booking #%d is already %s", bookingID, b.State)
	}
	r.append(Entry{Type: TypeRelease, RecordedAt: recordedAt, Booking: bookingID, Note: clip(note)})
	out, _ := r.FindBooking(bookingID, today)
	return out, nil
}

// CancelBooking cancels a booking and records any refund returned. The refund is
// a figure the venue types; the tool keeps it in the money trail but never
// returns any money itself.
func (r *Register) CancelBooking(bookingID int, refund Money, on Date, note string, today Date, recordedAt string) (Booking, error) {
	if refund < 0 || refund > MaxMinor {
		return Booking{}, fmt.Errorf("the refund is out of range")
	}
	b, found := r.FindBooking(bookingID, today)
	if !found {
		return Booking{}, fmt.Errorf("there is no booking #%d", bookingID)
	}
	if b.State == StateCancelled || b.State == StateSuperseded || b.State == StateReleased {
		return Booking{}, fmt.Errorf("booking #%d is already %s", bookingID, b.State)
	}
	if refund > b.NetDeposit {
		return Booking{}, fmt.Errorf("the refund (%s) is more than the %s held on booking #%d", FormatMinor(refund), FormatMinor(b.NetDeposit), bookingID)
	}
	if on.Zero() {
		on = today
	}
	r.append(Entry{Type: TypeCancel, RecordedAt: recordedAt, Booking: bookingID, Amount: refund, On: on, Note: clip(note)})
	out, _ := r.FindBooking(bookingID, today)
	return out, nil
}

// ---------- integrity ----------

// VerifyChain re-walks the hash chain from the start and returns the 1-based
// sequence number of the first entry whose stored hash does not match a fresh
// computation — proof that the ledger was changed outside this tool. ok is true
// when the whole chain holds.
func (r *Register) VerifyChain() (ok bool, firstBad int, detail string) {
	prev := ""
	for i, e := range r.Entries {
		if e.Seq != i+1 {
			return false, i + 1, fmt.Sprintf("entry %d is out of sequence (seq %d)", i+1, e.Seq)
		}
		if e.PrevHash != prev {
			return false, e.Seq, fmt.Sprintf("entry %d does not link to the one before it", e.Seq)
		}
		want := hashEntry(prev, e)
		if e.Hash != want {
			return false, e.Seq, fmt.Sprintf("entry %d was altered after it was recorded", e.Seq)
		}
		prev = e.Hash
	}
	return true, 0, "every entry matches its hash"
}

// ---------- small helpers ----------

func clip(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if len(s) > MaxTextLen {
		s = s[:MaxTextLen]
	}
	return s
}

func nameOrSomeone(s string) string {
	if strings.TrimSpace(s) == "" {
		return "another party"
	}
	return s
}
