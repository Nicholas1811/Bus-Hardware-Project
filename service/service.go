package service

import (
	"bus-backend/logging"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"
)

type BusResponse struct {
	Services []struct {
		ServiceNo string
		Min       string
		NextBus   struct {
			EstimatedArrival string
			Load             string // SEA: seats available, SDA: standing available, LSD: limited standing
		}
	}
}

var client = &http.Client{Timeout: time.Second * 10}

// For Go, we use a slice
func BusArrival(busCode string) (BusResponse, error) {
	var response BusResponse
	params := url.Values{}
	params.Set("BusStopCode", busCode)
	baseUrl := os.Getenv("BASE_URL") + "?" + params.Encode()
	req, err := http.NewRequest("GET", baseUrl, nil) //Only a request structure, NOT a call.
	if err != nil {
		logging.Error(err.Error())
		return response, err
	}

	req.Header.Set("AccountKey", os.Getenv("ACCOUNT_KEY"))

	rawResponse, err := client.Do(req)

	if err != nil {
		logging.Error(err.Error())
		return response, err
	}
	defer rawResponse.Body.Close() //releases the network connection

	if rawResponse.StatusCode != http.StatusOK {
		logging.Error(rawResponse.Status)
		return response, fmt.Errorf("bus API returned %s", rawResponse.Status)
	}

	err = json.NewDecoder(rawResponse.Body).Decode(&response) //Write into response
	if err != nil {
		logging.Error(err.Error())
		return response, err
	}
	for i := range response.Services {
		s := &response.Services[i]
		t, err := time.Parse(time.RFC3339, s.NextBus.EstimatedArrival)
		if err != nil {
			s.Min = "--"
			continue
		}
		s.Min = strconv.Itoa(max(0, int(time.Until(t).Minutes())))
	}
	return response, nil
}
