package main

import (
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	ui, _ := fs.Sub(webFiles, "web")
	return httptest.NewServer(NewServer(store, ui))
}

func post(t *testing.T, srv *httptest.Server, path, body string) *http.Response {
	t.Helper()
	res, err := http.Post(srv.URL+path, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	return res
}

func TestHTTPDoubleBookingFlow(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()

	// Configure the venue.
	req, _ := http.NewRequest("PUT", srv.URL+"/api/settings", strings.NewReader(
		`{"name":"Rosewood","currency":"INR","spaces":["Grand Hall"],"slots":["Evening"],"defaultHoldDays":7,"defaultRequiredDeposit":"50,000.00"}`))
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("settings: err %v status %v", err, res.StatusCode)
	}

	// Place a hold.
	res = post(t, srv, "/api/hold",
		`{"space":"Grand Hall","slot":"Evening","eventDate":"2027-03-14","enquirer":"Asha","contact":"","holdUntil":"2027-02-01","requiredDeposit":"50,000.00","note":"","supersedes":0}`)
	if res.StatusCode != 200 {
		t.Fatalf("first hold status %d", res.StatusCode)
	}

	// A second hold on the same slot/date must be refused.
	res = post(t, srv, "/api/hold",
		`{"space":"Grand Hall","slot":"Evening","eventDate":"2027-03-14","enquirer":"Ben","contact":"","holdUntil":"2027-02-01","requiredDeposit":"50,000.00","note":"","supersedes":0}`)
	if res.StatusCode == 200 {
		t.Fatal("a second hold on an occupied slot was accepted over HTTP")
	}

	// A malformed deposit amount must be refused with a clear error, not coerced.
	res = post(t, srv, "/api/deposit", `{"booking":1,"amount":"1,5","on":"","note":""}`)
	if res.StatusCode == 200 {
		t.Fatal(`the amount "1,5" was accepted instead of refused`)
	}
}

func TestHTTPAvailabilityHasNoPII(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()
	req, _ := http.NewRequest("PUT", srv.URL+"/api/settings", strings.NewReader(
		`{"name":"R","currency":"INR","spaces":["Grand Hall"],"slots":["Evening"],"defaultHoldDays":7,"defaultRequiredDeposit":"0"}`))
	req.Header.Set("Content-Type", "application/json")
	http.DefaultClient.Do(req)
	hr := post(t, srv, "/api/hold",
		`{"space":"Grand Hall","slot":"Evening","eventDate":"2027-03-14","enquirer":"Asha Rao","contact":"+91 99000 11223","holdUntil":"2027-06-01","requiredDeposit":"50,000.00","note":"","supersedes":0}`)
	if hr.StatusCode != 200 {
		t.Fatalf("hold status %d", hr.StatusCode)
	}

	u := srv.URL + "/api/availability?" + url.Values{
		"space": {"Grand Hall"}, "from": {"2027-03-14"}, "to": {"2027-03-14"}, "asOf": {"2027-01-01"},
	}.Encode()
	res, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(res.Body)
	body := string(raw)
	for _, leak := range []string{"Asha", "Rao", "99000"} {
		if strings.Contains(body, leak) {
			t.Fatalf("availability endpoint leaked %q: %s", leak, body)
		}
	}
	if !strings.Contains(body, `"held"`) {
		t.Fatalf("expected the slot to read held: %s", body)
	}
}
