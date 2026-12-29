package service

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func at(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestClockShowsDateAndNextHoliday(t *testing.T) {
	tests := []struct {
		name string
		now  string
		want Clock
	}{
		{"days before", "2026-12-29T22:15:30+08:00", Clock{Seconds: 80130, Date: "TUE 29 DEC", Holiday: "NEW YEAR", HolidayDays: 3}},
		{"UTC input is converted", "2026-12-31T16:00:00Z", Clock{Date: "FRI 1 JAN", RestDay: true, Holiday: "NEW YEAR"}},
		{"last second of a holiday", "2027-01-01T23:59:59+08:00", Clock{Seconds: 86399, Date: "FRI 1 JAN", RestDay: true, Holiday: "NEW YEAR"}},
		{"day after moves on", "2027-01-02T00:00:00+08:00", Clock{Date: "SAT 2 JAN", RestDay: true, Holiday: "CHINESE NY", HolidayDays: 35}},
		{"Monday off", "2027-02-08T00:00:00+08:00", Clock{Date: "MON 8 FEB", RestDay: true, Holiday: "CHINESE NY"}},
		{"list has run out", "2027-12-27T00:00:00+08:00", Clock{Date: "MON 27 DEC"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			readings = nil
			if got := ClockAt(at(t, tt.now)); got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestHolidaysAreSortedAndFitThePanel(t *testing.T) {
	last := ""
	for _, h := range holidays {
		if _, err := time.Parse(time.DateOnly, h.date); err != nil || h.date <= last || len(h.name) > 12 {
			t.Errorf("bad holiday %+v after %q (%v)", h, last, err)
		}
		last = h.date
	}
}

func TestTemperatureComesFromNearestStation(t *testing.T) {
	useStops(t)
	stops["01012"] = Stop{BusStopCode: "01012", Latitude: 1.29, Longitude: 103.85}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data": {
			"stations": [
				{"id": "FAR", "location": {"latitude": 1.44, "longitude": 103.78}},
				{"id": "NEAR", "location": {"latitude": 1.31, "longitude": 103.84}},
				{"id": "SILENT", "location": {"latitude": 1.29, "longitude": 103.85}}],
			"readings": [{"timestamp": "2026-12-29T22:00:00+08:00", "data": [
				{"stationId": "FAR", "value": 25.1}, {"stationId": "NEAR", "value": 27.6}]}]}}`))
	}))
	defer server.Close()
	t.Setenv("TEMPERATURE_URL", server.URL)
	if err := loadTemperatures(); err != nil {
		t.Fatal(err)
	}

	now := at(t, "2026-12-29T22:15:00+08:00")
	if got := temperatureAt(now); got != "" {
		t.Errorf("no stop selected: got %q, want it empty", got)
	}
	CurrentStop = "01012"
	if got := temperatureAt(now); got != "28C" {
		t.Errorf("got %q, want 28C", got)
	}
	if got := temperatureAt(now.Add(2 * time.Hour)); got != "" {
		t.Errorf("old reading: got %q, want it empty", got)
	}
}

func TestLoadTemperaturesKeepsOldReadingsOnFailure(t *testing.T) {
	readings = []reading{{1, 103, 30}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	t.Setenv("TEMPERATURE_URL", server.URL)
	if err := loadTemperatures(); err == nil || len(readings) != 1 {
		t.Errorf("err = %v, readings = %v", err, readings)
	}
}
