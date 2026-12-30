package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
)

type Config struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	Language  string   `json:"language"`
	// Minutes without input until the screen shows today again. 0 is never.
	ReturnMinutes float64  `json:"return_to_today_minutes"`
	Columns       []Column `json:"columns"`
	// What the weather parts show after a start, hourly or daily.
	WeatherView string `json:"weather_view"`
	// Without a provider it is Pirate Weather if there is a key for it.
	WeatherProvider  string `json:"weather_provider"`
	PirateWeatherKey string `json:"pirate_weather_key"`
}

const (
	hourlyView = "hourly"
	dailyView  = "daily"

	openMeteo     = "open-meteo"
	pirateWeather = "pirate-weather"
)

// Column is one column of the screen, with its parts from top to bottom.
type Column struct {
	Width float64 `json:"width"` // relative to the other columns
	Parts []Part  `json:"parts"`
}

type Part struct {
	Type string `json:"type"` // a key of partKinds
	// Only for weather. Without a place it is the one of the whole calendar.
	Name      string   `json:"name,omitempty"`
	Latitude  *float64 `json:"latitude,omitempty"`
	Longitude *float64 `json:"longitude,omitempty"`
}

// Place is where a weather part looks.
type Place struct {
	Name                string
	Latitude, Longitude float64
}

func (p Part) place() Place { return Place{p.Name, *p.Latitude, *p.Longitude} }

type partKind struct {
	width    int // the least a column needs, in pixels
	min, max int // height in pixels
	days     int // for hour grids
}

const unlimited = screenHeight

var partKinds = map[string]partKind{
	"clock":   {width: 300, min: 140, max: 140},
	"weather": {width: 300, min: 230, max: 520},
	"day":     {width: 500, min: 440, max: unlimited, days: 1},
	"3-day":   {width: 600, min: 440, max: unlimited, days: 3},
	"week":    {width: 800, min: 440, max: unlimited, days: 7},
	"month":   {width: 560, min: 440, max: unlimited},
}

func defaultColumns() []Column {
	return []Column{
		{Width: 4, Parts: []Part{{Type: "clock"}, {Type: "weather"}}},
		{Width: 6, Parts: []Part{{Type: "day"}}},
		{Width: 9, Parts: []Part{{Type: "month"}}},
	}
}

func loadConfig(dir string) (*Config, error) {
	path := filepath.Join(dir, "config.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	conf := Config{Language: "en", ReturnMinutes: 5, WeatherView: hourlyView}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields() // finds typing errors
	err = decoder.Decode(&conf)
	if err == nil {
		err = conf.complete()
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &conf, nil
}

// complete checks the settings and fills in what was left out.
func (conf *Config) complete() error {
	if languages[conf.Language] == nil {
		return fmt.Errorf("unknown language %q, use one of %q", conf.Language, slices.Sorted(maps.Keys(languages)))
	}
	if conf.ReturnMinutes < 0 {
		return errors.New("return_to_today_minutes cannot be negative")
	}
	if conf.WeatherView != hourlyView && conf.WeatherView != dailyView {
		return fmt.Errorf("unknown weather_view %q, use %q or %q", conf.WeatherView, hourlyView, dailyView)
	}
	switch conf.WeatherProvider {
	case "":
		conf.WeatherProvider = openMeteo
		if conf.PirateWeatherKey != "" {
			conf.WeatherProvider = pirateWeather
		}
	case openMeteo:
	case pirateWeather:
		if conf.PirateWeatherKey == "" {
			return fmt.Errorf("weather_provider %q needs a pirate_weather_key", pirateWeather)
		}
	default:
		return fmt.Errorf("unknown weather_provider %q, use %q or %q", conf.WeatherProvider, openMeteo, pirateWeather)
	}
	if conf.Columns == nil {
		conf.Columns = defaultColumns()
	}
	if len(conf.Columns) == 0 {
		return errors.New("columns is empty")
	}
	for i, column := range conf.Columns {
		if column.Width <= 0 {
			return fmt.Errorf("column %d: width has to be more than 0", i+1)
		}
	}
	edges := columnEdges(conf.Columns)
	for i, column := range conf.Columns {
		if len(column.Parts) == 0 {
			return fmt.Errorf("column %d has no parts", i+1)
		}
		needed := (len(column.Parts) - 1) * partGap
		for j := range column.Parts {
			part := &column.Parts[j]
			kind, known := partKinds[part.Type]
			if !known {
				return fmt.Errorf("column %d: unknown part %q, use one of %q", i+1, part.Type, slices.Sorted(maps.Keys(partKinds)))
			}
			if width := edges[i+1] - edges[i]; width < kind.width {
				return fmt.Errorf("column %d is too narrow for %q: it gets %d of the %d pixels and needs %d", i+1, part.Type, width, screenWidth, kind.width)
			}
			needed += kind.min
			if part.Type != "weather" {
				continue
			}
			if part.Latitude == nil && part.Longitude == nil {
				part.Latitude, part.Longitude = conf.Latitude, conf.Longitude
			}
			if part.Latitude == nil || part.Longitude == nil {
				return errors.New("the weather needs a latitude and a longitude")
			}
		}
		if needed > contentBottom-contentTop {
			return fmt.Errorf("column %d has too many parts for the height of the screen", i+1)
		}
	}
	return nil
}

// columnEdges returns the left edge of every column, then the screen's right.
func columnEdges(columns []Column) []int {
	total := 0.0
	for _, c := range columns {
		total += c.Width
	}
	edges, sum := []int{0}, 0.0
	for _, c := range columns {
		sum += c.Width
		edges = append(edges, int(math.Round(sum/total*screenWidth)))
	}
	return edges
}

// partHeights divides height among the parts of a column. Each gets its
// minimum, and the rest is shared by those that can use it.
func partHeights(parts []Part, height int) []int {
	heights := make([]int, len(parts))
	rest := height - (len(parts)-1)*partGap
	for i, p := range parts {
		heights[i] = partKinds[p.Type].min
		rest -= heights[i]
	}
	for rest > 0 {
		var growing []int
		for i, p := range parts {
			if heights[i] < partKinds[p.Type].max {
				growing = append(growing, i)
			}
		}
		if len(growing) == 0 {
			break
		}
		share := max(rest/len(growing), 1)
		for _, i := range growing {
			more := min(share, rest, partKinds[parts[i].Type].max-heights[i])
			heights[i] += more
			rest -= more
		}
	}
	return heights
}
