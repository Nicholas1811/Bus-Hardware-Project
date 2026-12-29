package service

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"bus-backend/logging"
)

// Clock is everything the panel's clock screen needs.
type Clock struct {
	Seconds     int    // since midnight, so the board can keep the time between replies
	Date        string // such as "TUE 29 DEC"
	RestDay     bool   // weekend or public holiday
	Temperature string // such as "28C", or empty if unknown
	Holiday     string // next public holiday, or empty if the list has run out
	HolidayDays int    // days until Holiday; 0 means today
}

// Singapore has no daylight saving. A fixed zone also works in the Docker image,
// which has no time zone database.
var singapore = time.FixedZone("SGT", 8*60*60)

type holiday struct{ date, name string }

// Names must fit the panel: 12 characters at most. Add each new year from
// https://www.mom.gov.sg/employment-practices/public-holidays
var holidays = []holiday{
	{"2027-01-01", "NEW YEAR"},
	{"2027-02-06", "CHINESE NY"},
	{"2027-02-07", "CHINESE NY"},
	{"2027-02-08", "CHINESE NY"}, // the 7th is a Sunday
	{"2027-03-10", "HARI RAYA P"},
	{"2027-03-26", "GOOD FRIDAY"},
	{"2027-05-01", "LABOUR DAY"},
	{"2027-05-17", "HARI RAYA H"},
	{"2027-05-20", "VESAK DAY"},
	{"2027-08-09", "NATIONAL DAY"},
	{"2027-10-28", "DEEPAVALI"},
	{"2027-12-25", "CHRISTMAS"},
}

func ClockAt(now time.Time) Clock {
	now = now.In(singapore)
	name, days := nextHoliday(now)
	weekend := now.Weekday() == time.Saturday || now.Weekday() == time.Sunday
	return Clock{
		Seconds:     now.Hour()*3600 + now.Minute()*60 + now.Second(),
		Date:        strings.ToUpper(now.Format("Mon 2 Jan")),
		RestDay:     weekend || (name != "" && days == 0),
		Temperature: temperatureAt(now),
		Holiday:     name,
		HolidayDays: days,
	}
}

func nextHoliday(now time.Time) (string, int) {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, singapore)
	for _, h := range holidays {
		date, err := time.ParseInLocation(time.DateOnly, h.date, singapore)
		if err == nil && !date.Before(today) {
			return h.name, int(date.Sub(today).Hours() / 24)
		}
	}
	return "", 0
}

const (
	defaultTemperatureURL = "https://api-open.data.gov.sg/v2/real-time/api/air-temperature"
	temperatureInterval   = 5 * time.Minute
	temperatureMaxAge     = time.Hour // older readings are hidden
)

type reading struct{ latitude, longitude, celsius float64 }

var (
	temperatureMutex sync.RWMutex
	readings         []reading
	readingsTime     time.Time
)

// KeepTemperatureFresh never returns. It runs in the background, so a slow
// weather service cannot delay the board.
func KeepTemperatureFresh() {
	for {
		if err := loadTemperatures(); err != nil {
			logging.Error("cannot load temperatures", "error", err)
		}
		time.Sleep(temperatureInterval)
	}
}

func loadTemperatures() error {
	address := os.Getenv("TEMPERATURE_URL")
	if address == "" {
		address = defaultTemperatureURL
	}
	resp, err := client.Get(address)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("temperature API returned %s", resp.Status)
	}

	var body struct {
		Data struct {
			Stations []struct {
				ID       string
				Location struct{ Latitude, Longitude float64 }
			}
			Readings []struct {
				Timestamp time.Time
				Data      []struct {
					StationID string
					Value     float64
				}
			}
		}
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return err
	}
	if len(body.Data.Readings) == 0 {
		return fmt.Errorf("temperature API returned no readings")
	}

	latest := body.Data.Readings[0]
	values := map[string]float64{}
	for _, d := range latest.Data {
		values[d.StationID] = d.Value
	}
	loaded := []reading{}
	for _, s := range body.Data.Stations {
		if value, ok := values[s.ID]; ok {
			loaded = append(loaded, reading{s.Location.Latitude, s.Location.Longitude, value})
		}
	}

	temperatureMutex.Lock()
	defer temperatureMutex.Unlock()
	readings, readingsTime = loaded, latest.Timestamp
	return nil
}

// temperatureAt returns the reading from the station nearest to the selected stop.
func temperatureAt(now time.Time) string {
	mutex.RLock()
	stop, ok := stops[CurrentStop]
	mutex.RUnlock()

	temperatureMutex.RLock()
	defer temperatureMutex.RUnlock()
	if !ok || len(readings) == 0 || now.Sub(readingsTime) > temperatureMaxAge {
		return ""
	}
	nearest, best := readings[0], math.Inf(1)
	for _, r := range readings {
		// Singapore is small and near the equator, so degrees work as distances
		if d := math.Hypot(r.latitude-stop.Latitude, r.longitude-stop.Longitude); d < best {
			nearest, best = r, d
		}
	}
	return fmt.Sprintf("%.0fC", nearest.celsius)
}
