package main

import (
	"strings"
	"testing"
	"time"
)

func TestHideCalendars(t *testing.T) {
	dir := t.TempDir()
	start := func() *State {
		store, err := openStore(dir)
		if err != nil {
			t.Fatal(err)
		}
		return newState(sampleConfig(t, "en", ""), []*Account{{Name: "a"}, {Name: "b"}}, store)
	}
	now := time.Now()
	// Both see the meeting; b shares the family calendar but has it unticked.
	s := start()
	s.setAgenda("a", Agenda{
		Calendars: []Calendar{{Account: "a", ID: "work", Writable: true}, {Account: "a", ID: "family"}, {Account: "a", ID: "extra", Unticked: true}},
		Events: []Event{
			{Account: "a", Calendar: "work", UID: "1", Title: "Meeting", Start: now, Editable: true},
			{Account: "a", Calendar: "family", UID: "2", Title: "Trip", Start: now.Add(time.Hour)},
		},
	}, nil)
	s.setAgenda("b", Agenda{
		Calendars: []Calendar{{Account: "b", ID: "own"}, {Account: "b", ID: "family", Unticked: true}},
		Events:    []Event{{Account: "b", Calendar: "own", UID: "1", Title: "Meeting", Start: now}},
	}, nil)

	expect := func(step, calendars, events string) {
		t.Helper()
		var ids, titles []string
		for _, c := range s.Agenda.Calendars {
			ids = append(ids, c.ID)
		}
		for _, e := range s.Agenda.Events {
			titles = append(titles, e.Calendar+":"+e.Title)
		}
		if got := strings.Join(ids, " "); got != calendars {
			t.Errorf("%s: calendars %q, want %q", step, got, calendars)
		}
		if got := strings.Join(titles, " "); got != events {
			t.Errorf("%s: events %q, want %q", step, got, events)
		}
	}
	expect("ticks of Google", "work family own", "work:Meeting family:Trip")
	if n := len(s.allCalendars()); n != 4 {
		t.Errorf("%d calendars to choose from, want 4", n)
	}

	s.toggleCalendar("work")
	expect("work hidden", "family own", "own:Meeting family:Trip")
	s.toggleCalendar("family")
	expect("family hidden", "own", "own:Meeting")
	if len(s.Accounts["a"].wake) != 0 {
		t.Error("hiding a calendar loads something")
	}
	s = start()
	expect("after a restart", "own", "own:Meeting")

	s.toggleCalendar("extra")
	if len(s.Accounts["a"].wake) != 1 || len(s.Accounts["b"].wake) != 0 {
		t.Error("the wrong accounts are loaded for a calendar that was hidden")
	}
	s.toggleCalendar("family")
	expect("shown again", "family extra own", "own:Meeting family:Trip")
}

func TestPicker(t *testing.T) {
	s := sampleState(t, "en")
	pressAt(t, s, 600, 1010) // the legend
	if s.Picker == nil || !s.away() {
		t.Fatal("the legend does not open the picker")
	}
	// Four calendars make a window from 368 to 712 with two rows.
	pressAt(t, s, 500, 480)
	if s.isShown("p") {
		t.Error("the first calendar is still shown")
	}
	pressAt(t, s, 500, 480)
	if !s.isShown("p") {
		t.Error("the first calendar does not come back")
	}
	pressAt(t, s, 1500, 650)
	if s.Picker != nil {
		t.Error("the button does not close the picker")
	}

	s.key('c')
	s.comeBack()
	if s.away() {
		t.Error("the picker stays open without input")
	}
	for _, id := range []string{"p", "f", "h", "w"} {
		s.toggleCalendar(id)
	}
	pressAt(t, s, 600, 1010)
	if s.Picker == nil {
		t.Error("the picker cannot be opened when all calendars are hidden")
	}
}
