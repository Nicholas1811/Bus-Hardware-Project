package service

import (
	"bus-backend/logging"
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"
)

//Upon starting of server, we will load all of these stops.

type Stop struct {
	BusStopCode string
	RoadName    string
	Description string
}

var stops = map[string]Stop{}

// Load once upon server starts
func LoadStops() error {
	for skip := 0; ; skip += 500 {
		stopUrl := os.Getenv("LOAD_STOP_URL") + "?$skip=" + strconv.Itoa(skip)
		req, err := http.NewRequest("GET", stopUrl, nil)
		if err != nil {
			logging.Error(err.Error())
			return err
		}
		req.Header.Set("AccountKey", os.Getenv("ACCOUNT_KEY"))

		resp, err := client.Do(req)
		if err != nil {
			logging.Error(err.Error())
			return err
		}
		//Page struct to map
		var page struct {
			Value []Stop `json:"value"`
		}
		if resp.StatusCode == http.StatusOK {
			//Decode for every page.
			err = json.NewDecoder(resp.Body).Decode(&page)
		} else {
			logging.Error("LTA Status is " + strconv.Itoa(resp.StatusCode))
		}
		resp.Body.Close()
		if err != nil {
			logging.Error(err.Error())
			return err
		}

		if len(page.Value) == 0 {
			return nil
		}

		for _, s := range page.Value {
			stops[s.BusStopCode] = s
		}

	}
}

// In memory function to search for the stops.
func GetStop(BusStopCode string) (Stop, bool) {
	s, ok := stops[BusStopCode]
	return s, ok
}

func SearchStops(query string) []Stop {
	query = strings.ToLower(query)
	found := []Stop{}
	for _, value := range stops {
		if strings.Contains(strings.ToLower(value.Description), query) || strings.Contains(strings.ToLower(value.RoadName), query) || strings.Contains(strings.ToLower(value.BusStopCode), query) {
			found = append(found, value)
			logging.Info("Search Stops", "BusStopCode", value.BusStopCode, value.RoadName)
		}
	}
	return found
}
