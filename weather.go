package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const openMeteoAPI = "https://api.open-meteo.com/v1/forecast"

type Weather struct {
	Temp, Feels float64 // °C
	Sky         condition
	Daylight    bool
	Days        []Forecast
	Hours       []HourForecast
}

type Forecast struct {
	Date     time.Time
	Sky      condition
	Max, Min float64 // °C
	Rain     int     // highest chance of rain, %
	// In the time zone of the place, zero if the sun does not rise and set.
	Sunrise, Sunset time.Time
}

func (f *Forecast) setSun(rise, set time.Time) {
	// In polar night both are the same, in polar day they are a day apart.
	if light := set.Sub(rise); light > 0 && light < 24*time.Hour {
		f.Sunrise, f.Sunset = rise, set
	}
}

type HourForecast struct {
	Start    time.Time // in the time zone of the place
	Sky      condition
	Daylight bool
	Temp     float64 // °C
	Rain     int     // chance of rain, %
}

// fetchWeather loads the weather from the provider in the settings.
func fetchWeather(ctx context.Context, conf *Config, place Place) (*Weather, error) {
	if conf.WeatherProvider == pirateWeather {
		return fetchPirateWeather(ctx, httpClient, pirateWeatherAPI, conf.PirateWeatherKey, place.Latitude, place.Longitude)
	}
	return fetchOpenMeteo(ctx, httpClient, openMeteoAPI, place.Latitude, place.Longitude)
}

func coordinate(degrees float64) string { return strconv.FormatFloat(degrees, 'f', -1, 64) }

func fetchOpenMeteo(ctx context.Context, client *http.Client, api string, latitude, longitude float64) (*Weather, error) {
	q := url.Values{
		"latitude":       {coordinate(latitude)},
		"longitude":      {coordinate(longitude)},
		"current":        {"temperature_2m,apparent_temperature,weather_code,is_day"},
		"daily":          {"weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max,sunrise,sunset"},
		"hourly":         {"weather_code,temperature_2m,precipitation_probability,is_day"},
		"forecast_days":  {"7"},
		"forecast_hours": {"48"}, // enough to stay useful while offline
		"timezone":       {"auto"},
	}
	var reply struct {
		Offset  int `json:"utc_offset_seconds"`
		Current struct {
			Temp  float64 `json:"temperature_2m"`
			Feels float64 `json:"apparent_temperature"`
			Code  int     `json:"weather_code"`
			IsDay int     `json:"is_day"`
		} `json:"current"`
		Daily struct {
			Time []string  `json:"time"`
			Code []int     `json:"weather_code"`
			Max  []float64 `json:"temperature_2m_max"`
			Min  []float64 `json:"temperature_2m_min"`
			Rain []int     `json:"precipitation_probability_max"`
			Rise []string  `json:"sunrise"`
			Set  []string  `json:"sunset"`
		} `json:"daily"`
		Hourly struct {
			Time  []string  `json:"time"`
			Code  []int     `json:"weather_code"`
			Temp  []float64 `json:"temperature_2m"`
			Rain  []int     `json:"precipitation_probability"`
			IsDay []int     `json:"is_day"`
		} `json:"hourly"`
	}
	if err := getJSON(ctx, client, api+"?"+q.Encode(), &reply); err != nil {
		return nil, err
	}
	d := reply.Daily
	n := len(d.Time)
	if n == 0 || len(d.Code) != n || len(d.Max) != n || len(d.Min) != n || len(d.Rain) != n || len(d.Rise) != n || len(d.Set) != n {
		return nil, errors.New("incomplete weather forecast")
	}
	h := reply.Hourly
	n = len(h.Time)
	if n == 0 || len(h.Code) != n || len(h.Temp) != n || len(h.Rain) != n || len(h.IsDay) != n {
		return nil, errors.New("incomplete hourly weather forecast")
	}
	w := &Weather{
		Temp: reply.Current.Temp, Feels: reply.Current.Feels,
		Sky: describe(reply.Current.Code), Daylight: reply.Current.IsDay == 1,
	}
	zone := time.FixedZone("", reply.Offset)
	moment := func(s string) (time.Time, error) { return time.ParseInLocation("2006-01-02T15:04", s, zone) }
	for i, day := range d.Time {
		date, err := time.ParseInLocation(time.DateOnly, day, time.Local)
		if err != nil {
			return nil, err
		}
		rise, err := moment(d.Rise[i])
		if err != nil {
			return nil, err
		}
		set, err := moment(d.Set[i])
		if err != nil {
			return nil, err
		}
		f := Forecast{Date: date, Sky: describe(d.Code[i]), Max: d.Max[i], Min: d.Min[i], Rain: d.Rain[i]}
		f.setSun(rise, set)
		w.Days = append(w.Days, f)
	}
	for i, hour := range h.Time {
		start, err := moment(hour)
		if err != nil {
			return nil, err
		}
		w.Hours = append(w.Hours, HourForecast{start, describe(h.Code[i]), h.IsDay[i] == 1, h.Temp[i], h.Rain[i]})
	}
	return w, nil
}

type condition int

const (
	clearSky condition = iota
	mostlyClear
	partlyCloudy
	overcast
	fog
	drizzle
	lightRain
	rain
	heavyRain
	freezingRain
	showers
	snow
	snowShowers
	thunderstorm
	unknown
	conditionCount
)

// describe translates a WMO weather code.
func describe(code int) condition {
	switch code {
	case 0:
		return clearSky
	case 1:
		return mostlyClear
	case 2:
		return partlyCloudy
	case 3:
		return overcast
	case 45, 48:
		return fog
	case 51, 53, 55, 56, 57:
		return drizzle
	case 61:
		return lightRain
	case 63:
		return rain
	case 65:
		return heavyRain
	case 66, 67:
		return freezingRain
	case 71, 73, 75, 77:
		return snow
	case 80, 81, 82:
		return showers
	case 85, 86:
		return snowShowers
	case 95, 96, 99:
		return thunderstorm
	}
	return unknown
}
