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
	http.HandleFunc("GET /api/arrivals", arrivals)
	http.HandleFunc("GET /api/query", searchStops)
	loadStopErr := service.LoadStops()
	if loadStopErr != nil {
		return
	}
	log.Fatal(http.ListenAndServe(":8080", nil))
}
