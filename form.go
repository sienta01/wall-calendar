package main

import (
	"fmt"
	"image"
	"strings"
	"time"
)

// Form is the window for a new or an existing event.
type Form struct {
	original  *Event // nil for a new event
	calendars []Calendar
	calendar  int // index in calendars

	title  string
	allDay bool
	// End is the last day of all-day events. Both keep a time of day for them,
	// so that switching all-day off gives a sensible time.
	start, end time.Time

	shift         bool // of the keyboard on the screen
	confirmDelete bool
	message       string
}

const formStep = 5 * time.Minute

// openNew starts an event at the given time.
func (s *State) openNew(start time.Time) {
	var calendars []Calendar
	for _, c := range s.Agenda.Calendars {
		if c.Writable {
			calendars = append(calendars, c)
		}
	}
	if len(calendars) == 0 {
		s.Notice = s.Lang.NoWritableCalendar
		return
	}
	s.Form = &Form{calendars: calendars, start: start, end: start.Add(time.Hour), shift: true}
}

// openNewToday starts an event on the day that is shown, at the next full hour.
func (s *State) openNewToday() {
	day := s.day()
	hour := min(s.Now.Hour()+1, 23)
	s.openNew(time.Date(day.Year(), day.Month(), day.Day(), hour, 0, 0, 0, day.Location()))
}

func (s *State) openEvent(e Event) {
	f := &Form{original: &e, title: e.Title, allDay: e.AllDay, start: e.Start, end: e.End}
	if e.AllDay {
		last := e.End.AddDate(0, 0, -1)
		f.start = time.Date(e.Start.Year(), e.Start.Month(), e.Start.Day(), 9, 0, 0, 0, e.Start.Location())
		f.end = time.Date(last.Year(), last.Month(), last.Day(), 10, 0, 0, 0, last.Location())
	}
	for _, c := range s.Agenda.Calendars {
		if c.ID == e.Calendar {
			f.calendars = []Calendar{c}
		}
	}
	s.Form = f
}

func (f *Form) readOnly() bool { return f.original != nil && !f.original.Editable }

// moveStart shifts the event, so its length stays the same.
func (f *Form) moveStart(to time.Time) {
	f.end = f.end.Add(to.Sub(f.start))
	f.start = to
	f.message = ""
}

// moveEnd keeps the end after the start.
func (f *Form) moveEnd(to time.Time) {
	f.end = to
	f.message = ""
	switch {
	case f.allDay && startOfDay(to).Before(startOfDay(f.start)):
		f.end = time.Date(f.start.Year(), f.start.Month(), f.start.Day(), to.Hour(), to.Minute(), 0, 0, to.Location())
	case !f.allDay && !to.After(f.start):
		f.end = f.start.Add(formStep)
	}
}

func (f *Form) toggleAllDay() {
	f.allDay = !f.allDay
	if !f.allDay && !f.end.After(f.start) {
		f.end = f.start.Add(time.Hour)
	}
}

// step moves t to the next or previous multiple of formStep.
func step(t time.Time, direction int) time.Time {
	if direction > 0 {
		return t.Truncate(formStep).Add(formStep)
	}
	return t.Add(-time.Nanosecond).Truncate(formStep)
}

func (f *Form) key(r rune) {
	f.message, f.confirmDelete = "", false
	if r == keyBack {
		last := 0
		for i := 0; i < len(f.title); {
			last = i
			size, _ := nextSymbol(f.title[i:])
			i += size
		}
		f.title = f.title[:last]
		return
	}
	if r >= ' ' && len(f.title) < 500 {
		f.title += string(r)
		f.shift = false
	}
}

// times returns the start and the exclusive end as an Event has them.
func (f *Form) times() (start, end time.Time) {
	if f.allDay {
		return startOfDay(f.start), startOfDay(f.end).AddDate(0, 0, 1)
	}
	return f.start, f.end
}

func (s *State) saveForm() {
	f := s.Form
	if f.readOnly() {
		s.Form = nil
		return
	}
	title := strings.TrimSpace(f.title)
	start, end := f.times()
	c := Change{Action: createEvent, Title: true, Time: true}
	if f.original == nil {
		calendar := f.calendars[f.calendar]
		id := newEventID()
		c.Event = Event{
			Account: calendar.Account, Calendar: calendar.ID, ID: id, UID: id + "@google.com",
			Color: calendar.Color, Editable: true,
		}
	} else {
		c.Action, c.Event = updateEvent, *f.original
		c.Title = title != strings.TrimSpace(c.Event.Title)
		c.Time = f.allDay != c.Event.AllDay || !start.Equal(c.Event.Start) || !end.Equal(c.Event.End)
	}
	if c.Title && title == "" {
		f.message = s.Lang.TitleMissing
		return
	}
	if c.Title {
		c.Event.Title = title
	}
	c.Event.AllDay, c.Event.Start, c.Event.End = f.allDay, start, end
	s.Form = nil
	if c.Title || c.Time {
		s.queue(c)
	}
}

func (s *State) deleteForm() {
	if !s.Form.confirmDelete {
		s.Form.confirmDelete = true
		return
	}
	event := *s.Form.original
	s.Form = nil
	s.queue(Change{Action: deleteEvent, Event: event})
}

var keyboardRows = []string{"1234567890", "qwertyuiop", "asdfghjkl'", "zxcvbnm,.-", "/:&+()"}

// renderForm draws the window over the calendar. Only its own buttons react.
func (c *Canvas) renderForm(s *State) {
	f := s.Form
	window := image.Rect(300, 30, 1620, 1050)
	if f.readOnly() {
		window = image.Rect(300, 220, 1620, 640)
	}
	c.window(window)
	left, right, y := window.Min.X+40, window.Max.X-40, window.Min.Y

	heading := s.Lang.NewEvent
	if f.readOnly() {
		heading = s.Lang.EventDetails
	} else if f.original != nil {
		heading = s.Lang.EditEvent
	}
	c.text(style{bold, 34}, muted, left, y+54, heading)
	if len(f.calendars) > 0 {
		c.formCalendar(f, right, y+16)
	}

	y += 84
	st := style{regular, 34}
	if f.readOnly() {
		c.text(style{bold, 40}, bright, left, y+48, c.fit(style{bold, 40}, s.title(*f.original), right-left))
		c.text(st, bright, left, y+120, s.formTimes())
		c.text(style{regular, 26}, muted, left, y+180, s.Lang.ReadOnly)
		c.button(image.Rect(right-220, window.Max.Y-96, right, window.Max.Y-32), s.Lang.Close, false, func(image.Point) { s.Form = nil })
		return
	}

	c.round(panel, float32(left), float32(y), float32(right-left), 72, 8)
	if text := printable(f.title); text == "" && !strings.HasSuffix(f.title, " ") {
		c.text(st, faint, left+30, y+48, s.Lang.TitleHint)
		c.rect(accent, left+20, y+16, 3, 40)
	} else {
		// The end is what is being typed, so a long title loses its beginning.
		if strings.HasSuffix(f.title, " ") {
			text += " "
		}
		for c.width(st, text) > right-left-50 {
			size, _ := nextSymbol(text)
			text = text[size:]
		}
		end := c.text(st, bright, left+20, y+48, text)
		c.rect(accent, end+3, y+16, 3, 40)
	}

	y += 92
	c.formMoment(s, s.Lang.Starts, f.start, left, y, f.moveStart)
	c.toggle(image.Rect(right-176, y, right, y+64), s.Lang.AllDay, f.allDay, func(image.Point) { f.toggleAllDay() })
	y += 80
	c.formMoment(s, s.Lang.Ends, f.end, left, y, f.moveEnd)

	y += 84
	note, color := "", muted
	if f.original != nil && f.original.Repeats {
		note = s.Lang.OnlyThisDate
	}
	if f.message != "" {
		note, color = f.message, accent
	}
	c.text(style{regular, 26}, color, left, y+24, note)

	y += 44
	if f.original != nil {
		label := s.Lang.Delete
		if f.confirmDelete {
			label = s.Lang.ConfirmDelete
		}
		c.button(image.Rect(left, y, left+260, y+68), label, f.confirmDelete, func(image.Point) { s.deleteForm() })
	}
	c.button(image.Rect(right-500, y, right-260, y+68), s.Lang.Cancel, false, func(image.Point) { s.Form = nil })
	c.button(image.Rect(right-240, y, right, y+68), s.Lang.Save, true, func(image.Point) { s.saveForm() })

	y += 96
	c.keyboard(f, image.Rect(left, y, right, window.Max.Y-24))
}

func (s *State) formTimes() string {
	f := s.Form
	day := func(t time.Time) string { return s.Lang.date(t) }
	sameDay := startOfDay(f.start).Equal(startOfDay(f.end))
	switch {
	case f.allDay && sameDay:
		return day(f.start)
	case f.allDay:
		return day(f.start) + " – " + day(f.end)
	case sameDay:
		return day(f.start) + ", " + f.start.Format("15:04") + " – " + f.end.Format("15:04")
	}
	return day(f.start) + " " + f.start.Format("15:04") + " – " + day(f.end) + " " + f.end.Format("15:04")
}

// formCalendar shows the calendar, with arrows if there is a choice.
func (c *Canvas) formCalendar(f *Form, right, y int) {
	calendar, st := f.calendars[f.calendar], style{regular, 28}
	x := right - 460
	if n := len(f.calendars); n > 1 {
		c.button(image.Rect(x, y, x+56, y+52), "‹", false, func(image.Point) { f.calendar = (f.calendar + n - 1) % n })
		c.button(image.Rect(right-56, y, right, y+52), "›", false, func(image.Point) { f.calendar = (f.calendar + 1) % n })
	}
	name := c.fit(st, calendar.Name, 460-2*56-60)
	middle := x + 230 + 16
	c.textCenter(st, bright, middle, y+36, name)
	c.round(calendar.Color, float32(middle-c.width(st, name)/2)-34, float32(y)+16, 22, 22, 6)
}

// formMoment draws a date and a time with buttons to change them.
func (c *Canvas) formMoment(s *State, label string, t time.Time, left, y int, set func(time.Time)) {
	const height = 64
	c.text(style{regular, 28}, muted, left, y+42, label)
	x := left + 130
	arrow := func(text string, to time.Time) {
		c.button(image.Rect(x, y, x+60, y+height), text, false, func(image.Point) { set(to) })
		x += 60
	}
	value := func(width int, text string) {
		c.textCenter(style{regular, 32}, bright, x+width/2, y+43, text)
		x += width
	}
	arrow("«", t.AddDate(0, 0, -7))
	x += 6
	arrow("‹", t.AddDate(0, 0, -1))
	value(260, fmt.Sprintf("%s, %s %d", s.Lang.ShortDays[t.Weekday()], s.Lang.shortDate(t), t.Year()))
	arrow("›", t.AddDate(0, 0, 1))
	x += 6
	arrow("»", t.AddDate(0, 0, 7))
	if s.Form.allDay {
		return
	}
	x += 40
	arrow("‹", t.Add(-time.Hour))
	value(58, t.Format("15"))
	arrow("›", t.Add(time.Hour))
	value(16, ":")
	arrow("‹", step(t, -1))
	value(58, t.Format("04"))
	arrow("›", step(t, 1))
}

func (c *Canvas) keyboard(f *Form, area image.Rectangle) {
	const gap = 8
	height := (area.Dy() - (len(keyboardRows)-1)*gap) / len(keyboardRows)
	width := (area.Dx() - 11*gap) / 12
	for row, letters := range keyboardRows {
		y := area.Min.Y + row*(height+gap)
		x := area.Min.X
		key := func(units int, label string, on bool, press func()) {
			w := units*width + (units-1)*gap
			c.button(image.Rect(x, y, x+w, y+height), label, on, func(image.Point) { press() })
			x += w + gap
		}
		shift := func() { key(2, "↑", f.shift, func() { f.shift = !f.shift }) }
		if row == 3 {
			shift()
		}
		if row == 4 {
			for _, r := range letters[:3] {
				key(1, string(r), false, func() { f.key(r) })
			}
			key(6, "", false, func() { f.key(' ') })
			for _, r := range letters[3:] {
				key(1, string(r), false, func() { f.key(r) })
			}
			continue
		}
		for _, r := range letters {
			if f.shift && r >= 'a' && r <= 'z' {
				r += 'A' - 'a'
			}
			key(1, string(r), false, func() { f.key(r) })
		}
		if row == 0 {
			key(2, "←", false, func() { f.key(keyBack) })
		}
	}
}
