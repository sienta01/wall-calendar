package main

import (
	"context"
	"image"
	"os"
	"testing"
	"time"
)

// TestRun drives the real main loop with calendar data and with touches.
func TestRun(t *testing.T) {
	screen, device, err := fakeScreen(t, "1920,1080", 32, 7680)
	if err != nil {
		t.Fatal(err)
	}
	picture := func() string {
		t.Helper()
		data, err := os.ReadFile(device)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	state := newState(sampleConfig(t, "en", ""), []*Account{{Name: "home"}}, nil)
	updates := make(chan func(*State))
	inputs := &Inputs{C: make(chan Input)}
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	done := make(chan error, 1)
	const comeBack = 1500 * time.Millisecond
	go func() { done <- run(ctx, screen, state, inputs, updates, comeBack) }()

	// The loop takes an update only after it has drawn the one before.
	look := func(update func(*State)) {
		t.Helper()
		ready := make(chan struct{})
		select {
		case updates <- func(s *State) { update(s); close(ready) }:
			<-ready
		case <-ctx.Done():
			t.Fatal("the main loop does not answer")
		}
	}
	input := func(in Input) {
		t.Helper()
		select {
		case inputs.C <- in:
		case <-ctx.Done():
			t.Fatal("the main loop does not take input")
		}
	}

	var before string
	var beforeMinute int
	look(func(s *State) {
		before = picture()
		today := startOfDay(time.Now())
		s.setAgenda("home", Agenda{Events: []Event{{Title: "Party", AllDay: true, Start: today, End: today.AddDate(0, 0, 1), Color: accent}}}, nil)
	})
	look(func(s *State) {
		if picture() == before {
			t.Error("a new event did not change the picture")
		}
		before, beforeMinute = picture(), s.Now.Minute()
	})

	input(Input{Kind: mouseMoved, Point: image.Pt(-10, 5)})
	look(func(*State) {
		if picture() == before {
			t.Error("the mouse pointer does not appear")
		}
	})

	// It may touch every edge, and leaves no trace where it was.
	for _, by := range []image.Point{{-9999, -9999}, {9999, 0}, {0, 9999}, {-9999, 0}} {
		input(Input{Kind: mouseMoved, Point: by})
	}
	look(func(s *State) {
		if s.Now.Minute() != beforeMinute {
			return // the clock has changed as well
		}
		// Below the last part of the screen only the pointer can differ.
		const lines = 1000 * 7680
		if picture()[:lines] != before[:lines] {
			t.Error("the mouse pointer left a trace")
		}
		if picture()[lines:] == before[lines:] {
			t.Error("the mouse pointer is not in the corner")
		}
	})

	touchedAt := time.Now()
	input(Input{Kind: typed, Key: keyRight})
	look(func(s *State) {
		if !s.away() {
			t.Error("the key did not show the next day")
		}
	})
	for away := true; away; time.Sleep(10 * time.Millisecond) {
		look(func(s *State) { away = s.away() })
	}
	if waited := time.Since(touchedAt); waited < comeBack {
		t.Errorf("returned to today after only %s", waited)
	}

	// Touching the refresh button of the weather.
	look(func(s *State) { s.Notice = "read me" })
	input(Input{Kind: touched, Point: image.Pt(348, 234)})
	look(func(s *State) {
		weather := s.Weather[Place{"", -6.2, 106.8}]
		if !weather.Loading || len(weather.wake) != 1 {
			t.Error("the weather is not loaded again")
		}
		if s.Notice != "" {
			t.Error("the notice did not go away")
		}
	})

	// Dragging an event shows a frame, and leaves no trace when it is cancelled.
	var from image.Point
	look(func(s *State) {
		start := startOfDay(time.Now()).Add(10 * time.Hour)
		s.setAgenda("home", Agenda{Events: []Event{{Title: "Lunch", Account: "home", ID: "1", UID: "1", Start: start, End: start.Add(time.Hour), Editable: true}}}, nil)
	})
	look(func(s *State) {
		before, beforeMinute = picture(), s.Now.Minute()
		c := newCanvas()
		c.render(s)
		from = eventArea(t, c, "Lunch", false)
	})
	input(Input{Kind: touched, Point: from})
	input(Input{Kind: touchMoved, Point: from.Add(image.Pt(0, 100))})
	look(func(s *State) {
		if picture() == before {
			t.Error("there is no frame where the event would go")
		}
	})
	input(Input{Kind: touchMoved, Point: image.Pt(100, 900)}) // outside the days
	look(func(s *State) {
		if picture() != before && s.Now.Minute() == beforeMinute {
			t.Error("the frame left a trace")
		}
	})
	input(Input{Kind: touchMoved, Point: from.Add(image.Pt(0, 100))})
	input(Input{Kind: released})
	look(func(s *State) {
		if len(s.Outbox) != 1 {
			t.Errorf("%d changes after dragging", len(s.Outbox))
		}
	})
	stop()
	if err := <-done; err != nil {
		t.Error(err)
	}
}

// TestPollWakes checks that asking for new data does not wait for the interval.
func TestPollWakes(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	source := newSource()
	fetched := make(chan bool)
	go poll(ctx, time.Hour, source.wake, func() error {
		select {
		case fetched <- true:
		case <-ctx.Done():
		}
		return nil
	})
	for range 3 {
		select {
		case <-fetched:
		case <-time.After(5 * time.Second):
			t.Fatal("nothing was loaded")
		}
		source.refresh()
		source.refresh() // must not block
	}
}
