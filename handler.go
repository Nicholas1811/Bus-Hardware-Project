package main

import (
	"bus-backend/logging"
	"encoding/json"
	"net/http"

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
