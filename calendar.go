package main

import (
	"cmp"
	"image/color"
	"maps"
	"slices"
	"time"
)

// Event is one calendar entry. Google has already expanded recurring events,
// so every occurrence is an Event of its own.
type Event struct {
	Account  string
	Calendar string // the calendar's ID
	ID       string
	UID      string // the same in all calendars that have the event
	Title    string // exactly as in Google, see State.title
	Start    time.Time
	End      time.Time // exclusive
	AllDay   bool
	Color    color.RGBA
	Editable bool
	Repeats  bool
}

// Calendar is one entry of the legend.
type Calendar struct {
	Account  string
	ID       string
	Name     string
	Color    color.RGBA
	Writable bool
	Unticked bool // in Google Calendar, so hidden unless chosen here
}

// Agenda is what one account, or all of them together, contribute. That of an
// account lists its hidden calendars too, but not their events.
type Agenda struct {
	Calendars []Calendar
	Events    []Event
}

// Window is a time whose events are loaded.
type Window struct{ From, To time.Time }

func (w Window) contains(o Window) bool { return !o.From.Before(w.From) && !o.To.After(w.To) }

// monthsAround returns the month of t and some before and after it, with the
// days around them that month views and three days show.
func monthsAround(t time.Time, before, after int) Window {
	month := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
	from, _ := monthGrid(month.AddDate(0, -before, 0))
	first, weeks := monthGrid(month.AddDate(0, after, 0))
	return Window{from, first.AddDate(0, 0, 7*weeks+2)}
}

// alwaysLoaded is what is kept up to date and stored. Other months are loaded
// when someone looks at them.
func alwaysLoaded(now time.Time) Window { return monthsAround(now, 1, 3) }

func startOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// monthGrid returns the Monday that starts the month view of t and the number
// of weeks needed to show the whole month.
func monthGrid(t time.Time) (first time.Time, weeks int) {
	month := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
	lead := (int(month.Weekday()) + 6) % 7
	days := month.AddDate(0, 1, -1).Day()
	return month.AddDate(0, 0, -lead), (lead + days + 6) / 7
}

// merge joins all accounts, with the events in display order. A calendar or an
// event that several accounts can see, such as a shared calendar or a meeting
// both were invited to, is kept once, from an account that may change it.
func merge(byAccount map[string]Agenda) Agenda {
	type occurrence struct {
		uid   string
		start int64
	}
	seen, listed := map[occurrence]int{}, map[string]int{}
	var merged Agenda
	for _, account := range slices.Sorted(maps.Keys(byAccount)) {
		for _, c := range byAccount[account].Calendars {
			if i, known := listed[c.ID]; !known {
				listed[c.ID] = len(merged.Calendars)
				merged.Calendars = append(merged.Calendars, c)
			} else if c.Writable && !merged.Calendars[i].Writable {
				merged.Calendars[i] = c
			}
		}
		for _, e := range byAccount[account].Events {
			key := occurrence{e.UID, e.Start.Unix()}
			if i, known := seen[key]; !known {
				seen[key] = len(merged.Events)
				merged.Events = append(merged.Events, e)
			} else if e.Editable && !merged.Events[i].Editable {
				merged.Events[i] = e
			}
		}
	}
	slices.SortStableFunc(merged.Events, func(a, b Event) int {
		if a.AllDay != b.AllDay {
			if a.AllDay {
				return -1
			}
			return 1
		}
		return a.Start.Compare(b.Start)
	})
	return merged
}

// eventsOn returns the events that touch the day containing t.
func eventsOn(events []Event, t time.Time) []Event {
	day := startOfDay(t)
	next := day.AddDate(0, 0, 1)
	var found []Event
	for _, e := range events {
		startsToday := !e.Start.Before(day) && e.Start.Before(next)
		continues := e.Start.Before(day) && e.End.After(day)
		if startsToday || continues {
			found = append(found, e)
		}
	}
	return found
}

// Block is an event placed on the hour grid of one day.
type Block struct {
	Event
	From, To        float64 // hours since midnight, 0 to 24
	Column, Columns int     // events at the same time stand side by side
}

// placeDay arranges timed events on the day containing t. Every block is at
// least shortest hours long, so that its title fits.
func placeDay(events []Event, t time.Time, shortest float64) []Block {
	day := startOfDay(t)
	next := day.AddDate(0, 0, 1)
	hour := func(t time.Time) float64 {
		switch {
		case t.Before(day):
			return 0
		case !t.Before(next):
			return 24
		}
		return float64(t.Hour()) + float64(t.Minute())/60
	}
	blocks := make([]Block, 0, len(events))
	for _, e := range events {
		from := min(hour(e.Start), 24-shortest)
		blocks = append(blocks, Block{Event: e, From: from, To: max(hour(e.End), from+shortest)})
	}
	slices.SortStableFunc(blocks, func(a, b Block) int {
		return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(b.To, a.To)) // longest first
	})

	// A group is a run of blocks that overlap directly or through others. All
	// blocks of a group are equally wide.
	var columns []float64 // where each column of the group is free again
	group, groupEnd := 0, 0.0
	finish := func(end int) {
		for i := group; i < end; i++ {
			blocks[i].Columns = len(columns)
		}
		group, columns = end, nil
	}
	for i := range blocks {
		b := &blocks[i]
		if b.From >= groupEnd {
			finish(i)
		}
		b.Column = slices.IndexFunc(columns, func(free float64) bool { return free <= b.From })
		if b.Column < 0 {
			b.Column = len(columns)
			columns = append(columns, 0)
		}
		columns[b.Column] = b.To
		groupEnd = max(groupEnd, b.To)
	}
	finish(len(blocks))
	return blocks
}
