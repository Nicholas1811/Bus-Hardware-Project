package main

import (
	"bus-backend/logging"
	"encoding/json"
	"net/http"

	"bus-backend/service"
)

func arrivals(w http.ResponseWriter, r *http.Request) {
	busStop := r.URL.Query().Get("Stop") //Query param
	if busStop == "" {
		busStop = "83139"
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
