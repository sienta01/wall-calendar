package main

import (
	"fmt"
	"image"
	"time"
)

// GoTo is the window to choose a date.
type GoTo struct{ day time.Time }

func (s *State) openGoTo() { s.GoTo = &GoTo{day: s.day()} }

// goTo shows the chosen date.
func (s *State) goTo(day time.Time) {
	s.GoTo = nil
	s.show(day)
}

// addMonths moves t by months. A day that the new month does not have becomes
// its last day.
func addMonths(t time.Time, months int) time.Time {
	month := time.Date(t.Year(), t.Month()+time.Month(months), 1, 0, 0, 0, 0, t.Location())
	last := month.AddDate(0, 1, -1).Day()
	return month.AddDate(0, 0, min(t.Day(), last)-1)
}

// renderGoTo draws the window: the year and the month on the left, the days on
// the right. Only its own buttons react.
func (c *Canvas) renderGoTo(s *State) {
	g := s.GoTo
	area := image.Rect(300, 230, 1620, 850)
	c.window(area)
	left, right, top := area.Min.X+40, area.Max.X-40, area.Min.Y+84
	c.text(style{bold, 34}, muted, left, area.Min.Y+54, s.Lang.GoToDate)

	const pitch, width = 68, 540
	step := func(x int, label string, months int) {
		c.button(image.Rect(x, top, x+80, top+60), label, false, func(image.Point) { g.day = clampDay(addMonths(g.day, months)) })
	}
	step(left, "«", -120)
	step(left+88, "‹", -12)
	c.textCenter(style{bold, 40}, bright, left+width/2, top+44, fmt.Sprint(g.day.Year()))
	step(left+width-168, "›", 12)
	step(left+width-80, "»", 120)
	for i, name := range s.Lang.ShortMonths {
		x, y := left+i%3*(width+8)/3, top+(i/3+1)*pitch+20
		move := i + 1 - int(g.day.Month())
		c.button(image.Rect(x, y, x+(width+8)/3-8, y+60), name, move == 0, func(image.Point) { g.day = addMonths(g.day, move) })
	}

	const cell = 92
	daysLeft := right - 7*cell + 8
	for i := range 7 {
		c.textCenter(style{regular, 23}, muted, daysLeft+i*cell+(cell-8)/2, top-14, s.Lang.ShortDays[(i+1)%7])
	}
	first, weeks := monthGrid(g.day)
	for i := range 7 * weeks {
		day := first.AddDate(0, 0, i)
		if day.Month() != g.day.Month() {
			continue
		}
		x, y := daysLeft+i%7*cell, top+i/7*pitch
		button := image.Rect(x, y, x+cell-8, y+60)
		c.button(button, fmt.Sprint(day.Day()), day.Equal(g.day), func(image.Point) { s.goTo(day) })
		if day.Equal(s.today()) && !day.Equal(g.day) {
			c.round(accent, float32(x+(cell-8)/2-14), float32(y+50), 28, 4, 2)
		}
	}

	y := area.Max.Y - 96
	c.button(image.Rect(left, y, left+220, y+64), s.Lang.Today, false, func(image.Point) { s.goTo(s.today()) })
	c.button(image.Rect(right-220, y, right, y+64), s.Lang.Close, false, func(image.Point) { s.GoTo = nil })
}

// monthHeader draws the title of a month and the buttons to browse.
func (c *Canvas) monthHeader(s *State, area image.Rectangle) {
	x, shown := area.Max.X, s.month()
	button := func(label string, do func()) image.Rectangle {
		b := image.Rect(x-56, area.Min.Y, x, area.Min.Y+52)
		c.button(b, label, false, func(image.Point) { do() })
		x -= 56 + 8
		return b
	}
	icon := button("", s.openGoTo).Min.Add(image.Pt(16, 14)) // a calendar sheet
	c.round(muted, float32(icon.X), float32(icon.Y), 24, 24, 4)
	c.rect(panel, icon.X+3, icon.Y+8, 18, 13)
	c.rect(muted, icon.X+12, icon.Y+13, 6, 5)
	x -= 10
	button("›", func() { s.showMonth(1) })
	button("‹", func() { s.showMonth(-1) })

	month, year := s.Lang.Months[shown.Month()-1], shown.Format(" 2006")
	st := c.shrink(style{bold, 44}, month+year, x-area.Min.X-14)
	end := c.text(st, bright, area.Min.X+6, area.Min.Y+42, month)
	c.text(style{regular, st.size}, muted, end, area.Min.Y+42, year)
}
