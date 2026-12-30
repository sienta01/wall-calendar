package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFetchPirateWeather(t *testing.T) {
	// Midnight, sunrise and sunset of 29 December 2026 in Tokyo.
	body := `{"offset":9.0,"currently":{"time":1798524000,"icon":"wind","cloudCover":0.5,"temperature":7.2,"apparentTemperature":2.8},
		"hourly":{"data":[{"time":1798524000,"icon":"rain","temperature":7.1,"precipProbability":0.29},
			{"time":1798552800,"icon":"mostly-clear-night","temperature":-0.4,"precipProbability":-999}]},
		"daily":{"data":[{"time":1798470000,"icon":"possible-snow-day","temperatureMax":9.7,"temperatureMin":-1.5,
			"precipProbability":0.57,"sunriseTime":1798494600,"sunsetTime":1798529760}]}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/secret/35.7,139.7" || r.URL.Query().Get("units") != "si" {
			t.Errorf("unexpected request %s", r.URL)
		}
		io.WriteString(w, body)
	}))
	fetch := func() (*Weather, error) {
		return fetchPirateWeather(context.Background(), server.Client(), server.URL, "secret", 35.7, 139.7)
	}

	w, err := fetch()
	if err != nil {
		t.Fatal(err)
	}
	if w.Temp != 7.2 || w.Feels != 2.8 || w.Sky != partlyCloudy || !w.Daylight || len(w.Days) != 1 || len(w.Hours) != 2 {
		t.Fatalf("unexpected weather %+v", w)
	}
	d := w.Days[0]
	if !d.Date.Equal(at(t, "2026-12-29 00:00")) || d.Sky != snow || d.Max != 9.7 || d.Min != -1.5 || d.Rain != 57 {
		t.Errorf("unexpected day %+v", d)
	}
	if rise, set := d.Sunrise.Format("15:04"), d.Sunset.Format("15:04"); rise != "06:50" || set != "16:36" {
		t.Errorf("the sun shines from %s to %s", rise, set)
	}
	if h := w.Hours[0]; h.Start.Format(time.DateTime) != "2026-12-29 15:00:00" || h.Sky != rain || !h.Daylight || h.Rain != 29 {
		t.Errorf("unexpected hour %+v", h)
	}
	if h := w.Hours[1]; h.Sky != mostlyClear || h.Daylight || h.Rain != 0 {
		t.Errorf("unexpected hour %+v", h)
	}

	body = `{}`
	if _, err := fetch(); err == nil {
		t.Error("an incomplete forecast was accepted")
	}
	server.Close()
	if _, err := fetch(); err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("got the error %v, want one without the key", err)
	}
}
