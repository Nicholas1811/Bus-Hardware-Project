package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"bus-backend/service"
)

const arrivalsBody = `{
	"BusStopCode": "83139",
	"Services": [
		{"ServiceNo": "15", "NextBus": {"EstimatedArrival": "2026-01-01T12:00:00+08:00", "Load": "SDA"}}
	]
}`

const stopsBody = `{"value": [
	{"BusStopCode": "01012", "RoadName": "Victoria St", "Description": "Hotel Grand Pacific"},
	{"BusStopCode": "83139", "RoadName": "Still Rd", "Description": "Opp Blk 1"}
]}`

// fakeArrivals replaces the real arrivals API with a local server, so tests need
// no network or account key. It returns the stop codes the server received.
func fakeArrivals(t *testing.T, status int, body string) *[]string {
	t.Helper()
	var stops []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stops = append(stops, r.URL.Query().Get("BusStopCode"))
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	t.Setenv("BASE_URL", server.URL)
	t.Setenv("ACCOUNT_KEY", "test-key")
	return &stops
}

// loadTestStops fills the in-memory stops from a local server and clears the selection.
func loadTestStops(t *testing.T) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("$skip") != "0" {
			_, _ = w.Write([]byte(`{"value": []}`))
			return
		}
		_, _ = w.Write([]byte(stopsBody))
	}))
	defer server.Close()
	t.Setenv("LOAD_STOP_URL", server.URL)
	t.Setenv("ACCOUNT_KEY", "test-key")
	t.Setenv("SELECTION_FILE", "")
	if err := service.LoadStops(); err != nil {
		t.Fatalf("LoadStops: %v", err)
	}
	service.CurrentStop = ""
}

func send(method, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	routes().ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var got T
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("response is not valid JSON: %v (%q)", err, rec.Body.String())
	}
	return got
}

func TestHealth(t *testing.T) {
	if rec := send(http.MethodGet, "/health"); rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestArrivalsLooksUpStop(t *testing.T) {
	tests := []struct {
		name     string
		target   string
		wantStop string
	}{
		{"numeric stop", "/api/arrivals?Stop=01012", "01012"},
		{"empty stop uses default", "/api/arrivals?Stop=", "83139"},
		{"missing stop uses default", "/api/arrivals", "83139"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stops := fakeArrivals(t, http.StatusOK, arrivalsBody)

			rec := send(http.MethodGet, tt.target)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
			}
			if len(*stops) != 1 || (*stops)[0] != tt.wantStop {
				t.Errorf("stops requested upstream = %q, want [%q]", *stops, tt.wantStop)
			}
			got := decode[service.BusResponse](t, rec)
			if len(got.Services) != 1 || got.Services[0].ServiceNo != "15" ||
				got.Services[0].NextBus.EstimatedArrival != "2026-01-01T12:00:00+08:00" ||
				got.Services[0].NextBus.Load != "SDA" {
				t.Errorf("unexpected services: %+v", got.Services)
			}
		})
	}
}

func TestArrivalsRejectsNonNumericStop(t *testing.T) {
	for _, stop := range []string{"abc", "8313a", "!@#$%", "-83139", "83.13", "   ", "83 39"} {
		t.Run(stop, func(t *testing.T) {
			stops := fakeArrivals(t, http.StatusOK, arrivalsBody)

			rec := send(http.MethodGet, "/api/arrivals?Stop="+url.QueryEscape(stop))

			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
			}
			if len(*stops) != 0 {
				t.Errorf("invalid stop was sent upstream: %q", *stops)
			}
		})
	}
}

func TestArrivalsReturnsBadGatewayWhenUpstreamFails(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
	}{
		{"error with JSON body", http.StatusInternalServerError, `{"message": "failed"}`},
		{"error with non-JSON body", http.StatusInternalServerError, "failed"},
		{"success with malformed body", http.StatusOK, "not json"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fakeArrivals(t, tt.status, tt.body)

			rec := send(http.MethodGet, "/api/arrivals?Stop=83139")

			if rec.Code != http.StatusBadGateway {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusBadGateway)
			}
		})
	}
}

func TestQueryFindsStops(t *testing.T) {
	tests := []struct {
		name      string
		query     string
		wantCodes []string
	}{
		{"by description, ignoring case", "grand pacific", []string{"01012"}},
		{"by road name", "Still", []string{"83139"}},
		{"by code", "8313", []string{"83139"}},
		{"no match", "nowhere", []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			loadTestStops(t)

			rec := send(http.MethodGet, "/api/query?Query="+url.QueryEscape(tt.query))

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
			}
			codes := []string{}
			for _, s := range decode[[]service.Stop](t, rec) {
				codes = append(codes, s.BusStopCode)
			}
			if strings.Join(codes, ",") != strings.Join(tt.wantCodes, ",") {
				t.Errorf("codes = %q, want %q", codes, tt.wantCodes)
			}
		})
	}
}

func TestQueryWithEmptyStringReturnsNoStops(t *testing.T) {
	loadTestStops(t)
	if rec := send(http.MethodGet, "/api/query?Query="); rec.Body.Len() != 0 {
		t.Errorf("body = %q, want it empty", rec.Body.String())
	}
}

func TestSelectionIsReturnedAfterUpdate(t *testing.T) {
	loadTestStops(t)

	post := send(http.MethodPost, "/api/selection?BusCode=01012")
	if post.Code != http.StatusOK {
		t.Fatalf("POST status = %d, want %d", post.Code, http.StatusOK)
	}

	get := send(http.MethodGet, "/api/selection") // no BusCode needed
	if get.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want %d", get.Code, http.StatusOK)
	}
	if got := decode[service.Stop](t, get); got.BusStopCode != "01012" || got.Description != "Hotel Grand Pacific" {
		t.Errorf("unexpected stop: %+v", got)
	}
}

func TestSelectionRejectsInvalidCode(t *testing.T) {
	tests := []struct {
		name       string
		code       string
		wantStatus int
		wantBody   string
	}{
		{"empty", "", http.StatusBadRequest, "bus code is required\n"},
		{"whitespace", "   ", http.StatusBadRequest, "bus code is required\n"},
		{"not numeric", "abc", http.StatusNotFound, "bus code not found\n"},
		{"unknown", "99999", http.StatusNotFound, "bus code not found\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			loadTestStops(t)
			send(http.MethodPost, "/api/selection?BusCode=83139")

			rec := send(http.MethodPost, "/api/selection?BusCode="+url.QueryEscape(tt.code))

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			// The exact body shows the handler stopped after the first error.
			if rec.Body.String() != tt.wantBody {
				t.Errorf("body = %q, want %q", rec.Body.String(), tt.wantBody)
			}
			if stop, ok := service.GetCurrentStop(); !ok || stop.BusStopCode != "83139" {
				t.Errorf("selection changed to %+v", stop)
			}
		})
	}
}

func TestSelectionFailsWhenNothingIsSelected(t *testing.T) {
	loadTestStops(t)
	if rec := send(http.MethodGet, "/api/selection"); rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestWaitRepliesAtOnceWhenCodeDiffers(t *testing.T) {
	loadTestStops(t)
	send(http.MethodPost, "/api/selection?BusCode=83139")

	start := time.Now()
	rec := send(http.MethodGet, "/api/wait?code=")

	if got := decode[service.Stop](t, rec); got.BusStopCode != "83139" {
		t.Errorf("unexpected stop: %+v", got)
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("took %v, want an immediate reply", took)
	}
}

func TestWaitRepliesWhenSelectionChanges(t *testing.T) {
	loadTestStops(t)
	send(http.MethodPost, "/api/selection?BusCode=83139")

	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- send(http.MethodGet, "/api/wait?code=83139") }()

	select {
	case <-done:
		t.Fatal("replied before the selection changed")
	case <-time.After(300 * time.Millisecond):
	}
	send(http.MethodPost, "/api/selection?BusCode=01012")

	select {
	case rec := <-done:
		if got := decode[service.Stop](t, rec); got.BusStopCode != "01012" {
			t.Errorf("unexpected stop: %+v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no reply after the selection changed")
	}
}

func TestWaitFailsWhenNothingIsSelected(t *testing.T) {
	loadTestStops(t)
	if rec := send(http.MethodGet, "/api/wait?code="); rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestClockNeedsNoSelection(t *testing.T) {
	loadTestStops(t)
	rec := send(http.MethodGet, "/api/clock")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := decode[service.Clock](t, rec); got.Date == "" {
		t.Errorf("unexpected clock: %+v", got)
	}
}

// Docker and the deploy script can only notice a failed start if the exit code says so.
func TestMainExitsWithErrorWhenStopsCannotLoad(t *testing.T) {
	if os.Getenv("RUN_MAIN") == "1" {
		main()
		return
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestMainExitsWithErrorWhenStopsCannotLoad$", "-test.timeout=5s")
	cmd.Dir = t.TempDir() // keeps the real .env from being loaded
	cmd.Env = append(os.Environ(), "RUN_MAIN=1", "LOAD_STOP_URL="+server.URL, "ACCOUNT_KEY=test-key")
	out, err := cmd.CombinedOutput()

	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 {
		t.Errorf("exit error = %v, want exit code 1\n%s", err, out)
	}
}
