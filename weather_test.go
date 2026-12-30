package main

import (
	"context"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFetchWeather(t *testing.T) {
	body := `{"current":{"temperature_2m":7.2,"apparent_temperature":2.8,"weather_code":3,"is_day":1},
		"daily":{"time":["2026-12-29","2026-12-30"],"weather_code":[3,61],
		"temperature_2m_max":[8.0,9.7],"temperature_2m_min":[6.2,-0.1],"precipitation_probability_max":[48,null],
		"sunrise":["2026-12-29T06:50","2026-12-30T06:50"],"sunset":["2026-12-29T16:36","2026-12-30T16:37"]},
		"utc_offset_seconds":32400,"hourly":{"time":["2026-12-29T23:00","2026-12-30T00:00"],"weather_code":[3,61],
		"temperature_2m":[7.1,6.5],"precipitation_probability":[20,null],"is_day":[1,0]}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if q := r.URL.Query(); q.Get("latitude") != "-6.2" || q.Get("longitude") != "106.8" {
			t.Errorf("unexpected place %v", q)
		}
		io.WriteString(w, body)
	}))
	defer server.Close()

	w, err := fetchOpenMeteo(context.Background(), server.Client(), server.URL, -6.2, 106.8)
	if err != nil {
		t.Fatal(err)
	}
	if w.Temp != 7.2 || w.Sky != overcast || !w.Daylight || len(w.Days) != 2 {
		t.Errorf("unexpected weather %+v", w)
	}
	if d := w.Days[1]; d.Sky != lightRain || d.Max != 9.7 || !d.Date.Equal(at(t, "2026-12-30 00:00")) {
		t.Errorf("unexpected forecast %+v", d)
	}
	if d := w.Days[1]; !d.Sunset.Equal(time.Date(2026, 12, 30, 7, 37, 0, 0, time.UTC)) || d.Sunrise.Format("15:04") != "06:50" {
		t.Errorf("the sun shines from %s to %s", d.Sunrise, d.Sunset)
	}
	if got := degrees(w.Days[1].Min); got != "0°" {
		t.Errorf("-0.1 is shown as %q", got)
	}

	if len(w.Hours) != 2 {
		t.Fatalf("got %d hours, want 2", len(w.Hours))
	}
	if h := w.Hours[1]; h.Sky != lightRain || h.Temp != 6.5 || h.Daylight || !w.Hours[0].Daylight || !h.Start.Equal(time.Date(2026, 12, 29, 15, 0, 0, 0, time.UTC)) {
		t.Errorf("unexpected hour %+v", h)
	}

	body = `{"daily":{"time":["2026-12-29"],"weather_code":[3],"temperature_2m_max":[8],"temperature_2m_min":[6],
		"precipitation_probability_max":[4],"sunrise":["2026-12-29T06:50"],"sunset":["2026-12-29T16:36"]},"hourly":{"time":["2026-12-29T23:00"],"weather_code":[]}}`
	if _, err := fetchOpenMeteo(context.Background(), server.Client(), server.URL, -6.2, 106.8); err == nil {
		t.Error("an incomplete hourly forecast was accepted")
	}
	body = `{"daily":{"time":["2026-12-29"],"weather_code":[]}}`
	if _, err := fetchOpenMeteo(context.Background(), server.Client(), server.URL, -6.2, 106.8); err == nil {
		t.Error("an incomplete forecast was accepted")
	}
}

// TestSetSun leaves out days on which the sun stays up or down.
func TestSetSun(t *testing.T) {
	midnight := at(t, "2026-06-20 00:00")
	for light, want := range map[time.Duration]bool{0: false, 10 * time.Hour: true, 24 * time.Hour: false} {
		var f Forecast
		f.setSun(midnight, midnight.Add(light))
		if got := !f.Sunset.IsZero(); got != want {
			t.Errorf("with %s of light the sun sets: %v, want %v", light, got, want)
		}
	}
}

// TestHourly starts with the view in the settings and switches it with its button.
func TestHourly(t *testing.T) {
	s, c := sampleState(t, "en"), newCanvas()
	if !s.Hourly {
		t.Error("hourly is not the default")
	}
	conf := sampleConfig(t, "en", "")
	conf.WeatherView = dailyView
	if newState(conf, nil, nil).Hourly {
		t.Error("the setting for the daily view is ignored")
	}
	for _, want := range []bool{false, true} {
		c.render(s)
		c.tap(image.Pt(348, 298)) // below the refresh button
		if s.Hourly != want {
			t.Errorf("hourly is %v after a tap, want %v", s.Hourly, want)
		}
	}
}
