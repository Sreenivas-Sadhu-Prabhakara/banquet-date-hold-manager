package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/banquet-date-hold-manager/internal/holds"
)

// maxBodyBytes caps every request body. The interface never sends anything large.
const maxBodyBytes = 1 << 20 // 1 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin and no
// outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/bookings", s.handleBookings)
	s.mux.HandleFunc("GET /api/booking", s.handleBooking)
	s.mux.HandleFunc("GET /api/availability", s.handleAvailability)
	s.mux.HandleFunc("GET /api/verify", s.handleVerify)
	s.mux.HandleFunc("GET /api/bookings.csv", s.handleExport)

	s.mux.HandleFunc("POST /api/hold", s.handleHold)
	s.mux.HandleFunc("POST /api/deposit", s.handleDeposit)
	s.mux.HandleFunc("POST /api/release", s.handleRelease)
	s.mux.HandleFunc("POST /api/cancel", s.handleCancel)
	s.mux.HandleFunc("PUT /api/settings", s.handleSettings)
}

// ---------- reads ----------

type stateResponse struct {
	Today          holds.Date        `json:"today"`
	DataFile       string            `json:"dataFile"`
	Venue          holds.Venue       `json:"venue"`
	CurrencySymbol string            `json:"currencySymbol"`
	Currencies     map[string]string `json:"currencies"`
	MaxHoldDays    int               `json:"maxHoldDays"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:       holds.Today(),
		DataFile:    s.store.Path(),
		Currencies:  holds.Currencies,
		MaxHoldDays: holds.MaxHoldDays,
	}
	s.store.Read(func(reg *holds.Register) {
		out.Venue = reg.Venue
		out.CurrencySymbol = holds.Currencies[reg.Venue.Currency]
	})
	writeJSON(w, http.StatusOK, out)
}

type bookingsResponse struct {
	AsOf     holds.Date      `json:"asOf"`
	Bookings []holds.Booking `json:"bookings"`
	Counts   holds.Counts    `json:"counts"`
}

func (s *Server) handleBookings(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := bookingsResponse{AsOf: asOf, Bookings: []holds.Booking{}}
	s.store.Read(func(reg *holds.Register) {
		out.Bookings = reg.BookingsAsOf(asOf)
	})
	out.Counts = holds.Summarise(out.Bookings)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleBooking(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("id")))
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a booking number", r.URL.Query().Get("id")))
		return
	}
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var b holds.Booking
	var found bool
	s.store.Read(func(reg *holds.Register) { b, found = reg.FindBooking(id, asOf) })
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("there is no booking #%d", id))
		return
	}
	writeJSON(w, http.StatusOK, b)
}

type availabilityResponse struct {
	Space string                  `json:"space"`
	AsOf  holds.Date              `json:"asOf"`
	From  holds.Date              `json:"from"`
	To    holds.Date              `json:"to"`
	Days  []holds.DayAvailability `json:"days"`
}

func (s *Server) handleAvailability(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	space := strings.TrimSpace(q.Get("space"))
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	from, err := holds.ParseDate(q.Get("from"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	to, err := holds.ParseDate(q.Get("to"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if from.Zero() {
		from = asOf
	}
	if to.Zero() {
		to = holds.AddDays(from, 30)
	}
	if holds.DaysBetween(from, to) > 400 {
		writeError(w, http.StatusBadRequest, fmt.Errorf("that date range is too long to show at once"))
		return
	}
	out := availabilityResponse{Space: space, AsOf: asOf, From: from, To: to, Days: []holds.DayAvailability{}}
	s.store.Read(func(reg *holds.Register) {
		out.Days = reg.Availability(space, from, to, asOf)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	var ok bool
	var firstBad int
	var detail string
	var entries int
	s.store.Read(func(reg *holds.Register) {
		ok, firstBad, detail = reg.VerifyChain()
		entries = len(reg.Entries)
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "firstBad": firstBad, "detail": detail, "entries": entries})
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="bookings.csv"`)
	s.store.Read(func(reg *holds.Register) {
		_ = holds.WriteBookingsCSV(w, reg, asOf)
	})
}

// ---------- writes ----------

type holdBody struct {
	Space           string     `json:"space"`
	Slot            string     `json:"slot"`
	EventDate       holds.Date `json:"eventDate"`
	Enquirer        string     `json:"enquirer"`
	Contact         string     `json:"contact"`
	HoldUntil       holds.Date `json:"holdUntil"`
	RequiredDeposit string     `json:"requiredDeposit"`
	Note            string     `json:"note"`
	Supersedes      int        `json:"supersedes"`
}

func (s *Server) handleHold(w http.ResponseWriter, r *http.Request) {
	var in holdBody
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	deposit, err := holds.ParseMoney(in.RequiredDeposit)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	req := holds.HoldRequest{
		Space:           in.Space,
		Slot:            in.Slot,
		EventDate:       in.EventDate,
		Enquirer:        in.Enquirer,
		Contact:         in.Contact,
		HoldUntil:       in.HoldUntil,
		RequiredDeposit: deposit,
		Note:            in.Note,
		Supersedes:      in.Supersedes,
	}
	var saved holds.Booking
	if err := s.store.Write(func(reg *holds.Register) error {
		var e error
		saved, e = reg.PlaceHold(req, holds.Today(), stampNow())
		return e
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type depositBody struct {
	Booking int        `json:"booking"`
	Amount  string     `json:"amount"`
	On      holds.Date `json:"on"`
	Note    string     `json:"note"`
}

func (s *Server) handleDeposit(w http.ResponseWriter, r *http.Request) {
	var in depositBody
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	amount, err := holds.ParseMoney(in.Amount)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved holds.Booking
	if err := s.store.Write(func(reg *holds.Register) error {
		var e error
		saved, e = reg.RecordDeposit(in.Booking, amount, in.On, in.Note, holds.Today(), stampNow())
		return e
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type releaseBody struct {
	Booking int    `json:"booking"`
	Note    string `json:"note"`
}

func (s *Server) handleRelease(w http.ResponseWriter, r *http.Request) {
	var in releaseBody
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved holds.Booking
	if err := s.store.Write(func(reg *holds.Register) error {
		var e error
		saved, e = reg.ReleaseHold(in.Booking, in.Note, holds.Today(), stampNow())
		return e
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type cancelBody struct {
	Booking int        `json:"booking"`
	Refund  string     `json:"refund"`
	On      holds.Date `json:"on"`
	Note    string     `json:"note"`
}

func (s *Server) handleCancel(w http.ResponseWriter, r *http.Request) {
	var in cancelBody
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	refund, err := holds.ParseMoney(in.Refund)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved holds.Booking
	if err := s.store.Write(func(reg *holds.Register) error {
		var e error
		saved, e = reg.CancelBooking(in.Booking, refund, in.On, in.Note, holds.Today(), stampNow())
		return e
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type settingsBody struct {
	Name                   string   `json:"name"`
	Currency               string   `json:"currency"`
	Spaces                 []string `json:"spaces"`
	Slots                  []string `json:"slots"`
	DefaultHoldDays        int      `json:"defaultHoldDays"`
	DefaultRequiredDeposit string   `json:"defaultRequiredDeposit"`
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsBody
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	deposit, err := holds.ParseMoney(in.DefaultRequiredDeposit)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *holds.Register) error {
		v := holds.Venue{
			Name:                   in.Name,
			Currency:               strings.ToUpper(strings.TrimSpace(in.Currency)),
			Spaces:                 in.Spaces,
			Slots:                  in.Slots,
			DefaultHoldDays:        in.DefaultHoldDays,
			DefaultRequiredDeposit: deposit,
		}
		v.Clean()
		if err := v.Validate(); err != nil {
			return err
		}
		reg.Venue = v
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// ---------- plumbing ----------

// stampNow is the wall-clock moment an entry is recorded, in UTC, kept separate
// from any date the venue types.
func stampNow() string { return time.Now().UTC().Format(time.RFC3339) }

// asOfParam reads the day being asked about. Absent means today, taken now.
func asOfParam(r *http.Request) (holds.Date, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("asOf"))
	if raw == "" {
		return holds.Today(), nil
	}
	parsed, err := holds.ParseDate(raw)
	if err != nil {
		return holds.Date{}, err
	}
	if parsed.Zero() {
		return holds.Today(), nil
	}
	return parsed, nil
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
