package main

import (
	"image"
	"strings"
	"testing"
	"time"
)

// pressAt draws the screen and touches it.
func pressAt(t *testing.T, s *State, x, y int) {
	t.Helper()
	c := newCanvas()
	c.render(s)
	c.tap(image.Pt(x, y))
}

func typeText(s *State, text string) {
	for _, r := range text {
		s.key(r)
	}
}

func TestBrowse(t *testing.T) {
	s := sampleState(t, "en")
	today := s.today()
	s.key(keyRight)
	if want := today.AddDate(0, 0, 1); !s.Day.Equal(want) || !s.away() {
		t.Errorf("the next day is %s, want %s", s.Day, want)
	}
	s.key(keyLeft)
	if s.away() {
		t.Error("today counts as away")
	}
	s.key(keyLeft)
	s.key('t')
	if s.away() {
		t.Error("t does not lead back to today")
	}

	// The buttons in the heading of the day column, from right to left:
	// + at 952, › at 879, then ‹ at 815 or, when away, Today at 787 and ‹ at 695.
	pressAt(t, s, 879, 60)
	if want := today.AddDate(0, 0, 1); !s.day().Equal(want) {
		t.Errorf("› shows %s, want %s", s.day(), want)
	}
	pressAt(t, s, 787, 60)
	if s.away() {
		t.Error("the button does not lead back to today")
	}
	pressAt(t, s, 815, 60)
	if want := today.AddDate(0, 0, -1); !s.day().Equal(want) {
		t.Errorf("‹ shows %s, want %s", s.day(), want)
	}
	pressAt(t, s, 695, 60)
	if want := today.AddDate(0, 0, -2); !s.day().Equal(want) {
		t.Errorf("the second ‹ shows %s, want %s", s.day(), want)
	}
	pressAt(t, s, 952, 60)
	if s.Form == nil || !startOfDay(s.Form.start).Equal(s.day()) {
		t.Errorf("+ opened %+v", s.Form)
	}
	s.Form = nil

	s.show(today.AddDate(5, 0, 0))
	if want := today.AddDate(5, 0, 0); !s.day().Equal(want) {
		t.Errorf("browsed to %s, want %s", s.day(), want)
	}

	week := withColumns(t, sampleState(t, "en"), `[{"width":1,"parts":[{"type":"week"}]}]`)
	if got := week.firstDay(7); !got.Equal(today.AddDate(0, 0, -1)) { // Tuesday
		t.Errorf("the week starts on %s", got)
	}
}

func TestTapMonthDay(t *testing.T) {
	s := sampleState(t, "en")
	s.showMonth(-1) // from January, which is shown at the end of December
	// The last cell of December 2026 is Sunday, 3 January.
	pressAt(t, s, 1830, 980)
	if got := s.day().Format(time.DateOnly); got != "2027-01-03" {
		t.Errorf("the last cell shows %s", got)
	}
}

func TestTapGrid(t *testing.T) {
	s := sampleState(t, "en")
	c := newCanvas()
	c.render(s)
	// Find where the grid is through its two known events.
	hit := func(title string) image.Point {
		for y := 100; y < 1000; y += 3 {
			s.Form = nil
			c.render(s)
			c.tap(image.Pt(700, y))
			if s.Form != nil && s.Form.original != nil && s.Form.original.Title == title {
				return image.Pt(700, y)
			}
		}
		t.Fatalf("%q cannot be touched", title)
		return image.Point{}
	}
	run, dinner := hit("🏃🏽‍♀️ Morning run").Y, hit("Dinner with grandparents 👨‍👩‍👧 ❤️").Y // 6:30 and 19:00
	s.Form = nil
	c.render(s)
	c.tap(image.Pt(700, run+(dinner-run)*17/50)) // 10:45
	f := s.Form
	if f == nil || f.original != nil {
		t.Fatalf("an empty place opened %+v", f)
	}
	if got := f.start.Format("2006-01-02 15:04"); got != "2026-12-29 10:30" {
		t.Errorf("the new event starts at %s", got)
	}
	if f.end.Sub(f.start) != time.Hour {
		t.Errorf("the new event ends at %s", f.end)
	}
}

func TestAddEvent(t *testing.T) {
	s := sampleState(t, "en")
	s.key('n')
	if s.Form == nil || len(s.Form.calendars) != 3 { // not the holidays
		t.Fatalf("unexpected form %+v", s.Form)
	}
	s.key(keyEnter)
	if s.Form == nil || s.Form.message == "" || len(s.Outbox) != 0 {
		t.Error("an event without a title was accepted")
	}
	typeText(s, " Buy  milkk")
	s.key(keyBack)
	s.key(keyEnter)
	if s.Form != nil || len(s.Outbox) != 1 {
		t.Fatalf("nothing was saved: %+v", s.Form)
	}
	c := s.Outbox[0]
	if c.Action != createEvent || c.Event.Title != "Buy  milk" || c.Event.ID == "" || c.Event.Account != "personal" || c.Event.Calendar != "p" {
		t.Errorf("unexpected change %+v", c)
	}
	if got := c.Event.Start.Format("2006-01-02 15:04"); got != "2026-12-29 15:00" {
		t.Errorf("starts at %s", got)
	}
	if find(t, s, "Buy  milk").ID != c.Event.ID || len(s.Accounts["personal"].wake) != 1 || len(s.Accounts["work"].wake) != 0 {
		t.Error("the event is not shown or not sent")
	}
}

func TestEditEvent(t *testing.T) {
	s := sampleState(t, "en")
	run := find(t, s, "🏃🏽‍♀️ Morning run")

	s.openEvent(run)
	s.saveForm()
	if s.Form != nil || len(s.Outbox) != 0 {
		t.Error("saving without a change sends something")
	}

	s.openEvent(run)
	typeText(s, "!")
	s.saveForm()
	if c := s.Outbox[0]; c.Action != updateEvent || !c.Title || c.Time || c.Event.Title != "🏃🏽‍♀️ Morning run!" {
		t.Errorf("unexpected change %+v", c)
	}

	s.openEvent(find(t, s, "🏃🏽‍♀️ Morning run!"))
	s.Form.moveStart(s.Form.start.Add(time.Hour))
	s.saveForm()
	c := s.Outbox[1]
	if c.Title || !c.Time || c.Number != 2 || c.Event.Start.Format("15:04") != "07:30" || c.Event.End.Format("15:04") != "08:15" {
		t.Errorf("unexpected change %+v", c)
	}

	s.openEvent(find(t, s, "🏃🏽‍♀️ Morning run!"))
	s.Form.toggleAllDay()
	s.saveForm()
	if e := s.Outbox[2].Event; !e.AllDay || !e.Start.Equal(s.today()) || !e.End.Equal(s.today().AddDate(0, 0, 1)) {
		t.Errorf("unexpected all-day event %+v", e)
	}
	// Opening it again and saving must not make it longer.
	s.openEvent(find(t, s, "🏃🏽‍♀️ Morning run!"))
	s.saveForm()
	if len(s.Outbox) != 3 {
		t.Errorf("an unchanged all-day event was sent: %+v", s.Outbox[3])
	}

	s.openEvent(find(t, s, "🏃🏽‍♀️ Morning run!"))
	s.deleteForm()
	if s.Form == nil || len(s.Outbox) != 3 {
		t.Fatal("one touch deletes an event")
	}
	s.deleteForm()
	if s.Form != nil || s.Outbox[3].Action != deleteEvent {
		t.Error("the event was not deleted")
	}
	for _, e := range s.Agenda.Events {
		if e.ID == run.ID {
			t.Error("the deleted event is still shown")
		}
	}
}

func TestReadOnlyEvent(t *testing.T) {
	s := sampleState(t, "en")
	s.openEvent(find(t, s, "New Year's Day"))
	typeText(s, "changed")
	s.key(keyEnter)
	if s.Form != nil || len(s.Outbox) != 0 {
		t.Errorf("a holiday was changed: %+v", s.Outbox)
	}
}

func TestNoWritableCalendar(t *testing.T) {
	s := newState(sampleConfig(t, "en", ""), []*Account{{Name: "a"}}, nil)
	s.openNewToday()
	if s.Form != nil || s.Notice == "" {
		t.Error("the user is not told why there is no form")
	}
}

func TestFormTimes(t *testing.T) {
	f := &Form{start: at(t, "2026-12-29 09:00"), end: at(t, "2026-12-29 10:00")}
	f.moveEnd(at(t, "2026-12-29 08:00"))
	if got := f.end.Format("15:04"); got != "09:05" {
		t.Errorf("the end is %s, before or at the start", got)
	}
	f.moveStart(at(t, "2026-12-30 23:58"))
	if got := f.end.Format("2006-01-02 15:04"); got != "2026-12-31 00:03" {
		t.Errorf("the end did not follow the start: %s", got)
	}
	f.toggleAllDay()
	f.moveEnd(at(t, "2026-12-01 00:03"))
	if start, end := f.times(); !end.Equal(start.AddDate(0, 0, 1)) {
		t.Errorf("an all-day event from %s to %s", start, end)
	}
	f.toggleAllDay()
	if !f.end.After(f.start) {
		t.Errorf("from %s to %s", f.start, f.end)
	}
	for _, c := range []struct {
		from      string
		direction int
		want      string
	}{{"10:07", 1, "10:10"}, {"10:07", -1, "10:05"}, {"10:10", 1, "10:15"}, {"10:10", -1, "10:05"}, {"10:00", -1, "09:55"}} {
		if got := step(at(t, "2026-12-29 "+c.from), c.direction).Format("15:04"); got != c.want {
			t.Errorf("%s, %d gave %s, want %s", c.from, c.direction, got, c.want)
		}
	}
}

// TestFormButtons touches every place of the form and looks at what can happen.
func TestFormButtons(t *testing.T) {
	c := newCanvas()
	var typedText strings.Builder
	seen := map[string]bool{}
	s := sampleState(t, "en")
	s.openEvent(find(t, s, "🏃🏽‍♀️ Morning run"))
	form, before := s.Form, *s.Form
	c.render(s)
	for y := 35; y < 1050; y += 10 {
		for x := 305; x < 1620; x += 10 {
			s.Form = form
			*form = before
			c.tap(image.Pt(x, y))
			f := s.Form
			switch {
			case f == nil:
				seen["close"] = true
			case f.confirmDelete:
				seen["delete"] = true
			case f.allDay:
				seen["all day"] = true
			case f.shift != before.shift:
				seen["shift"] = true
			case f.title != before.title:
				typedText.WriteString(strings.TrimPrefix(f.title, before.title))
			case !f.start.Equal(before.start):
				seen["start "+f.start.Sub(before.start).String()] = true
			case !f.end.Equal(before.end):
				seen["end "+f.end.Sub(before.end).String()] = true
			}
			if s.day() != s.today() {
				t.Fatalf("a touch at %d, %d went through the form", x, y)
			}
		}
	}
	for _, want := range []string{
		"close", "delete", "all day", "shift",
		"start -168h0m0s", "start -24h0m0s", "start 24h0m0s", "start 168h0m0s", "start -1h0m0s", "start 1h0m0s", "start -5m0s", "start 5m0s",
		"end 24h0m0s", "end 168h0m0s", "end 1h0m0s", "end -5m0s", "end 5m0s",
	} {
		if !seen[want] {
			t.Errorf("no button does %q, only %v", want, seen)
		}
	}
	for _, letter := range strings.Join(keyboardRows, "") + " " {
		if !strings.ContainsRune(typedText.String(), letter) {
			t.Errorf("no key types %q", letter)
		}
	}
}
