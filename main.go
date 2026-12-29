package main

import (
	"bus-backend/logging"
	"bus-backend/service"
	"fmt"
	"log"

	"github.com/joho/godotenv"
)
import "net/http"

// Entry points to our code
func main() {
	err := godotenv.Load()
	if err != nil {
		logging.Error("Error loading .env file")
	}
	fmt.Println("Starting up server")
	loadStopErr := service.LoadStops()
	if loadStopErr != nil {
		log.Fatal("cannot load bus stops: ", loadStopErr) //Exit code 1, so Docker knows it failed
	}
	service.LoadSelection()
	go service.KeepTemperatureFresh()
	log.Fatal(http.ListenAndServe(":8080", routes()))
}

func routes() http.Handler {
	mux := http.NewServeMux()
	//The stops load before the server starts, so a reply here means the app is ready
	mux.HandleFunc("GET /health", health)
	mux.HandleFunc("GET /api/arrivals", arrivals)
	//Frontend handler for search
	mux.HandleFunc("GET /api/query", searchStops)
	mux.HandleFunc("POST /api/selection", updateStop)
	//GET method to poll for the current selection
	mux.HandleFunc("GET /api/selection", getStop)
	//Long polling for the board: replies when the selection changes
	mux.HandleFunc("GET /api/wait", waitForChange)
	//Time, next public holiday and temperature for the board's clock screen
	mux.HandleFunc("GET /api/clock", clock)
	return mux
}
