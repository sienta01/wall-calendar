package main

import (
	"testing"
	"time"
)

func at(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.ParseInLocation("2006-01-02 15:04", value, time.Local)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestMonthGrid(t *testing.T) {
	for _, c := range []struct {
		now, first string
		weeks      int
	}{
		{"2026-12-29 10:00", "2026-11-30 00:00", 5},
		{"2027-02-10 10:00", "2027-02-01 00:00", 4}, // starts on Monday, 28 days
		{"2026-08-31 23:59", "2026-07-27 00:00", 6}, // starts on Saturday, 31 days
		{"2026-11-01 00:00", "2026-10-26 00:00", 6}, // starts on Sunday
	} {
		first, weeks := monthGrid(at(t, c.now))
		if !first.Equal(at(t, c.first)) || weeks != c.weeks {
			t.Errorf("%s: got %s and %d weeks, want %s and %d", c.now, first, weeks, c.first, c.weeks)
		}
		w := alwaysLoaded(at(t, c.now))
		if last := first.AddDate(0, 0, 7*weeks+60); w.From.After(first.AddDate(0, 0, -28)) || w.To.Before(last) {
			t.Errorf("%s: only %s to %s is loaded", c.now, w.From, w.To)
		}
	}
}

func TestEventsOn(t *testing.T) {
	events := []Event{
		{Title: "all day, ends today", AllDay: true, Start: at(t, "2026-12-28 00:00"), End: at(t, "2026-12-29 00:00")},
		{Title: "holiday", AllDay: true, Start: at(t, "2026-12-28 00:00"), End: at(t, "2026-12-31 00:00")},
		{Title: "until midnight", Start: at(t, "2026-12-28 22:00"), End: at(t, "2026-12-29 00:00")},
		{Title: "night shift", Start: at(t, "2026-12-28 22:00"), End: at(t, "2026-12-29 06:00")},
		{Title: "reminder at midnight", Start: at(t, "2026-12-29 00:00"), End: at(t, "2026-12-29 00:00")},
		{Title: "late", Start: at(t, "2026-12-29 23:59"), End: at(t, "2026-12-30 01:00")},
		{Title: "tomorrow", Start: at(t, "2026-12-30 00:00"), End: at(t, "2026-12-30 01:00")},
	}
	var got []string
	for _, e := range eventsOn(events, at(t, "2026-12-29 15:00")) {
		got = append(got, e.Title)
	}
	want := []string{"holiday", "night shift", "reminder at midnight", "late"}
	if len(got) != len(want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
}

func TestMerge(t *testing.T) {
	standup := Event{UID: "standup", Title: "Standup", Start: at(t, "2026-12-29 09:00")}
	nextStandup := standup
	nextStandup.Start = at(t, "2026-12-30 09:00")
	holiday := Event{UID: "holiday", Title: "Holiday", AllDay: true, Start: at(t, "2026-12-29 00:00")}
	early := Event{UID: "run", Title: "Run", Start: at(t, "2026-12-29 06:00")}

	family, office := Calendar{ID: "family", Name: "Family"}, Calendar{ID: "office", Name: "Office"}

	merged := merge(map[string]Agenda{
		"work":     {[]Calendar{office, family}, []Event{standup, nextStandup, holiday}},
		"personal": {[]Calendar{family}, []Event{standup, early}},
	})
	if c := merged.Calendars; len(c) != 2 || c[0] != family || c[1] != office {
		t.Errorf("unexpected calendars %v", c)
	}
	got := merged.Events
	want := []string{"Holiday", "Run", "Standup", "Standup"}
	if len(got) != len(want) {
		t.Fatalf("got %d events, want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if got[i].Title != want[i] {
			t.Errorf("event %d is %q, want %q", i, got[i].Title, want[i])
		}
	}
}

func TestMergePrefersEditable(t *testing.T) {
	event := Event{UID: "x", Start: at(t, "2026-12-29 09:00")}
	own := event
	own.Editable = true
	merged := merge(map[string]Agenda{"a": {nil, []Event{event}}, "b": {nil, []Event{own}}, "c": {nil, []Event{event}}})
	if len(merged.Events) != 1 || !merged.Events[0].Editable {
		t.Errorf("got %+v", merged.Events)
	}
}

func TestPlaceDay(t *testing.T) {
	event := func(title, start, end string) Event {
		return Event{Title: title, Start: at(t, start), End: at(t, end)}
	}
	blocks := placeDay([]Event{
		event("night", "2026-12-28 22:00", "2026-12-29 06:00"),
		event("long", "2026-12-29 09:00", "2026-12-29 12:00"),
		event("first", "2026-12-29 09:00", "2026-12-29 10:00"),
		event("second", "2026-12-29 10:00", "2026-12-29 11:00"), // reuses the column of first
		event("alone", "2026-12-29 12:00", "2026-12-29 13:30"),
		event("short", "2026-12-29 15:00", "2026-12-29 15:10"),
		event("next", "2026-12-29 15:15", "2026-12-29 15:45"), // short is drawn until 15:30
		event("late", "2026-12-29 23:50", "2026-12-30 01:00"),
	}, at(t, "2026-12-29 14:00"), 0.5)

	want := []Block{
		{Event{Title: "night"}, 0, 6, 0, 1},
		{Event{Title: "long"}, 9, 12, 0, 2},
		{Event{Title: "first"}, 9, 10, 1, 2},
		{Event{Title: "second"}, 10, 11, 1, 2},
		{Event{Title: "alone"}, 12, 13.5, 0, 1},
		{Event{Title: "short"}, 15, 15.5, 0, 2},
		{Event{Title: "next"}, 15.25, 15.75, 1, 2},
		{Event{Title: "late"}, 23.5, 24, 0, 1},
	}
	if len(blocks) != len(want) {
		t.Fatalf("got %d blocks, want %d", len(blocks), len(want))
	}
	for i, got := range blocks {
		got.Event = Event{Title: got.Title}
		if got != want[i] {
			t.Errorf("got %+v, want %+v", got, want[i])
		}
	}
}
