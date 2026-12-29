package service

import (
	"bus-backend/logging"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
)

//Upon starting of server, we will load all of these stops.

type Stop struct {
	BusStopCode string
	RoadName    string
	Description string
	Latitude    float64 `json:",omitempty"`
	Longitude   float64 `json:",omitempty"`
}

// Most stops a search returns. The frontend shows a hint when it gets this many.
const maxResults = 20

var stops = map[string]Stop{}
var CurrentStop string
var mutex = sync.RWMutex{} //ReentrantRw lock

// Load once upon server starts
// Load stops.
func LoadStops() error {
	loaded := map[string]Stop{}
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
			err = fmt.Errorf("LTA status is %d", resp.StatusCode)
		}
		resp.Body.Close()
		if err != nil {
			logging.Error(err.Error())
			return err
		}

		if len(page.Value) == 0 {
			if len(loaded) == 0 {
				return errors.New("LTA returned no bus stops")
			}
			stops = loaded
			return nil
		}

		for _, s := range page.Value {
			loaded[s.BusStopCode] = s
		}

	}
}

// In memory function to search for the stops.
// Stop details, might remove
func GetStop(BusStopCode string) (Stop, bool) {
	s, ok := stops[BusStopCode]
	return s, ok
}

// Query on frontend
func SearchStops(query string) []Stop {
	query = strings.ToLower(query)
	found := []Stop{}
	for _, value := range stops {
		if strings.Contains(strings.ToLower(value.Description), query) || strings.Contains(strings.ToLower(value.RoadName), query) || strings.Contains(strings.ToLower(value.BusStopCode), query) {
			found = append(found, value)
		}
	}
	//Maps have no fixed order, so sort to give the same results every time
	slices.SortFunc(found, func(a, b Stop) int {
		return strings.Compare(a.BusStopCode, b.BusStopCode)
	})
	return found[:min(len(found), maxResults)]
}

// Selection for someone to use
func UpdateStop(BusStopCode string) (Stop, bool) {
	s, ok := stops[BusStopCode]
	if !ok {
		return Stop{}, false
	}
	//Acquire the lock to iupdate
	mutex.Lock()
	defer mutex.Unlock()
	CurrentStop = BusStopCode
	if err := saveSelection(BusStopCode); err != nil {
		logging.Error("selection will be lost on restart", "error", err)
	}

	return s, ok
}

// Internal to use by the hardware
func GetCurrentStop() (Stop, bool) {
	mutex.RLock()
	defer mutex.RUnlock()
	s, ok := stops[CurrentStop]
	if ok != true {
		logging.Error("Wrong stop")
		return Stop{}, false
	}
	return s, true
}

// Restore the selection from before the last restart.
// Without SELECTION_FILE, the selection is only kept in memory.
func LoadSelection() {
	path := os.Getenv("SELECTION_FILE")
	if path == "" {
		return
	}
	code, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return //Nothing has been selected yet
	}
	if err != nil {
		logging.Error("cannot read selection", "error", err)
		return
	}
	mutex.Lock()
	defer mutex.Unlock()
	CurrentStop = strings.TrimSpace(string(code))
}

// Write to a temporary file and rename it, so a crash cannot leave half a code.
func saveSelection(code string) error {
	path := os.Getenv("SELECTION_FILE")
	if path == "" {
		return nil
	}
	if err := os.WriteFile(path+".tmp", []byte(code), 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
