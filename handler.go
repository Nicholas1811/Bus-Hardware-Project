package main

import (
	"bus-backend/logging"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"bus-backend/service"
)

// isNumeric reports whether s contains only the digits 0-9.
// strconv.Atoi is not used because it also accepts signs, such as "-83139".
func isNumeric(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

func health(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
}

func arrivals(w http.ResponseWriter, r *http.Request) {
	busStop := r.URL.Query().Get("Stop") //Query param
	if busStop == "" {
		busStop = "83139"
	}
	if !isNumeric(busStop) {
		http.Error(w, "Stop must contain only digits", http.StatusBadRequest)
		return
	}

	// 2. Call the service
	result, err := service.BusArrival(busStop)
	if err != nil {
		logging.Error("bus arrival failed", "stop", busStop, "error", err)
		http.Error(w, "cannot get bus data", http.StatusBadGateway)
		return
	}

	// 3. Write the reply
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(result); err != nil {
		logging.Error("write failed", "error", err)
	}
}

// r holds the address, if is *r, then it means get value of r.
func searchStops(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("Query")
	if query == "" {
		logging.Info("query is empty", "query", query)
		return
	}
	result := service.SearchStops(query)

	if len(result) == 0 {
		logging.Info("no stops found", "query", query)
	}
	w.Header().Set("Content-Type", "application/json")
	//Encode and write.
	if err := json.NewEncoder(w).Encode(result); err != nil {
		logging.Error("write failed", "error", err)
	}
}

// A post, a query
func updateStop(w http.ResponseWriter, r *http.Request) {
	code := r.FormValue("BusCode")
	if strings.TrimSpace(code) == "" {
		http.Error(w, "bus code is required", http.StatusBadRequest)
		logging.Error("bus code is required", "code", code)
		return
	}
	result, ok := service.UpdateStop(code) //current stop is updated

	if !ok {
		logging.Error("bus code not found", "code", code)
		http.Error(w, "bus code not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(result); err != nil {
		logging.Error("write failed", "error", err)
		http.Error(w, "bus code not found", http.StatusNotFound)
	}
}

func getStop(w http.ResponseWriter, r *http.Request) {
	result, ok := service.GetCurrentStop()
	if !ok {
		http.Error(w, "no bus stop selected", http.StatusBadRequest)
		return
	}
	if err := json.NewEncoder(w).Encode(result); err != nil {
		logging.Error("write failed", "error", err)
		http.Error(w, "bus code not found", http.StatusNotFound)
		return
	}
}

const (
	maxWait      = 15 * time.Second
	pollInterval = 200 * time.Millisecond
)

// waitForChange replies as soon as the selected stop differs from the code the
// caller already has, or after maxWait with the unchanged stop.
func waitForChange(w http.ResponseWriter, r *http.Request) {
	old := r.URL.Query().Get("code")
	deadline := time.Now().Add(maxWait)

	result, ok := service.GetCurrentStop()
	for ok && result.BusStopCode == old && time.Now().Before(deadline) {
		select {
		case <-r.Context().Done(): //The board disconnected
			return
		case <-time.After(pollInterval):
		}
		result, ok = service.GetCurrentStop()
	}
	if !ok {
		http.Error(w, "no bus stop selected", http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(result); err != nil {
		logging.Error("write failed", "error", err)
	}
}

func clock(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(service.ClockAt(time.Now())); err != nil {
		logging.Error("write failed", "error", err)
	}
}
