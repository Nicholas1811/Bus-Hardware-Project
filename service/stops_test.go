package service

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
)

// fakeStops serves one body per 500-stop page, then empty pages.
func fakeStops(t *testing.T, handler http.HandlerFunc) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	t.Setenv("LOAD_STOP_URL", server.URL)
	t.Setenv("ACCOUNT_KEY", "test-key")
}

func useStops(t *testing.T) {
	t.Helper()
	stops = map[string]Stop{
		"01012": {BusStopCode: "01012"},
		"83139": {BusStopCode: "83139"},
	}
	CurrentStop = ""
}

func TestLoadStopsReadsEveryPage(t *testing.T) {
	fakeStops(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("$skip") {
		case "0":
			_, _ = w.Write([]byte(`{"value": [{"BusStopCode": "01012"}]}`))
		case "500":
			_, _ = w.Write([]byte(`{"value": [{"BusStopCode": "83139"}]}`))
		default:
			_, _ = w.Write([]byte(`{"value": []}`))
		}
	})
	stops = map[string]Stop{}

	if err := LoadStops(); err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"01012", "83139"} {
		if _, ok := GetStop(code); !ok {
			t.Errorf("stop %s was not loaded", code)
		}
	}
}

func TestLoadStopsFails(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{"first page is an error", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		}},
		{"later page is an error", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("$skip") != "0" {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = w.Write([]byte(`{"value": [{"BusStopCode": "01012"}]}`))
		}},
		{"malformed body", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("not json"))
		}},
		{"no stops at all", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"value": []}`))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stops = map[string]Stop{}
			fakeStops(t, tt.handler)
			if err := LoadStops(); err == nil {
				t.Error("LoadStops returned no error")
			}
		})
	}
}

func TestSearchStopsIsSortedAndLimited(t *testing.T) {
	stops = map[string]Stop{}
	for i := range maxResults + 5 {
		code := fmt.Sprintf("%05d", i)
		stops[code] = Stop{BusStopCode: code, RoadName: "Still Rd"}
	}

	got := SearchStops("still")

	if len(got) != maxResults {
		t.Fatalf("got %d stops, want %d", len(got), maxResults)
	}
	for i, s := range got {
		if want := fmt.Sprintf("%05d", i); s.BusStopCode != want {
			t.Errorf("stop %d = %s, want %s", i, s.BusStopCode, want)
		}
	}
}

func TestSelectionSurvivesRestart(t *testing.T) {
	useStops(t)
	t.Setenv("SELECTION_FILE", filepath.Join(t.TempDir(), "selection"))
	UpdateStop("01012")
	UpdateStop("83139")

	CurrentStop = "" // what a restart does
	LoadSelection()

	if got, ok := GetCurrentStop(); !ok || got.BusStopCode != "83139" {
		t.Errorf("stop after restart = %+v, want 83139", got)
	}
}

func TestSelectionStillWorksWhenFileCannotBeWritten(t *testing.T) {
	useStops(t)
	t.Setenv("SELECTION_FILE", filepath.Join(t.TempDir(), "missing-folder", "selection"))

	if _, ok := UpdateStop("01012"); !ok {
		t.Error("UpdateStop failed")
	}
	if got, ok := GetCurrentStop(); !ok || got.BusStopCode != "01012" {
		t.Errorf("current stop = %+v, want 01012", got)
	}
}

// Finds data races when run with -race.
func TestSelectionIsSafeForConcurrentUse(t *testing.T) {
	useStops(t)
	t.Setenv("SELECTION_FILE", filepath.Join(t.TempDir(), "selection"))
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() { UpdateStop("01012") })
		wg.Go(func() { GetCurrentStop() })
	}
	wg.Wait()
}
