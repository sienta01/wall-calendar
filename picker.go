package main

import (
	"fmt"
	"image"
	"maps"
	"slices"
)

// Choices are the calendars that were shown or hidden on this screen, by ID.
// They win over the ticks in Google Calendar, which decide about all others.
type Choices map[string]bool

const choicesFile = "calendars"

func (ch Choices) shows(c Calendar) bool {
	if show, chosen := ch[c.ID]; chosen {
		return show
	}
	return !c.Unticked
}

// visible leaves out the hidden calendars and their events.
func (ch Choices) visible(a Agenda) Agenda {
	hidden := map[string]bool{}
	var shown Agenda
	for _, c := range a.Calendars {
		if ch.shows(c) {
			shown.Calendars = append(shown.Calendars, c)
		} else {
			hidden[c.ID] = true
		}
	}
	shown.Events = a.Events
	if len(hidden) > 0 {
		shown.Events = slices.DeleteFunc(slices.Clone(a.Events), func(e Event) bool { return hidden[e.Calendar] })
	}
	return shown
}

// Picker is the window to show and hide calendars.
type Picker struct{ page int }

// allCalendars lists the calendars of all accounts, also the hidden ones.
func (s *State) allCalendars() []Calendar {
	agendas := map[string]Agenda{}
	for name, account := range s.Accounts {
		agendas[name] = Agenda{Calendars: account.Agenda.Calendars}
	}
	return merge(agendas).Calendars
}

// isShown looks at the result, because accounts that share a calendar can have
// different ticks for it.
func (s *State) isShown(calendar string) bool {
	return slices.ContainsFunc(s.Agenda.Calendars, func(c Calendar) bool { return c.ID == calendar })
}

func (s *State) openPicker() {
	if len(s.allCalendars()) > 0 {
		s.Picker = &Picker{}
	}
}

func (s *State) toggleCalendar(id string) {
	show := !s.isShown(id)
	s.Choices = maps.Clone(s.Choices) // a download may be reading the old one
	if s.Choices == nil {
		s.Choices = Choices{}
	}
	s.Choices[id] = show
	s.save(choicesFile, s.Choices)
	s.update()
	if !show {
		return
	}
	for _, account := range s.Accounts { // events of hidden calendars are not loaded
		if slices.ContainsFunc(account.Agenda.Calendars, func(c Calendar) bool { return c.ID == id }) {
			account.refresh()
			account.Far.refresh()
		}
	}
}

// renderPicker draws the window over the calendar. Only its own buttons react.
func (c *Canvas) renderPicker(s *State) {
	const perRow, maxRows, pitch, width = 2, 10, 76, 1320
	calendars := s.allCalendars()
	pages := max((len(calendars)+perRow*maxRows-1)/(perRow*maxRows), 1)
	page := min(s.Picker.page, pages-1)
	rows := min((len(calendars)+perRow-1)/perRow, maxRows)

	height := 84 + rows*pitch + 108
	area := image.Rect(0, 0, width, height).Add(image.Pt((screenWidth-width)/2, (screenHeight-height)/2))
	c.window(area)
	left, right, top := area.Min.X+40, area.Max.X-40, area.Min.Y+84
	c.text(style{bold, 34}, muted, left, area.Min.Y+54, s.Lang.Calendars)

	const gap = 16
	column := (right - left + gap) / perRow
	first := page * perRow * maxRows
	for i, calendar := range calendars[first:min(first+perRow*maxRows, len(calendars))] {
		x, y := left+i%perRow*column, top+i/perRow*pitch
		end := x + column - gap
		c.toggle(image.Rect(x, y, end, y+pitch-12), "", s.isShown(calendar.ID), func(image.Point) { s.toggleCalendar(calendar.ID) })
		c.round(calendar.Color, float32(x)+66, float32(y)+21, 22, 22, 6)
		nameEnd := end - 18
		if len(s.Accounts) > 1 && calendar.Name != calendar.Account {
			small := style{regular, 20}
			account := c.fit(small, calendar.Account, 150)
			c.textRight(small, faint, nameEnd, y+40, account)
			nameEnd -= c.width(small, account) + 14
		}
		st := style{regular, 28}
		c.text(st, bright, x+102, y+42, c.fit(st, calendar.Name, nameEnd-x-102))
	}

	y := area.Max.Y - 96
	if pages > 1 {
		turn := func(by int) func(image.Point) {
			return func(image.Point) { s.Picker.page = (page + by + pages) % pages }
		}
		c.button(image.Rect(left, y, left+64, y+64), "‹", false, turn(-1))
		c.textCenter(style{regular, 26}, muted, left+114, y+42, fmt.Sprintf("%d / %d", page+1, pages))
		c.button(image.Rect(left+164, y, left+228, y+64), "›", false, turn(1))
	}
	c.button(image.Rect(right-220, y, right, y+64), s.Lang.Close, false, func(image.Point) { s.Picker = nil })
}
