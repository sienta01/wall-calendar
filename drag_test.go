package main

import (
	"image"
	"testing"
	"time"
)

func TestMoveEvent(t *testing.T) {
	day := func(s string) time.Time { return at(t, s+" 00:00") }
	const layout = "2006-01-02 15:04"
	for _, c := range []struct {
		name       string
		start, end string
		allDay     bool
		from, to   moment
		want       string // start and end
	}{
		{"later", "2026-12-29 09:00", "2026-12-29 10:30", false, moment{day("2026-12-29"), 9.5}, moment{day("2026-12-29"), 11.55}, "2026-12-29 11:00 2026-12-29 12:30"},
		{"to a quarter", "2026-12-29 09:10", "2026-12-29 09:40", false, moment{day("2026-12-29"), 9.2}, moment{day("2026-12-29"), 9.5}, "2026-12-29 09:30 2026-12-29 10:00"},
		{"nearly nowhere", "2026-12-29 09:10", "2026-12-29 09:40", false, moment{day("2026-12-29"), 9.2}, moment{day("2026-12-29"), 9.3}, "2026-12-29 09:10 2026-12-29 09:40"},
		{"another day and hour", "2026-12-29 09:00", "2026-12-29 10:00", false, moment{day("2026-12-29"), 9}, moment{day("2027-01-01"), 8}, "2027-01-01 08:00 2027-01-01 09:00"},
		{"into the month", "2026-12-29 09:10", "2026-12-29 10:00", false, moment{day("2026-12-29"), 9.2}, moment{day("2026-12-01"), -1}, "2026-12-01 09:10 2026-12-01 10:00"},
		{"above midnight", "2026-12-29 01:00", "2026-12-29 02:00", false, moment{day("2026-12-29"), 1.9}, moment{day("2026-12-29"), 0}, "2026-12-29 00:00 2026-12-29 01:00"},
		{"below midnight", "2026-12-29 20:00", "2026-12-30 02:00", false, moment{day("2026-12-29"), 20}, moment{day("2026-12-29"), 24}, "2026-12-29 23:45 2026-12-30 05:45"},
		{"by its second day", "2026-12-28 20:00", "2026-12-29 05:00", false, moment{day("2026-12-29"), 4}, moment{day("2026-12-29"), 5}, "2026-12-28 21:00 2026-12-29 06:00"},
		{"all day", "2026-12-29 00:00", "2026-12-31 00:00", true, moment{day("2026-12-30"), -1}, moment{day("2027-01-02"), 7}, "2027-01-01 00:00 2027-01-03 00:00"},
	} {
		e := moveEvent(Event{Start: at(t, c.start), End: at(t, c.end), AllDay: c.allDay}, c.from, c.to)
		if got := e.Start.Format(layout) + " " + e.End.Format(layout); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

// eventArea finds an event on the screen, in the hours or in the month.
func eventArea(t *testing.T, c *Canvas, title string, month bool) image.Point {
	t.Helper()
	for _, h := range c.hits {
		if h.event != nil && h.event.Title == title && (h.area.Min.X > 1000) == month {
			return h.area.Min.Add(image.Pt(20, 6))
		}
	}
	t.Fatalf("%q is not on the screen", title)
	return image.Point{}
}

func TestDrag(t *testing.T) {
	const title = "🏃🏽‍♀️ Morning run"
	const cellWidth = 121 // of the month
	var s *State
	c := newCanvas()
	drag := func(month bool, by ...image.Point) {
		t.Helper()
		s = sampleState(t, "en")
		c.render(s)
		from := eventArea(t, c, title, month)
		c.press(from)
		if s.Form != nil {
			t.Fatal("the press opened the event")
		}
		for _, p := range by {
			c.dragTo(from.Add(p))
		}
		c.release(s)
	}
	expect := func(name, want string) {
		t.Helper()
		if len(s.Outbox) != 1 {
			t.Errorf("%s: %d changes", name, len(s.Outbox))
			return
		}
		change := s.Outbox[0]
		if got := change.Event.Start.Format("2006-01-02 15:04"); got != want || !change.Time || change.Title || change.Action != updateEvent {
			t.Errorf("%s: got %s, want %s: %+v", name, got, want, change)
		}
		if e := find(t, s, title); e.End.Sub(e.Start) != 45*time.Minute {
			t.Errorf("%s: it now takes %s", name, e.End.Sub(e.Start))
		}
	}

	drag(false)
	if s.Form == nil || len(s.Outbox) != 0 {
		t.Error("a tap does not open the event")
	}
	drag(false, image.Pt(5, -8))
	if s.Form == nil || len(s.Outbox) != 0 {
		t.Error("a trembling finger does not open the event")
	}

	var hour int
	for _, d := range c.drops {
		if d.hour > 0 {
			hour = int(d.hour*4 + 0.5)
		}
	}
	drag(false, image.Pt(0, 30), image.Pt(0, hour)) // four hours
	expect("in the hours", "2026-12-29 10:30")
	drag(false, image.Pt(0, 200), image.Pt(0, 0))
	if len(s.Outbox) != 0 || s.Form != nil {
		t.Error("bringing the event back changes something")
	}
	drag(false, image.Pt(0, 200), image.Pt(-450, 0))
	if len(s.Outbox) != 0 || s.Form != nil {
		t.Error("letting go outside the days changes something")
	}
	drag(true, image.Pt(cellWidth, 0))
	expect("in the month", "2026-12-30 06:30")

	// From the hours to a day of the month.
	s = sampleState(t, "en")
	c.render(s)
	c.press(eventArea(t, c, title, false))
	c.dragTo(image.Pt(1100, 200))
	c.release(s)
	expect("from the hours into the month", "2026-12-28 06:30")

	// Events of others open at once and stay where they are.
	s = sampleState(t, "en")
	c.render(s)
	for _, h := range c.hits {
		if h.event != nil && h.event.Title == "New Year's Day" {
			c.press(h.area.Min)
		}
	}
	if c.drag != nil {
		t.Error("a holiday can be dragged")
	}
}

func TestSyncNow(t *testing.T) {
	s := sampleState(t, "en")
	s.key('r')
	for name, account := range s.Accounts {
		if len(account.wake) != 1 {
			t.Errorf("%s is not loaded", name)
		}
	}
	for _, weather := range s.Weather {
		if len(weather.wake) != 1 {
			t.Error("the weather is not loaded")
		}
	}
	if !s.syncing() {
		t.Error("the screen does not say that it loads")
	}
	s.setAgenda("work", Agenda{}, nil)
	s.setAgenda("personal", Agenda{}, nil)
	if s.syncing() {
		t.Error("it still seems to load")
	}
	pressAt(t, s, 60, 1058)
	if !s.syncing() {
		t.Error("touching the sync time does nothing")
	}
}
