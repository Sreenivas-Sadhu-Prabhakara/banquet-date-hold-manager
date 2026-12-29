package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/banquet-date-hold-manager/internal/holds"
)

func tempData(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "data.json")
}

func TestStorePersistsAndReloads(t *testing.T) {
	path := tempData(t)
	s, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	if err := s.Write(func(reg *holds.Register) error {
		reg.Venue.Spaces = []string{"Grand Hall"}
		reg.Venue.Slots = []string{"Evening"}
		_, e := reg.PlaceHold(holds.HoldRequest{
			Space: "Grand Hall", Slot: "Evening",
			EventDate: holds.MustParseDate("2027-03-14"), Enquirer: "Asha",
			HoldUntil: holds.MustParseDate("2027-01-10"), RequiredDeposit: 5000000,
		}, holds.MustParseDate("2027-01-01"), "2027-01-01T10:00:00Z")
		return e
	}); err != nil {
		t.Fatalf("Write: %v", err)
	}

	// Reopen and confirm the hold is still there and the chain verifies.
	s2, err := OpenStore(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	s2.Read(func(reg *holds.Register) {
		if len(reg.Entries) != 1 {
			t.Fatalf("after reload, %d entries, want 1", len(reg.Entries))
		}
		if ok, _, _ := reg.VerifyChain(); !ok {
			t.Fatal("reloaded chain did not verify")
		}
	})
}

func TestStoreRefusesEmptyFile(t *testing.T) {
	path := tempData(t)
	if err := os.WriteFile(path, []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("an empty data file should be refused, not opened as a new ledger")
	}
}

func TestStoreRefusesTamperedFile(t *testing.T) {
	path := tempData(t)
	s, _ := OpenStore(path)
	s.Write(func(reg *holds.Register) error {
		reg.Venue.Spaces = []string{"Grand Hall"}
		reg.Venue.Slots = []string{"Evening"}
		_, e := reg.PlaceHold(holds.HoldRequest{
			Space: "Grand Hall", Slot: "Evening",
			EventDate: holds.MustParseDate("2027-03-14"), Enquirer: "Asha", RequiredDeposit: 5000000,
		}, holds.MustParseDate("2027-01-01"), "2027-01-01T10:00:00Z")
		return e
	})
	raw, _ := os.ReadFile(path)
	tampered := strings.Replace(string(raw), "Asha", "Mallory", 1)
	os.WriteFile(path, []byte(tampered), 0o600)
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a hand-edited (tampered) data file should be refused")
	}
}
