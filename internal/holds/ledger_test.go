package holds

import (
	"encoding/json"
	"strings"
	"testing"
)

// A venue set up the way the tests use it: two halls, two slots, ₹50,000
// standard deposit, a week-long hold.
func testVenue() *Register {
	r := New()
	r.Venue.Name = "Rosewood Banquets"
	r.Venue.Spaces = []string{"Grand Hall", "Lawn"}
	r.Venue.Slots = []string{"Morning", "Evening"}
	r.Venue.DefaultHoldDays = 7
	r.Venue.DefaultRequiredDeposit = 5000000 // ₹50,000.00
	return r
}

const stamp = "2027-01-01T10:00:00Z"

func mustHold(t *testing.T, r *Register, req HoldRequest, today Date) Booking {
	t.Helper()
	b, err := r.PlaceHold(req, today, stamp)
	if err != nil {
		t.Fatalf("PlaceHold(%+v): %v", req, err)
	}
	return b
}

// ---- way 1: a date shown available that is actually taken (double booking) ----

func TestDoubleBookingRefused(t *testing.T) {
	r := testVenue()
	today := MustParseDate("2027-01-01")
	date := MustParseDate("2027-03-14")
	mustHold(t, r, HoldRequest{Space: "Grand Hall", Slot: "Evening", EventDate: date, Enquirer: "Asha", RequiredDeposit: 5000000}, today)

	// A second hold on the same slot/date must be refused, not silently added.
	if _, err := r.PlaceHold(HoldRequest{Space: "Grand Hall", Slot: "Evening", EventDate: date, Enquirer: "Ben", RequiredDeposit: 5000000}, today, stamp); err == nil {
		t.Fatal("a second hold on an occupied slot was accepted")
	}

	// A different slot on the same date is fine.
	if _, err := r.PlaceHold(HoldRequest{Space: "Grand Hall", Slot: "Morning", EventDate: date, Enquirer: "Ben"}, today, stamp); err != nil {
		t.Fatalf("a different slot should be free: %v", err)
	}
}

func TestConfirmedSlotNeverAvailable(t *testing.T) {
	r := testVenue()
	today := MustParseDate("2027-01-01")
	date := MustParseDate("2027-03-14")
	b := mustHold(t, r, HoldRequest{Space: "Lawn", Slot: "Evening", EventDate: date, Enquirer: "Asha", RequiredDeposit: 5000000}, today)
	if _, err := r.RecordDeposit(b.ID, 5000000, today, "cash", today, stamp); err != nil {
		t.Fatalf("RecordDeposit: %v", err)
	}
	// Even a year later, a confirmed booking blocks the slot.
	far := MustParseDate("2028-06-01")
	av := r.Availability("Lawn", date, date, far)
	if got := av[0].Slots[1].Status; got != "booked" {
		t.Fatalf("confirmed slot read %q a year on, want booked", got)
	}
}

// ---- way 2: lost business — a stale hold still blocks after it should lapse ----

func TestExpiredHoldFreesSlot(t *testing.T) {
	r := testVenue()
	today := MustParseDate("2027-01-01")
	date := MustParseDate("2027-03-14")
	b := mustHold(t, r, HoldRequest{Space: "Grand Hall", Slot: "Evening", EventDate: date, Enquirer: "Asha", HoldUntil: MustParseDate("2027-01-10"), RequiredDeposit: 5000000}, today)

	after := MustParseDate("2027-01-11") // the day after the hold ran out
	got, _ := r.FindBooking(b.ID, after)
	if got.State != StateExpired {
		t.Fatalf("hold state the day after hold-until = %s, want expired", got.State)
	}
	// The slot is free again, and a new hold for someone else goes through.
	if _, err := r.PlaceHold(HoldRequest{Space: "Grand Hall", Slot: "Evening", EventDate: date, Enquirer: "Ben", RequiredDeposit: 5000000}, after, stamp); err != nil {
		t.Fatalf("an expired hold should free the slot: %v", err)
	}
	av := r.Availability("Grand Hall", date, date, after)
	if got := av[0].Slots[1].Status; got != "held" {
		t.Fatalf("after re-holding, slot = %q, want held (by Ben)", got)
	}
}

// ---- way 3: off-by-one on the expiry boundary, or stale "today" ----

func TestExpiryBoundary(t *testing.T) {
	r := testVenue()
	today := MustParseDate("2027-01-01")
	date := MustParseDate("2027-03-14")
	b := mustHold(t, r, HoldRequest{Space: "Lawn", Slot: "Morning", EventDate: date, Enquirer: "Asha", HoldUntil: MustParseDate("2027-01-10"), RequiredDeposit: 5000000}, today)

	// On the hold-until day itself the hold still stands: nought days left.
	on := MustParseDate("2027-01-10")
	gotOn, _ := r.FindBooking(b.ID, on)
	if gotOn.State != StateHeld || gotOn.DaysLeft != 0 {
		t.Fatalf("on hold-until day: state %s daysLeft %d, want held / 0", gotOn.State, gotOn.DaysLeft)
	}
	// The day after, it is expired.
	gotAfter, _ := r.FindBooking(b.ID, MustParseDate("2027-01-11"))
	if gotAfter.State != StateExpired {
		t.Fatalf("day after hold-until: state %s, want expired", gotAfter.State)
	}
}

func TestConfirmedNeverExpires(t *testing.T) {
	r := testVenue()
	today := MustParseDate("2027-01-01")
	date := MustParseDate("2027-03-14")
	b := mustHold(t, r, HoldRequest{Space: "Lawn", Slot: "Morning", EventDate: date, Enquirer: "Asha", HoldUntil: MustParseDate("2027-01-10"), RequiredDeposit: 5000000}, today)
	if _, err := r.RecordDeposit(b.ID, 5000000, today, "", today, stamp); err != nil {
		t.Fatalf("RecordDeposit: %v", err)
	}
	got, _ := r.FindBooking(b.ID, MustParseDate("2027-02-01")) // long past hold-until
	if got.State != StateConfirmed {
		t.Fatalf("confirmed booking past hold-until = %s, want confirmed", got.State)
	}
}

// ---- way 4: money — partial deposits, float/comma coercion, stored totals ----

func TestPartialDepositStaysTentative(t *testing.T) {
	r := testVenue()
	today := MustParseDate("2027-01-01")
	date := MustParseDate("2027-03-14")
	b := mustHold(t, r, HoldRequest{Space: "Grand Hall", Slot: "Evening", EventDate: date, Enquirer: "Asha", RequiredDeposit: 5000000}, today)

	got, err := r.RecordDeposit(b.ID, 2000000, today, "part", today, stamp) // ₹20,000 of ₹50,000
	if err != nil {
		t.Fatalf("RecordDeposit: %v", err)
	}
	if got.State != StateHeld {
		t.Fatalf("part-paid booking = %s, want still held", got.State)
	}
	if got.NetDeposit != 2000000 {
		t.Fatalf("net deposit = %d, want 2000000", got.NetDeposit)
	}
	// The balance completes it.
	got, err = r.RecordDeposit(b.ID, 3000000, today, "balance", today, stamp)
	if err != nil {
		t.Fatalf("RecordDeposit: %v", err)
	}
	if got.State != StateConfirmed || got.NetDeposit != 5000000 {
		t.Fatalf("after balance = %s net %d, want confirmed / 5000000", got.State, got.NetDeposit)
	}
}

func TestReplayOrderIndependence(t *testing.T) {
	// Two deposits on two bookings, recorded in opposite interleavings, must
	// give the same net totals — balances are replayed, never stored.
	build := func(swap bool) *Register {
		r := testVenue()
		today := MustParseDate("2027-01-01")
		b1 := mustHold(t, r, HoldRequest{Space: "Grand Hall", Slot: "Evening", EventDate: MustParseDate("2027-03-14"), Enquirer: "A", RequiredDeposit: 5000000}, today)
		b2 := mustHold(t, r, HoldRequest{Space: "Lawn", Slot: "Morning", EventDate: MustParseDate("2027-03-14"), Enquirer: "B", RequiredDeposit: 5000000}, today)
		if swap {
			r.RecordDeposit(b2.ID, 1000000, today, "", today, stamp)
			r.RecordDeposit(b1.ID, 2000000, today, "", today, stamp)
			r.RecordDeposit(b2.ID, 3000000, today, "", today, stamp)
		} else {
			r.RecordDeposit(b1.ID, 2000000, today, "", today, stamp)
			r.RecordDeposit(b2.ID, 1000000, today, "", today, stamp)
			r.RecordDeposit(b2.ID, 3000000, today, "", today, stamp)
		}
		return r
	}
	today := MustParseDate("2027-01-01")
	a := build(false)
	bk := build(true)
	ba1, _ := a.FindBooking(1, today)
	bb1, _ := bk.FindBooking(1, today)
	ba2, _ := a.FindBooking(2, today)
	bb2, _ := bk.FindBooking(2, today)
	if ba1.NetDeposit != bb1.NetDeposit || ba1.State != bb1.State {
		t.Errorf("booking 1 differs by record order: %d/%s vs %d/%s", ba1.NetDeposit, ba1.State, bb1.NetDeposit, bb1.State)
	}
	if ba2.NetDeposit != bb2.NetDeposit || ba2.State != bb2.State {
		t.Errorf("booking 2 differs by record order: %d/%s vs %d/%s", ba2.NetDeposit, ba2.State, bb2.NetDeposit, bb2.State)
	}
	if ba2.NetDeposit != 4000000 {
		t.Errorf("booking 2 net = %d, want 4000000", ba2.NetDeposit)
	}
}

func TestDepositOnDeadBookingRefused(t *testing.T) {
	r := testVenue()
	today := MustParseDate("2027-01-01")
	date := MustParseDate("2027-03-14")
	b := mustHold(t, r, HoldRequest{Space: "Grand Hall", Slot: "Evening", EventDate: date, Enquirer: "Asha", HoldUntil: MustParseDate("2027-01-10"), RequiredDeposit: 5000000}, today)
	after := MustParseDate("2027-01-20")
	if _, err := r.RecordDeposit(b.ID, 5000000, after, "late", after, stamp); err == nil {
		t.Fatal("a deposit on an expired hold should be refused, not silently confirm a freed date")
	}
}

// ---- way 5: one space/slot typed two ways → a missed clash ----

func TestFoldedClashDetected(t *testing.T) {
	r := testVenue()
	// Add a look-alike spelling to the space list so it is a valid choice.
	r.Venue.Spaces = append(r.Venue.Spaces, "grand  hall.")
	today := MustParseDate("2027-01-01")
	date := MustParseDate("2027-03-14")
	mustHold(t, r, HoldRequest{Space: "Grand Hall", Slot: "Evening", EventDate: date, Enquirer: "Asha", RequiredDeposit: 5000000}, today)
	// The differently-spelled space names the same hall: the clash must fire.
	if _, err := r.PlaceHold(HoldRequest{Space: "grand  hall.", Slot: "evening", EventDate: date, Enquirer: "Ben"}, today, stamp); err == nil {
		t.Fatal("a look-alike space/slot spelling bypassed the clash check")
	}
}

// ---- way 6: the public view leaks identity, or a failure reads as success ----

func TestPublicAvailabilityHasNoPII(t *testing.T) {
	r := testVenue()
	today := MustParseDate("2027-01-01")
	date := MustParseDate("2027-03-14")
	mustHold(t, r, HoldRequest{Space: "Grand Hall", Slot: "Evening", EventDate: date, Enquirer: "Asha Rao", Contact: "+91 99000 11223", RequiredDeposit: 5000000}, today)
	av := r.Availability("Grand Hall", date, date, today)
	blob, _ := json.Marshal(av)
	for _, leak := range []string{"Asha", "Rao", "99000", "11223"} {
		if strings.Contains(string(blob), leak) {
			t.Fatalf("public availability leaked %q: %s", leak, blob)
		}
	}
	if av[0].Slots[1].Status != "held" {
		t.Fatalf("held slot should read held in the public view, got %q", av[0].Slots[1].Status)
	}
}

// ---- traps 12, 4/24, 5/13, cancel/refund ----

func TestUnknownSpaceOrSlotRefused(t *testing.T) {
	r := testVenue()
	today := MustParseDate("2027-01-01")
	date := MustParseDate("2027-03-14")
	if _, err := r.PlaceHold(HoldRequest{Space: "Rooftop", Slot: "Evening", EventDate: date, Enquirer: "A"}, today, stamp); err == nil {
		t.Fatal("a hold on a space the venue never configured was accepted (trap 12)")
	}
	if _, err := r.PlaceHold(HoldRequest{Space: "Grand Hall", Slot: "", EventDate: date, Enquirer: "A"}, today, stamp); err == nil {
		t.Fatal("a hold with a blank slot was accepted (trap 12)")
	}
}

func TestCorrectionSupersedes(t *testing.T) {
	r := testVenue()
	today := MustParseDate("2027-01-01")
	wrong := mustHold(t, r, HoldRequest{Space: "Grand Hall", Slot: "Evening", EventDate: MustParseDate("2027-03-14"), Enquirer: "Asha", RequiredDeposit: 5000000}, today)
	// Correct the date to the 15th.
	fixed, err := r.PlaceHold(HoldRequest{Space: "Grand Hall", Slot: "Evening", EventDate: MustParseDate("2027-03-15"), Enquirer: "Asha", RequiredDeposit: 5000000, Supersedes: wrong.ID}, today, stamp)
	if err != nil {
		t.Fatalf("correction: %v", err)
	}
	old, _ := r.FindBooking(wrong.ID, today)
	if old.State != StateSuperseded || old.SupersededBy != fixed.ID {
		t.Fatalf("old booking = %s supersededBy %d, want superseded by %d", old.State, old.SupersededBy, fixed.ID)
	}
	// The old (wrong) date is free again; the new date is held.
	if r.Availability("Grand Hall", MustParseDate("2027-03-14"), MustParseDate("2027-03-14"), today)[0].Slots[1].Status != "available" {
		t.Fatal("the corrected-away date should be free")
	}
	if r.Availability("Grand Hall", MustParseDate("2027-03-15"), MustParseDate("2027-03-15"), today)[0].Slots[1].Status != "held" {
		t.Fatal("the corrected-to date should be held")
	}
}

func TestCorrectionRefusedWithMoney(t *testing.T) {
	r := testVenue()
	today := MustParseDate("2027-01-01")
	b := mustHold(t, r, HoldRequest{Space: "Grand Hall", Slot: "Evening", EventDate: MustParseDate("2027-03-14"), Enquirer: "Asha", RequiredDeposit: 5000000}, today)
	if _, err := r.RecordDeposit(b.ID, 1000000, today, "", today, stamp); err != nil {
		t.Fatalf("RecordDeposit: %v", err)
	}
	// Correcting a booking that already has money is refused — no silent leftovers.
	if _, err := r.PlaceHold(HoldRequest{Space: "Grand Hall", Slot: "Evening", EventDate: MustParseDate("2027-03-15"), Enquirer: "Asha", RequiredDeposit: 5000000, Supersedes: b.ID}, today, stamp); err == nil {
		t.Fatal("correcting a booking with a deposit should be refused (trap 24)")
	}
}

func TestCancelAndRefund(t *testing.T) {
	r := testVenue()
	today := MustParseDate("2027-01-01")
	date := MustParseDate("2027-03-14")
	b := mustHold(t, r, HoldRequest{Space: "Lawn", Slot: "Evening", EventDate: date, Enquirer: "Asha", RequiredDeposit: 5000000}, today)
	r.RecordDeposit(b.ID, 5000000, today, "", today, stamp)
	// A refund larger than what is held is refused.
	if _, err := r.CancelBooking(b.ID, 6000000, today, "", today, stamp); err == nil {
		t.Fatal("a refund above the held amount should be refused")
	}
	got, err := r.CancelBooking(b.ID, 3000000, today, "partial refund", today, stamp)
	if err != nil {
		t.Fatalf("CancelBooking: %v", err)
	}
	if got.State != StateCancelled || got.NetDeposit != 2000000 {
		t.Fatalf("after cancel = %s net %d, want cancelled / 2000000", got.State, got.NetDeposit)
	}
	// The slot is free again.
	if r.Availability("Lawn", date, date, today)[0].Slots[1].Status != "available" {
		t.Fatal("a cancelled booking should free its slot")
	}
}

func TestHashChainVerify(t *testing.T) {
	r := testVenue()
	today := MustParseDate("2027-01-01")
	b := mustHold(t, r, HoldRequest{Space: "Grand Hall", Slot: "Evening", EventDate: MustParseDate("2027-03-14"), Enquirer: "Asha", RequiredDeposit: 5000000}, today)
	r.RecordDeposit(b.ID, 5000000, today, "", today, stamp)

	if ok, bad, _ := r.VerifyChain(); !ok {
		t.Fatalf("a freshly built chain should verify, broke at %d", bad)
	}
	// Tamper with a field of entry 1 without touching its stored hash.
	r.Entries[0].Enquirer = "Someone Else"
	ok, bad, _ := r.VerifyChain()
	if ok || bad != 1 {
		t.Fatalf("tamper not caught: ok=%v firstBad=%d", ok, bad)
	}
}

func TestHashChainSurvivesJSONRoundTrip(t *testing.T) {
	r := testVenue()
	today := MustParseDate("2027-01-01")
	mustHold(t, r, HoldRequest{Space: "Grand Hall", Slot: "Evening", EventDate: MustParseDate("2027-03-14"), Enquirer: "Asha", RequiredDeposit: 5000000}, today)

	blob, _ := json.Marshal(r)
	var loaded Register
	if err := json.Unmarshal(blob, &loaded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if ok, bad, _ := loaded.VerifyChain(); !ok {
		t.Fatalf("chain should survive a save/load, broke at %d", bad)
	}
	// Now mutate the serialised bytes and confirm the reload fails to verify.
	tampered := strings.Replace(string(blob), `"Asha"`, `"Mallory"`, 1)
	var bad2 Register
	json.Unmarshal([]byte(tampered), &bad2)
	if ok, _, _ := bad2.VerifyChain(); ok {
		t.Fatal("a mutated ledger file verified as intact")
	}
}

func TestSettingsValidate(t *testing.T) {
	v := Venue{Currency: "USD", Slots: []string{"Whole day"}, DefaultHoldDays: 7}
	if err := v.Validate(); err == nil {
		t.Error("an unserved currency should be refused")
	}
	v = Venue{Currency: "INR", Slots: []string{"Whole day"}, DefaultHoldDays: 7, Spaces: []string{"Hall A", "hall-a"}}
	if err := v.Validate(); err == nil {
		t.Error("two spaces that fold alike should be refused")
	}
	v = Venue{Currency: "INR", Slots: []string{}, DefaultHoldDays: 7}
	if err := v.Validate(); err == nil {
		t.Error("a venue with no slots should be refused")
	}
}
