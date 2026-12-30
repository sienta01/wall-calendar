package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const pirateWeatherAPI = "https://api.pirateweather.net/forecast"

func fetchPirateWeather(ctx context.Context, client *http.Client, api, key string, latitude, longitude float64) (*Weather, error) {
	type point struct {
		Time    int64   `json:"time"`
		Icon    string  `json:"icon"`
		Clouds  float64 `json:"cloudCover"` // 0 to 1
		Temp    float64 `json:"temperature"`
		Feels   float64 `json:"apparentTemperature"`
		Rain    float64 `json:"precipProbability"` // 0 to 1
		Max     float64 `json:"temperatureMax"`
		Min     float64 `json:"temperatureMin"`
		Sunrise int64   `json:"sunriseTime"`
		Sunset  int64   `json:"sunsetTime"`
	}
	var reply struct {
		Offset    float64 `json:"offset"` // hours
		Currently *point  `json:"currently"`
		Hourly    struct {
			Data []point `json:"data"`
		} `json:"hourly"`
		Daily struct {
			Data []point `json:"data"`
		} `json:"daily"`
	}
	q := url.Values{"units": {"si"}, "icon": {"pirate"}, "exclude": {"minutely,alerts"}}
	address := fmt.Sprintf("%s/%s/%s,%s?%s", api, url.PathEscape(key), coordinate(latitude), coordinate(longitude), q.Encode())
	if err := getJSON(ctx, client, address, &reply); err != nil {
		// The address in these errors has the key, which must not get into the log.
		var withAddress *url.Error
		if errors.As(err, &withAddress) {
			err = withAddress.Err
		}
		return nil, fmt.Errorf("Pirate Weather: %w", err)
	}
	if reply.Currently == nil || len(reply.Hourly.Data) == 0 || len(reply.Daily.Data) == 0 {
		return nil, errors.New("Pirate Weather: incomplete forecast")
	}

	zone := time.FixedZone("", int(reply.Offset*3600))
	percent := func(share float64) int { return int(math.Round(100 * max(share, 0))) }
	w := &Weather{}
	for _, d := range reply.Daily.Data {
		// Noon is on the right date even if the clocks change during the forecast.
		noon := time.Unix(d.Time, 0).Add(12 * time.Hour).In(zone)
		day := Forecast{
			Date: time.Date(noon.Year(), noon.Month(), noon.Day(), 0, 0, 0, 0, time.Local),
			Sky:  describeIcon(d.Icon, d.Clouds), Max: d.Max, Min: d.Min, Rain: percent(d.Rain),
		}
		day.setSun(time.Unix(d.Sunrise, 0).In(zone), time.Unix(d.Sunset, 0).In(zone))
		w.Days = append(w.Days, day)
	}
	daylight := func(p point) bool {
		if strings.HasSuffix(p.Icon, "-day") || strings.HasSuffix(p.Icon, "-night") {
			return strings.HasSuffix(p.Icon, "-day")
		}
		for _, d := range reply.Daily.Data {
			if d.Sunrise <= p.Time && p.Time < d.Sunset {
				return true
			}
		}
		return false
	}
	for _, h := range reply.Hourly.Data {
		w.Hours = append(w.Hours, HourForecast{
			Start: time.Unix(h.Time, 0).In(zone), Sky: describeIcon(h.Icon, h.Clouds),
			Daylight: daylight(h), Temp: h.Temp, Rain: percent(h.Rain),
		})
	}
	now := *reply.Currently
	w.Temp, w.Feels, w.Sky, w.Daylight = now.Temp, now.Feels, describeIcon(now.Icon, now.Clouds), daylight(now)
	return w, nil
}

// describeIcon translates an icon name of Pirate Weather. Those for wind say
// nothing about the sky, so the clouds decide.
func describeIcon(icon string, clouds float64) condition {
	icon = strings.TrimSuffix(strings.TrimSuffix(icon, "-day"), "-night")
	switch icon {
	case "clear":
		return clearSky
	case "mostly-clear":
		return mostlyClear
	case "partly-cloudy":
		return partlyCloudy
	case "mostly-cloudy", "cloudy":
		return overcast
	case "fog", "mist", "haze", "smoke":
		return fog
	case "drizzle":
		return drizzle
	case "light-rain", "possible-rain", "possible-precipitation":
		return lightRain
	case "rain", "precipitation":
		return rain
	case "heavy-rain":
		return heavyRain
	case "sleet", "possible-sleet", "very-light-sleet", "light-sleet", "heavy-sleet", "mixed":
		return freezingRain
	case "snow", "possible-snow", "light-snow", "heavy-snow":
		return snow
	case "flurries":
		return snowShowers
	case "thunderstorm", "possible-thunderstorm":
		return thunderstorm
	case "wind", "breezy", "dangerous-wind":
		switch {
		case clouds < 0.2:
			return clearSky
		case clouds < 0.4:
			return mostlyClear
		case clouds < 0.7:
			return partlyCloudy
		}
		return overcast
	}
	return unknown
}
