package main

import (
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"time"
)

// Source is something that is loaded from the internet at intervals.
type Source struct {
	Updated time.Time     // last success
	Err     error         // result of the latest try
	Loading bool          // the user asked for new data
	wake    chan struct{} // makes the next update happen now
}

func newSource() Source { return Source{wake: make(chan struct{}, 1)} }

func (s *Source) record(err error) {
	s.Err, s.Loading = err, false
	if err == nil {
		s.Updated = time.Now()
	}
}

// refresh asks for an update without waiting for it.
func (s *Source) refresh() {
	select {
	case s.wake <- struct{}{}:
	default: // already asked
	}
}

type AccountState struct {
	Source
	Loaded bool   // Agenda is from Google or from disk
	Agenda Agenda // without the changes in the outbox
	Far    FarEvents
}

// FarEvents are those in the window State.Far. They are not stored.
type FarEvents struct {
	Source
	Loaded bool
	Events []Event
}

type WeatherState struct {
	Source
	Weather *Weather
}

// State is everything on the screen. Only the main loop touches it.
type State struct {
	Now      time.Time
	Day      time.Time // the day the user browsed to, zero for today
	Far      *Window   // loaded in addition, nil if Day does not need it
	Lang     *Language
	Columns  []Column
	Accounts map[string]*AccountState
	Agenda   Agenda // of all accounts, with the changes in the outbox
	Weather  map[Place]*WeatherState
	Hourly   bool // weather parts show the next hours instead of days
	Outbox   []Change
	Choices  Choices
	Form     *Form
	Picker   *Picker
	GoTo     *GoTo
	Notice   string // stays until the next touch
	store    *Store
}

func newState(conf *Config, accounts []*Account, store *Store) *State {
	s := &State{
		Now:      time.Now(),
		Lang:     languages[conf.Language],
		Columns:  conf.Columns,
		Accounts: map[string]*AccountState{},
		Weather:  map[Place]*WeatherState{},
		Hourly:   conf.WeatherView == hourlyView,
		store:    store,
	}
	for _, a := range accounts {
		account := &AccountState{Source: newSource(), Far: FarEvents{Source: newSource()}}
		account.Loaded = store.load(agendaFile(a.Name), &account.Agenda)
		s.Accounts[a.Name] = account
	}
	for _, column := range conf.Columns {
		for _, part := range column.Parts {
			if part.Type == "weather" {
				s.Weather[part.place()] = &WeatherState{Source: newSource()}
			}
		}
	}
	store.load(outboxFile, &s.Outbox)
	store.load(choicesFile, &s.Choices)
	s.update()
	return s
}

const outboxFile = "outbox"

func agendaFile(account string) string { return "agenda-" + account }

func (s *State) save(name string, value any) {
	if err := s.store.save(name, value); err != nil {
		log.Printf("saving %s: %v", name, err)
	}
}

// update works out what to show from the accounts, the outbox and the choices.
func (s *State) update() {
	agendas := map[string]Agenda{}
	for name, account := range s.Accounts {
		agenda := account.Agenda
		agenda.Events = slices.Concat(agenda.Events, account.Far.Events) // merge drops those in both
		for _, change := range s.Outbox {
			agenda.Events = change.apply(name, agenda.Events)
		}
		agendas[name] = s.Choices.visible(agenda)
	}
	s.Agenda = merge(agendas)
}

func (s *State) setAgenda(name string, agenda Agenda, err error) {
	account := s.Accounts[name]
	account.record(err)
	if err == nil {
		account.Agenda, account.Loaded = agenda, true
		s.save(agendaFile(name), agenda)
		s.update()
	}
}

// setFar takes the events of far months, unless others are wanted by now.
func (s *State) setFar(name string, window *Window, events []Event, err error) {
	if s.Far != window {
		return
	}
	far := &s.Accounts[name].Far
	far.record(err)
	if err == nil {
		far.Events, far.Loaded = events, true
		s.update()
	}
}

// loadFar has the month that is shown loaded if it is not yet.
func (s *State) loadFar() {
	shown := monthsAround(s.day(), 0, 0)
	near := alwaysLoaded(s.Now).contains(shown)
	if near && s.Far == nil || !near && s.Far != nil && s.Far.contains(shown) {
		return
	}
	s.Far = nil
	if !near {
		window := monthsAround(s.day(), 1, 1) // the neighbors are likely next
		s.Far = &window
	}
	for _, account := range s.Accounts {
		far := &account.Far
		far.Events, far.Loaded, far.Err = nil, false, nil
		if !near {
			far.refresh()
		}
	}
	s.update()
}

func (s *State) setWeather(place Place, w *Weather, err error) {
	s.Weather[place].record(err)
	if err == nil {
		s.Weather[place].Weather = w
	}
}

// pending returns the changes that still have to be sent to an account.
func (s *State) pending(account string) []Change {
	var changes []Change
	for _, c := range s.Outbox {
		if c.Event.Account == account {
			changes = append(changes, c)
		}
	}
	return changes
}

// queue makes a change visible at once and has it sent.
func (s *State) queue(c Change) {
	c.Number = 1
	if n := len(s.Outbox); n > 0 {
		c.Number = s.Outbox[n-1].Number + 1
	}
	s.Outbox = append(s.Outbox, c)
	s.save(outboxFile, s.Outbox)
	s.update()
	s.Accounts[c.Event.Account].refresh()
}

// finish takes a change out of the outbox after Google accepted or refused it.
func (s *State) finish(c Change, err error) {
	if err == nil {
		for name, account := range s.Accounts {
			account.Agenda.Events = c.apply(name, account.Agenda.Events)
			s.save(agendaFile(name), account.Agenda)
			if s.Far != nil {
				account.Far.Events = c.apply(name, account.Far.Events)
				account.Far.refresh()
			}
			if name != c.Event.Account {
				account.refresh() // it may share the calendar
			}
		}
	} else {
		s.Notice = fmt.Sprintf(s.Lang.Refused, s.title(c.Event))
	}
	s.Outbox = slices.DeleteFunc(slices.Clone(s.Outbox), func(o Change) bool { return o.Number == c.Number })
	s.save(outboxFile, s.Outbox)
	s.update()
}

// title is how an event is called on the screen.
func (s *State) title(e Event) string {
	if e.Title == "" {
		return s.Lang.Busy // calendars that share only free/busy times send no title
	}
	if title := printable(e.Title); title != "" {
		return title
	}
	return s.Lang.UnreadableTitle
}

func (s *State) today() time.Time { return startOfDay(s.Now) }

// day is the day that is shown.
func (s *State) day() time.Time {
	if s.Day.IsZero() {
		return s.today()
	}
	return s.Day
}

// month is a day in the month that is shown: that of day, but the next one if
// nobody browses and its view has today too. The past weeks matter less then.
func (s *State) month() time.Time {
	if s.Day.IsZero() {
		next := addMonths(s.today(), 1)
		if first, _ := monthGrid(next); !s.today().Before(first) {
			return next
		}
	}
	return s.day()
}

// clampDay keeps dates in a range that every part can handle.
func clampDay(day time.Time) time.Time {
	if day.Year() < 1900 {
		return time.Date(1900, 1, 1, 0, 0, 0, 0, day.Location())
	}
	if day.Year() > 2199 {
		return time.Date(2199, 12, 31, 0, 0, 0, 0, day.Location())
	}
	return day
}

// show browses to a day.
func (s *State) show(day time.Time) {
	day = clampDay(startOfDay(day))
	s.Day = day
	if day.Equal(s.today()) {
		s.Day = time.Time{} // keeps following the date at midnight
	}
	s.loadFar()
}

// showMonth browses by months from the one that is shown.
func (s *State) showMonth(months int) {
	if s.month().Month() != s.day().Month() {
		months++ // the next month is shown already
	}
	day := addMonths(s.day(), months)
	s.show(day)
	if s.Day.IsZero() && s.month().Month() != day.Month() {
		s.Day = day // today, but with its own month
	}
}

// away reports whether the screen shows something else than normally.
func (s *State) away() bool { return !s.Day.IsZero() || s.window() }

// window reports whether a window is open over the calendar.
func (s *State) window() bool { return s.Form != nil || s.Picker != nil || s.GoTo != nil }

func (s *State) comeBack() {
	s.Day, s.Form, s.Picker, s.GoTo = time.Time{}, nil, nil, nil
	s.loadFar()
}

// problems lists what a person has to know or fix. Short network failures are
// left out as long as the data on screen is recent.
func (s *State) problems() []string {
	var list []string
	if s.Notice != "" {
		list = append(list, s.Notice)
	}
	check := func(name string, src *Source) {
		switch {
		case src.Err == nil:
		case errors.Is(src.Err, errSignIn):
			list = append(list, fmt.Sprintf(s.Lang.SignInAgain, name, name))
		case src.Updated.IsZero():
			list = append(list, fmt.Sprintf(s.Lang.CannotConnect, name))
		case time.Since(src.Updated) > 30*time.Minute:
			since := s.Lang.ShortDays[src.Updated.Weekday()] + src.Updated.Format(" 15:04")
			list = append(list, fmt.Sprintf(s.Lang.Stale, name, since))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(s.Accounts)) {
		account := s.Accounts[name]
		check(name, &account.Source)
		if n := len(s.pending(name)); n > 0 && account.Err != nil {
			list = append(list, fmt.Sprintf(s.Lang.Unsent, name, n))
		}
	}
	for _, column := range s.Columns {
		for _, part := range column.Parts {
			if part.Type == "weather" {
				check(s.placeName(part.place()), &s.Weather[part.place()].Source)
			}
		}
	}
	if len(s.Accounts) == 0 {
		list = append(list, s.Lang.NoCalendar)
	}
	return list
}

// synced returns when the calendars of all accounts were up to date, zero if one
// was not loaded since the start, and whether the latest try worked for all.
func (s *State) synced() (oldest time.Time, ok bool) {
	ok = true
	first := true
	for _, account := range s.Accounts {
		if first || account.Updated.Before(oldest) {
			oldest, first = account.Updated, false
		}
		ok = ok && account.Err == nil
	}
	return oldest, ok
}

// syncNow loads everything without waiting for the next interval.
func (s *State) syncNow() {
	for _, account := range s.Accounts {
		account.Loading = true
		account.refresh()
		account.Far.refresh()
	}
	for _, weather := range s.Weather {
		weather.Loading = true
		weather.refresh()
	}
}

func (s *State) syncing() bool {
	for _, account := range s.Accounts {
		if account.Loading {
			return true
		}
	}
	return false
}

func (s *State) placeName(p Place) string {
	if name := printable(p.Name); name != "" {
		return name
	}
	return s.Lang.WeatherName
}

// calendarsLoaded reports whether at least one account has delivered events.
// Before that an empty day must not be shown as a free day.
func (s *State) calendarsLoaded() bool {
	for _, account := range s.Accounts {
		if account.Loaded {
			return true
		}
	}
	return len(s.Accounts) == 0
}

// missing explains why the shown days have no events yet, "" if they do.
func (s *State) missing() string {
	if !s.calendarsLoaded() {
		return s.Lang.LoadingCalendars
	}
	reason := ""
	for _, account := range s.Accounts {
		if s.Far != nil && !account.Far.Loaded {
			if account.Far.Err != nil {
				return s.Lang.NotLoaded
			}
			reason = s.Lang.LoadingCalendars
		}
	}
	return reason
}

// key reacts to a keyboard.
func (s *State) key(r rune) {
	if s.Form != nil {
		switch {
		case r == keyEsc:
			s.Form = nil
		case r == keyEnter:
			s.saveForm()
		case !s.Form.readOnly():
			s.Form.key(r)
		}
		return
	}
	if s.Picker != nil {
		if r == keyEsc || r == keyEnter {
			s.Picker = nil
		}
		return
	}
	if g := s.GoTo; g != nil {
		switch r {
		case keyEsc:
			s.GoTo = nil
		case keyEnter:
			s.goTo(g.day)
		case keyLeft:
			g.day = clampDay(g.day.AddDate(0, 0, -1))
		case keyRight:
			g.day = clampDay(g.day.AddDate(0, 0, 1))
		}
		return
	}
	switch r {
	case keyLeft:
		s.show(s.day().AddDate(0, 0, -1))
	case keyRight:
		s.show(s.day().AddDate(0, 0, 1))
	case 't':
		s.comeBack()
	case 'n':
		s.openNewToday()
	case 'r':
		s.syncNow()
	case 'g':
		s.openGoTo()
	case 'c':
		s.openPicker()
	}
}
