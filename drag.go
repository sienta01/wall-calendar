package main

import (
	"image"
	"image/draw"
	"math"
	"time"
)

// drop is a day on the screen that events can be moved to.
type drop struct {
	area image.Rectangle
	day  time.Time
	top  int     // where the hours start
	hour float64 // height of an hour, 0 in a month
}

// moment is a place in a calendar. Hours are negative where there are none.
type moment struct {
	day   time.Time
	hours float64
}

func (d drop) moment(at image.Point) moment {
	if d.hour == 0 || at.Y < d.top {
		return moment{d.day, -1}
	}
	return moment{d.day, float64(at.Y-d.top) / d.hour}
}

// Drag is an event that is held with a finger or the mouse.
type Drag struct {
	event  Event
	tap    func(image.Point) // for a release without movement
	from   image.Point
	grab   moment
	moving bool
	to     Event           // where it would be now
	ghost  image.Rectangle // the frame around that place, empty if there is none
}

// moveEvent returns e after it was dragged from one moment to another. Times
// jump by quarters of an hour; without a change of the hour they stay exact.
func moveEvent(e Event, from, to moment) Event {
	days := int(math.Round(to.day.Sub(from.day).Hours() / 24))
	start := e.Start.AddDate(0, 0, days)
	if e.AllDay {
		e.Start, e.End = start, e.End.AddDate(0, 0, days)
		return e
	}
	quarters := math.Round((to.hours - from.hours) * 4)
	if from.hours >= 0 && to.hours >= 0 && quarters != 0 {
		quarters += math.Round(float64(start.Hour()*60+start.Minute()) / 15)
		if startOfDay(e.Start).Equal(from.day) {
			quarters = min(max(quarters, 0), 24*4-1) // stays in the day it is dropped on
		}
		start = time.Date(start.Year(), start.Month(), start.Day(), 0, int(quarters)*15, 0, 0, start.Location())
	}
	e.Start, e.End = start, start.Add(e.End.Sub(e.Start))
	return e
}

func (c *Canvas) dropAt(at image.Point) (drop, bool) {
	for _, d := range c.drops {
		if at.In(d.area) {
			return d, true
		}
	}
	return drop{}, false
}

// press reacts to a finger or a mouse button going down. Events that can be
// moved wait for the release, everything else is a tap at once.
func (c *Canvas) press(at image.Point) {
	c.drag = nil
	h := c.hitAt(at)
	if h == nil {
		return
	}
	if d, ok := c.dropAt(at); ok && h.event != nil && h.event.Editable {
		c.drag = &Drag{event: *h.event, tap: h.do, from: at, grab: d.moment(at)}
		return
	}
	h.do(at)
}

// dragTo follows the finger or the mouse.
func (c *Canvas) dragTo(at image.Point) {
	const jitter = 12 // a finger never holds still
	d := c.drag
	if d == nil {
		return
	}
	if by := at.Sub(d.from); !d.moving && max(by.X, -by.X, by.Y, -by.Y) < jitter {
		return
	}
	d.moving, d.ghost = true, image.Rectangle{}
	target, ok := c.dropAt(at)
	if !ok {
		return
	}
	to := target.moment(at)
	d.to, d.ghost = moveEvent(d.event, d.grab, to), target.area
	if to.hours >= 0 && !d.event.AllDay {
		y := func(t time.Time) int { return target.top + int(t.Sub(target.day).Hours()*target.hour) }
		d.ghost.Min.Y = max(y(d.to.Start), target.top)
		d.ghost.Max.Y = min(max(y(d.to.End), d.ghost.Min.Y+24), target.area.Max.Y)
		d.ghost.Min.Y = min(d.ghost.Min.Y, d.ghost.Max.Y-24)
	}
}

// release drops the event, or taps it if it was not moved.
func (c *Canvas) release(s *State) {
	d := c.drag
	c.drag = nil
	switch {
	case d == nil:
	case !d.moving:
		d.tap(d.from)
	case !d.ghost.Empty() && !d.to.Start.Equal(d.event.Start):
		s.queue(Change{Action: updateEvent, Event: d.to, Time: true})
	}
}

// ghost returns the frame that shows where a dragged event would go.
func (c *Canvas) ghost() image.Rectangle {
	if c.drag == nil {
		return image.Rectangle{}
	}
	return c.drag.ghost
}

// withGhost returns a part of the picture with that frame. The picture itself
// stays without it. The part can reach beyond the picture.
func (c *Canvas) withGhost(area image.Rectangle) *Canvas {
	part := &Canvas{RGBA: image.NewRGBA(area), faces: c.faces, emojis: c.emojis}
	draw.Draw(part.RGBA, area, c.RGBA, area.Min, draw.Src)
	g := c.ghost()
	if !g.Overlaps(area) {
		return part
	}
	const line = 3
	x, y, w, h := g.Min.X, g.Min.Y, g.Dx(), g.Dy()
	part.rect(accent, x, y, w, line)
	part.rect(accent, x, g.Max.Y-line, w, line)
	part.rect(accent, x, y, line, h)
	part.rect(accent, g.Max.X-line, y, line, h)
	if !c.drag.event.AllDay {
		st, label := style{bold, 18}, c.drag.to.Start.Format("15:04")
		part.rect(accent, x, y, c.width(st, label)+14, 24)
		part.text(st, background, x+7, y+18, label)
	}
	return part
}
