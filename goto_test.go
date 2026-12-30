package main

import (
	"context"
	"errors"
	"image"
	"io"
	"net/http"
	"testing"
	"time"
)

func TestAddMonths(t *testing.T) {
	for _, c := range []struct {
		from   string
		months int
		want   string
	}{
		{"2026-12-29", 1, "2027-01-29"}, {"2027-01-31", 1, "2027-02-28"}, {"2028-01-31", 1, "2028-02-29"},
		{"2027-01-31", -1, "2026-12-31"}, {"2026-03-31", -13, "2025-02-28"}, {"2026-12-29", 120, "2036-12-29"},
	} {
		if got := addMonths(at(t, c.from+" 00:00"), c.months).Format(time.DateOnly); got != c.want {
			t.Errorf("%s and %d months: got %s, want %s", c.from, c.months, got, c.want)
		}
	}
}

// TestMonthAtRest checks which month is shown while nobody browses.
func TestMonthAtRest(t *testing.T) {
	s := sampleState(t, "en")
	for now, want := range map[string]string{
		"2026-12-27 23:59": "2026-12", // Sunday, the week before January begins
		"2026-12-28 00:00": "2027-01",
		"2026-12-31 23:59": "2027-01",
		"2027-01-01 00:00": "2027-01",
		"2027-01-31 12:00": "2027-01", // Sunday, February has no day of this week
		"2026-03-31 12:00": "2026-04", // a day that April does not have
	} {
		s.Now = at(t, now)
		if got := s.month().Format("2006-01"); got != want {
			t.Errorf("%s: shows %s, want %s", now, got, want)
		}
	}
	s.Now = at(t, "2026-12-30 15:46")
	s.show(s.today().AddDate(0, 0, 1))
	if got := s.month().Month(); got != time.December {
		t.Errorf("browsing to 31 December shows %s", got)
	}
}

func TestMonthButtons(t *testing.T) {
	s := sampleState(t, "en")
	expect := func(want string) {
		t.Helper()
		if got := s.day().Format(time.DateOnly); got != want {
			t.Errorf("shows %s, want %s", got, want)
		}
	}
	// From right to left: the sheet at 1862, › at 1788, ‹ at 1724.
	// January is shown already.
	pressAt(t, s, 1788, 60)
	expect("2027-02-28")
	s.comeBack()
	pressAt(t, s, 1724, 60)
	expect("2026-12-29")
	if s.month().Month() != time.December || !s.away() {
		t.Error("‹ does not lead to the present month")
	}
	pressAt(t, s, 1788, 60)
	expect("2027-01-29")
	pressAt(t, s, 1724, 60)
	expect("2026-12-29")
	s.comeBack()
	if s.month().Month() != time.January || s.away() {
		t.Error("coming back does not show the next month")
	}
	pressAt(t, s, 1862, 60)
	if s.GoTo == nil || !s.away() {
		t.Fatal("the sheet does not open the window")
	}

	// Next year, then March, then the 17th, a Wednesday in the third row.
	pressAt(t, s, 340+540-168+40, 344)
	pressAt(t, s, 340+2*182+40, 344+88)
	if got := s.GoTo.day.Format(time.DateOnly); got != "2027-03-29" {
		t.Fatalf("chose %s", got)
	}
	pressAt(t, s, 1580-7*92+8+2*92+40, 314+2*68+30)
	expect("2027-03-17")
	if s.GoTo != nil {
		t.Error("the window stays open")
	}

	s.key('g')
	s.key(keyRight)
	s.key(keyEnter)
	expect("2027-03-18")
	s.key('g')
	pressAt(t, s, 400, 780) // Today
	expect("2026-12-29")
	s.key('g')
	s.key(keyEsc)
	if s.away() {
		t.Error("escape does not close the window")
	}
}

// TestFarMonth looks at a month that is not always loaded.
func TestFarMonth(t *testing.T) {
	now := time.Now()
	broken := false
	var asked []string
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"access_token":"access","token_type":"Bearer","expires_in":3600}`)
	})
	mux.HandleFunc("GET /users/me/calendarList", func(w http.ResponseWriter, r *http.Request) {
		if broken {
			http.Error(w, "test", http.StatusServiceUnavailable)
			return
		}
		io.WriteString(w, `{"items":[{"id":"me","primary":true,"selected":true,"accessRole":"owner"}]}`)
	})
	far := startOfDay(addMonths(now, 12))
	mux.HandleFunc("GET /calendars/me/events", func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Query().Get("timeMin"))
		io.WriteString(w, `{"items":[{"id":"1","iCalUID":"1","summary":"Next year","organizer":{"self":true},"start":{"date":"`+
			far.Format(time.DateOnly)+`"},"end":{"date":"`+far.AddDate(0, 0, 1).Format(time.DateOnly)+`"}}]}`)
	})
	account := fakeGoogle(t, mux)
	s := newState(sampleConfig(t, "en", ""), []*Account{account}, nil)
	s.setAgenda("test", Agenda{Calendars: []Calendar{{Account: "test", ID: "me", Writable: true}}}, nil)
	source := &s.Accounts["test"].Far
	sync := func() error {
		return syncFar(context.Background(), account, func(update func(*State)) { update(s) })
	}

	if err := sync(); err != nil || len(asked) != 0 || s.missing() != "" {
		t.Errorf("something was loaded although today is shown: %v, %q", err, asked)
	}
	for months := -1; months <= 3; months++ {
		if s.show(addMonths(now, months)); s.Far != nil {
			t.Errorf("%d months away is not always loaded", months)
		}
	}
	s.show(far)
	if len(source.wake) != 1 || s.missing() != s.Lang.LoadingCalendars {
		t.Errorf("far month: %d requests, the screen says %q", len(source.wake), s.missing())
	}
	broken = true
	if err := sync(); err == nil || s.missing() != s.Lang.NotLoaded {
		t.Errorf("after a failure (%v) the screen says %q", err, s.missing())
	}
	broken = false
	if err := sync(); err != nil || s.missing() != "" {
		t.Errorf("after loading (%v) the screen says %q", err, s.missing())
	}
	e := find(t, s, "Next year")

	// The neighbors are there too, the months behind them are not.
	<-source.wake
	s.show(addMonths(far, 1))
	if len(source.wake) != 0 || s.missing() != "" {
		t.Error("the next month was not loaded along")
	}
	s.show(far)

	// A change there must not make the event disappear, sent or not.
	moved := e
	moved.Start, moved.End = e.Start.AddDate(0, 0, 1), e.End.AddDate(0, 0, 1)
	s.queue(Change{Action: updateEvent, Event: moved, Time: true})
	if got := find(t, s, "Next year"); !got.Start.Equal(moved.Start) {
		t.Errorf("before sending it is at %s", got.Start)
	}
	s.finish(s.Outbox[0], nil)
	if got := find(t, s, "Next year"); !got.Start.Equal(moved.Start) {
		t.Errorf("after sending it is at %s", got.Start)
	}

	// A late answer for a month that is no longer shown is dropped.
	old := s.Far
	s.comeBack()
	s.setFar("test", old, []Event{e}, errors.New("late"))
	if s.Far != nil || len(s.Agenda.Events) != 0 || s.missing() != "" || source.Events != nil {
		t.Error("the far month is still in memory")
	}
}

// TestGoToButtons touches every place of the window in months of all lengths.
func TestGoToButtons(t *testing.T) {
	s, c := sampleState(t, "en"), newCanvas()
	for _, month := range []string{"2027-02-10 00:00", "2026-08-31 00:00"} { // four and six weeks
		days := map[int]bool{}
		start := at(t, month)
		s.GoTo = &GoTo{day: start}
		c.render(s)
		for y := 235; y < 850; y += 15 {
			for x := 305; x < 1620; x += 15 {
				s.GoTo, s.Day = &GoTo{day: start}, time.Time{}
				c.tap(image.Pt(x, y))
				if s.Day.Month() == start.Month() && s.Day.Year() == start.Year() {
					days[s.Day.Day()] = true
				}
			}
		}
		if want := addMonths(start, 1); len(days) != time.Date(want.Year(), want.Month(), 0, 0, 0, 0, 0, time.Local).Day() {
			t.Errorf("%s: only %d days can be chosen", month, len(days))
		}
	}
}
