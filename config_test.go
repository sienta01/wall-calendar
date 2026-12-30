package main

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestConfig(t *testing.T) {
	conf, err := readConfig(t, `{"latitude":1,"longitude":2}`)
	if err != nil {
		t.Fatal(err)
	}
	if conf.Language != "en" || conf.ReturnMinutes != 5 || len(conf.Columns) != 3 || conf.WeatherView != hourlyView || conf.WeatherProvider != openMeteo {
		t.Errorf("unexpected defaults %+v", conf)
	}
	if got := conf.Columns[0].Parts[1].place(); got != (Place{"", 1, 2}) {
		t.Errorf("the weather is for %+v", got)
	}

	for settings, want := range map[string]string{
		`"pirate_weather_key":"k"`:                                     pirateWeather,
		`"pirate_weather_key":"k","weather_provider":"open-meteo"`:     openMeteo,
		`"pirate_weather_key":"k","weather_provider":"pirate-weather"`: pirateWeather,
	} {
		conf, err := readConfig(t, `{"latitude":1,"longitude":2,`+settings+`}`)
		if err != nil || conf.WeatherProvider != want {
			t.Errorf("%s gave %+v, %v, want %s", settings, conf, err, want)
		}
	}

	// Without weather no place is needed, and 0 minutes turns the return off.
	conf, err = readConfig(t, `{"return_to_today_minutes":0,"columns":[{"width":1,"parts":[{"type":"week"}]}]}`)
	if err != nil || conf.ReturnMinutes != 0 {
		t.Errorf("got %+v, %v", conf, err)
	}

	for content, want := range map[string]string{
		`{}`: "latitude",
		`{"latitude":1,"longitude":2,"language":"xyz"}`:                    "xyz",
		`{"latitude":1,"longitude":2,"langauge":"id"}`:                     "langauge",
		`{"latitude":1,"longitude":2,"return_to_today_minutes":-1}`:        "negative",
		`{"latitude":1,"longitude":2,"weather_view":"weekly"}`:             "weekly",
		`{"latitude":1,"longitude":2,"weather_provider":"other"}`:          "other",
		`{"latitude":1,"longitude":2,"weather_provider":"pirate-weather"}`: "pirate_weather_key",
		`{"columns":[]}`: "empty",
		`{"columns":[{"width":0,"parts":[{"type":"day"}]}]}`:                                             "width",
		`{"columns":[{"width":1,"parts":[]}]}`:                                                           "no parts",
		`{"columns":[{"width":1,"parts":[{"type":"2-day"}]}]}`:                                           "2-day",
		`{"columns":[{"width":1,"parts":[{"type":"day"}]},{"width":9,"parts":[{"type":"month"}]}]}`:      "too narrow",
		`{"columns":[{"width":1,"parts":[{"type":"day"},{"type":"day"},{"type":"day"}]}]}`:               "too many",
		`{"latitude":1,"longitude":2,"columns":[{"width":1,"parts":[{"type":"weather","latitude":3}]}]}`: "longitude",
	} {
		if _, err := readConfig(t, content); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s gave the error %v, want one about %q", content, err, want)
		}
	}
}

func TestExampleConfig(t *testing.T) {
	content, err := os.ReadFile("config.example.json")
	if err != nil {
		t.Fatal(err)
	}
	conf, err := readConfig(t, string(content))
	if err != nil {
		t.Fatal(err)
	}
	// The example shows the defaults, so that changing them is easy.
	defaults, err := readConfig(t, `{"latitude":-6.2,"longitude":106.82,"language":"id"}`)
	if err != nil || !reflect.DeepEqual(conf, defaults) {
		t.Errorf("the example gives %+v, the defaults are %+v", conf, defaults)
	}
}

func TestPartHeights(t *testing.T) {
	parts := func(types ...string) (list []Part) {
		for _, name := range types {
			list = append(list, Part{Type: name})
		}
		return list
	}
	for _, c := range []struct {
		parts []Part
		want  []int
	}{
		{parts("day"), []int{1000}},
		{parts("clock", "weather"), []int{140, 520}}, // the rest stays empty
		{parts("clock", "weather", "weather"), []int{140, 396, 396}},
		{parts("day", "month"), []int{483, 483}},
		{parts("clock", "day"), []int{140, 826}},
		{parts("weather", "day"), []int{378, 588}},
	} {
		if got := partHeights(c.parts, 1000); !slices.Equal(got, c.want) {
			t.Errorf("%v: got %v, want %v", c.parts, got, c.want)
		}
	}
}

func TestColumnEdges(t *testing.T) {
	got := columnEdges([]Column{{Width: 1}, {Width: 1}, {Width: 1.5}})
	if want := []int{0, 549, 1097, 1920}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
