package main

import (
	"errors"
	"fmt"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sampleState(t testing.TB, language string) *State {
	now := time.Date(2026, 12, 29, 14, 5, 0, 0, time.Local)
	day := func(offset, hour, minute int) time.Time {
		return time.Date(2026, 12, 29+offset, hour, minute, 0, 0, time.Local)
	}
	home, work := color.RGBA{0x9F, 0xE1, 0xE7, 0xFF}, color.RGBA{0xF8, 0x3A, 0x22, 0xFF}
	family, holidays := color.RGBA{0xB3, 0xDC, 0x6C, 0xFF}, color.RGBA{0x16, 0xA7, 0x65, 0xFF}

	s := newState(sampleConfig(t, language, ""), []*Account{{Name: "personal"}, {Name: "work"}}, nil)
	s.Now = now
	s.setAgenda("personal", Agenda{Calendars: []Calendar{
		{"personal", "p", "personal", home, true, false}, {"personal", "f", "🏡 Family", family, true, false}, {"personal", "h", "Holidays in Indonesia", holidays, false, false},
	}, Events: []Event{
		{UID: "1", Title: "🎄 Christmas Day", AllDay: true, Start: day(-4, 0, 0), End: day(-3, 0, 0), Color: holidays},
		{UID: "2", ID: "holiday", Account: "personal", Calendar: "h", Title: "New Year's Day", AllDay: true, Start: day(3, 0, 0), End: day(4, 0, 0), Color: holidays},
		{UID: "3", Title: "School holidays", AllDay: true, Start: day(-8, 0, 0), End: day(6, 0, 0), Color: family},
		{UID: "4", ID: "run", Account: "personal", Calendar: "p", Editable: true, Title: "🏃🏽‍♀️ Morning run", Start: day(0, 6, 30), End: day(0, 7, 15), Color: home},
		{UID: "5", Title: "Dinner with grandparents 👨‍👩‍👧 ❤️", Start: day(0, 19, 0), End: day(0, 21, 30), Color: family},
		{UID: "6", Title: "Dentist", Start: day(-13, 10, 0), End: day(-13, 11, 0), Color: home},
		{UID: "7", Title: "🎉 New Year's Eve party", Start: day(2, 20, 0), End: day(3, 2, 0), Color: family},
		{UID: "8", Title: "Piano lesson", Start: day(-20, 16, 0), End: day(-20, 17, 0), Color: family},
		{UID: "9", Title: "Piano lesson", Start: day(-27, 16, 0), End: day(-27, 17, 0), Color: family},
	}}, nil)
	s.setAgenda("work", Agenda{Calendars: []Calendar{{"work", "w", "work", work, true, false}}, Events: []Event{
		{UID: "a", ID: "standup", Account: "work", Calendar: "w", Editable: true, Repeats: true, Title: "Standup", Start: day(0, 9, 0), End: day(0, 9, 15), Color: work},
		{UID: "b", Title: "Quarterly planning with the regional infrastructure and platform teams", Start: day(0, 13, 30), End: day(0, 15, 0), Color: work},
		{UID: "c", Title: "Call with supplier 🇮🇩", Start: day(0, 16, 0), End: day(0, 16, 30), Color: work},
		{UID: "d", Title: "Release", Start: day(-14, 9, 0), End: day(-14, 10, 0), Color: work},
		{UID: "e", Title: "Release review", Start: day(-14, 11, 0), End: day(-14, 12, 0), Color: work},
		{UID: "f", Title: "Interview", Start: day(-14, 13, 0), End: day(-14, 14, 0), Color: work},
		{UID: "g", Title: "Budget", Start: day(-14, 15, 0), End: day(-14, 16, 0), Color: work},
		{UID: "h", Title: "Team lunch", Start: day(-14, 17, 0), End: day(-14, 18, 0), Color: work},
	}}, nil)
	calendars := map[color.RGBA]string{home: "p", family: "f", holidays: "h", work: "w"}
	for _, account := range s.Accounts {
		for i := range account.Agenda.Events {
			account.Agenda.Events[i].Calendar = calendars[account.Agenda.Events[i].Color]
		}
	}
	for _, account := range s.Accounts {
		account.Updated = now.Add(-5 * time.Minute)
	}
	s.update()
	w := &Weather{Temp: 31.2, Feels: 36.4, Sky: partlyCloudy, Daylight: true}
	for i, code := range []int{2, 95, 61, 0, 3, 45, 71} {
		w.Days = append(w.Days, Forecast{Date: day(i, 0, 0), Sky: describe(code), Max: 32 - float64(i), Min: 24 - float64(i), Rain: 15 * i,
			Sunrise: day(i, 5, 36), Sunset: day(i, 18, 7)})
	}
	for i := range 48 {
		start := day(0, 14+i, 0)
		w.Hours = append(w.Hours, HourForecast{Start: start, Sky: []condition{partlyCloudy, thunderstorm, lightRain, clearSky}[i/3%4], Daylight: start.Hour() >= 6 && start.Hour() < 18, Temp: 31 - float64(i%12), Rain: 5 * (i % 21)})
	}
	for place := range s.Weather {
		s.setWeather(place, w, nil)
		s.Weather[place].Updated = now.Add(-10 * time.Minute)
	}
	return s
}

// sampleConfig returns complete settings with the given columns, as JSON.
func sampleConfig(t testing.TB, language, columns string) *Config {
	t.Helper()
	content := fmt.Sprintf(`{"latitude":-6.2,"longitude":106.8,"language":%q`, language)
	if columns != "" {
		content += `,"columns":` + columns
	}
	conf, err := readConfig(t, content+"}")
	if err != nil {
		t.Fatal(err)
	}
	return conf
}

func readConfig(t testing.TB, content string) (*Config, error) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return loadConfig(dir)
}

// withColumns shows the same data in another layout.
func withColumns(t testing.TB, s *State, columns string) *State {
	conf := sampleConfig(t, "en", columns)
	weather := s.Weather
	s.Columns, s.Weather = conf.Columns, newState(conf, nil, nil).Weather
	for _, old := range weather {
		for _, state := range s.Weather {
			state.Weather, state.Updated = old.Weather, old.Updated
		}
	}
	return s
}

// TestRender also saves the pictures: go test -run Render -artifacts
func TestRender(t *testing.T) {
	busy := sampleState(t, "id")
	var extra []Event
	for i := range 14 {
		start := busy.Now.Add(time.Duration(i-3) * 40 * time.Minute)
		extra = append(extra, Event{UID: fmt.Sprint("x", i), Title: fmt.Sprintf("Extra meeting %d", i+1), Start: start, End: start.Add(30 * time.Minute), Color: accent})
	}
	now := busy.Now
	agenda := busy.Accounts["work"].Agenda
	agenda.Events = append(agenda.Events, extra...)
	for i := range 7 {
		agenda.Calendars = append(agenda.Calendars, Calendar{ID: fmt.Sprint(i), Name: fmt.Sprintf("Regional infrastructure %d", i+1), Color: accent})
	}
	busy.setAgenda("work", agenda, nil)
	here := func(s *State) *WeatherState { return s.Weather[Place{"", -6.2, 106.8}] }
	here(busy).Weather.Daylight = false
	busy.Accounts["work"].Err = errSignIn
	busy.show(busy.Now.AddDate(0, 0, 1))
	busy.show(busy.Now)

	fresh := newState(sampleConfig(t, "id", ""), []*Account{{Name: "personal"}}, nil)
	fresh.Now = now
	here(fresh).Err = errors.New("offline")

	allDay := sampleState(t, "id")
	holidays := Agenda{Calendars: allDay.Accounts["personal"].Agenda.Calendars}
	for i := range 5 {
		holidays.Events = append(holidays.Events, Event{UID: fmt.Sprint(i), Title: fmt.Sprintf("Holiday number %d", i+1), AllDay: true, Start: startOfDay(now), End: startOfDay(now).AddDate(0, 0, 1), Color: accent})
	}
	allDay.setAgenda("personal", holidays, nil)
	allDay.setAgenda("work", Agenda{Events: []Event{
		{UID: "early", Title: "Night shift", Start: now.Add(-20 * time.Hour), End: startOfDay(now).Add(5 * time.Hour), Color: rainBlue},
		{UID: "last", Title: "Last minute", Start: startOfDay(now).Add(23*time.Hour + 55*time.Minute), End: startOfDay(now).Add(24 * time.Hour), Color: rainBlue},
		{UID: "a", Title: "Gym", Start: now.Add(time.Hour), End: now.Add(75 * time.Minute), Color: nowRed},
		{UID: "b", Title: "Laundry", Start: now.Add(75 * time.Minute), End: now.Add(90 * time.Minute), Color: nowRed},
	}}, nil)

	// The widest date and temperatures.
	wide := sampleState(t, "en")
	wide.Now = time.Date(2026, 9, 30, 20, 48, 0, 0, time.Local)
	w := here(wide).Weather
	w.Sky, w.Temp, w.Feels = snowShowers, -12, -21
	w.Days[3] = Forecast{Date: w.Days[3].Date, Sky: snow, Max: -12, Min: -21, Rain: 100}

	// Other layouts, the narrowest columns, another day and the form.
	cities := withColumns(t, sampleState(t, "en"), `[
		{"width":4,"parts":[{"type":"clock"},{"type":"weather","name":"Jakarta"},{"type":"weather","name":"Tokyo","latitude":35.7,"longitude":139.7}]},
		{"width":8,"parts":[{"type":"3-day"}]},
		{"width":8,"parts":[{"type":"month"}]}]`)
	week := withColumns(t, sampleState(t, "id"), `[
		{"width":300,"parts":[{"type":"clock"},{"type":"weather"}]},
		{"width":1620,"parts":[{"type":"week"}]}]`)
	narrow := withColumns(t, sampleState(t, "id"), `[
		{"width":300,"parts":[{"type":"weather"},{"type":"clock"}]},
		{"width":500,"parts":[{"type":"day"}]},
		{"width":560,"parts":[{"type":"month"}]},
		{"width":560,"parts":[{"type":"month"}]}]`)
	narrow.show(now.AddDate(0, 0, 2))
	stacked := withColumns(t, sampleState(t, "id"), `[
		{"width":600,"parts":[{"type":"3-day"},{"type":"month"}]},
		{"width":800,"parts":[{"type":"week"}]},
		{"width":520,"parts":[{"type":"day"}]}]`)
	stacked.show(now.AddDate(0, 0, 9))
	// The least room there can be, in a month with six weeks and many events.
	cramped := withColumns(t, sampleState(t, "id"), `[
		{"width":300,"parts":[{"type":"clock"},{"type":"weather"},{"type":"weather","name":"Tokyo","latitude":35.7,"longitude":139.7},{"type":"clock"}]},
		{"width":560,"parts":[{"type":"day"},{"type":"month"}]},
		{"width":1060,"parts":[{"type":"month"},{"type":"week"}]}]`)
	cramped.Now = time.Date(2026, 8, 30, 20, 48, 0, 0, time.Local)
	many := cramped.Accounts["work"].Agenda
	for i := range 60 {
		start := cramped.Now.AddDate(0, 0, -i%20).Add(time.Duration(i%5-4) * time.Hour)
		many.Events = append(many.Events, Event{UID: fmt.Sprint("m", i), Title: "Meeting", AllDay: i%3 == 0, Start: startOfDay(start), End: startOfDay(start).AddDate(0, 0, 1), Color: rainBlue})
		if i%3 != 0 {
			many.Events[len(many.Events)-1].Start, many.Events[len(many.Events)-1].End = start, start.Add(time.Hour)
		}
	}
	cramped.setAgenda("work", many, nil)
	adding, editing, reading := sampleState(t, "id"), sampleState(t, "id"), sampleState(t, "en")
	adding.openNewToday()
	editing.openEvent(find(t, editing, "Standup"))
	editing.Form.confirmDelete = true
	reading.openEvent(find(t, reading, "New Year's Day"))

	picking, crowded, none := sampleState(t, "id"), sampleState(t, "en"), sampleState(t, "id")
	picking.toggleCalendar("f")
	picking.openPicker()
	lots := crowded.Accounts["work"].Agenda
	for i := range 40 {
		lots.Calendars = append(lots.Calendars, Calendar{Account: "work", ID: fmt.Sprint(i), Name: fmt.Sprintf("Regional infrastructure and platform %d", i+1), Color: accent, Unticked: i%2 == 0})
	}
	crowded.setAgenda("work", lots, nil)
	crowded.openPicker()
	for _, id := range []string{"p", "f", "h", "w"} {
		none.toggleCalendar(id)
	}

	choosing, far := sampleState(t, "id"), sampleState(t, "en")
	choosing.openGoTo()
	choosing.GoTo.day = addMonths(now, 4)
	far.show(addMonths(now, 9))

	daily, hourlyCities, hourlyNarrow := sampleState(t, "en"), withColumns(t, sampleState(t, "en"), `[
		{"width":4,"parts":[{"type":"clock"},{"type":"weather","name":"Jakarta"},{"type":"weather","name":"Tokyo","latitude":35.7,"longitude":139.7}]},
		{"width":16,"parts":[{"type":"month"}]}]`), withColumns(t, sampleState(t, "id"), `[
		{"width":300,"parts":[{"type":"weather"},{"type":"weather","name":"Tokyo","latitude":35.7,"longitude":139.7},{"type":"weather","name":"Oslo","latitude":59.9,"longitude":10.7}]},
		{"width":1620,"parts":[{"type":"week"}]}]`)
	for _, s := range []*State{daily, wide, week, narrow} {
		s.Hourly = false
	}
	for _, state := range hourlyNarrow.Weather { // the widest numbers
		state.Weather.Temp = -12
		for i := range state.Weather.Hours {
			state.Weather.Hours[i].Temp, state.Weather.Hours[i].Rain = -21, 100
		}
	}

	dir := t.ArtifactDir()
	canvas := newCanvas()
	for name, s := range map[string]*State{"en": sampleState(t, "en"), "id": sampleState(t, "id"), "busy": busy, "fresh": fresh, "allday": allDay, "wide": wide,
		"cities": cities, "week": week, "narrow": narrow, "stacked": stacked, "cramped": cramped, "adding": adding, "editing": editing, "reading": reading,
		"picking": picking, "crowded": crowded, "none": none, "choosing": choosing, "far": far,
		"daily": daily, "hourly-cities": hourlyCities, "hourly-narrow": hourlyNarrow} {
		canvas.render(s)
		file, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(png.Encode(file, canvas.RGBA), file.Close()); err != nil {
			t.Fatal(err)
		}
	}
}

func find(t testing.TB, s *State, title string) Event {
	t.Helper()
	for _, e := range s.Agenda.Events {
		if e.Title == title {
			return e
		}
	}
	t.Fatalf("there is no event %q", title)
	return Event{}
}

func TestSplit(t *testing.T) {
	c, st := newCanvas(), style{regular, 32}
	title := "Quarterly planning with the platform team"
	line, rest := c.split(st, title, 400)
	if line+" "+rest != title || c.width(st, line) > 400 || rest == "" {
		t.Errorf("split into %q and %q", line, rest)
	}
	if line, rest := c.split(st, "Short", 400); line != "Short" || rest != "" {
		t.Errorf("split a short title into %q and %q", line, rest)
	}
	if line, rest := c.split(st, strings.Repeat("x", 80), 400); rest != "" || c.width(st, line) > 400 {
		t.Errorf("split one long word into %q and %q", line, rest)
	}
}

func TestProblems(t *testing.T) {
	offline := errors.New("offline")
	s := newState(sampleConfig(t, "en", ""), []*Account{{Name: "a"}, {Name: "b"}, {Name: "c"}, {Name: "d"}}, nil)
	s.Accounts["a"].Source = Source{Err: errSignIn, Updated: time.Now()}
	s.Accounts["b"].Source = Source{Err: offline}
	s.Accounts["c"].Source = Source{Err: offline, Updated: time.Now().Add(-time.Hour)}
	s.Accounts["d"].Source = Source{Err: offline, Updated: time.Now().Add(-time.Minute)}
	got := strings.Join(s.problems(), "\n")
	for _, want := range []string{"wallcal auth a", "b: cannot connect", "c: not updated since"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is missing in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "d:") {
		t.Errorf("a short outage is reported:\n%s", got)
	}

	s.setAgenda("c", Agenda{}, offline)
	if s.calendarsLoaded() {
		t.Error("a failed download counts as loaded")
	}
}

func TestSynced(t *testing.T) {
	s := newState(sampleConfig(t, "en", ""), []*Account{{Name: "a"}, {Name: "b"}}, nil)
	s.setAgenda("a", Agenda{}, nil)
	if synced, _ := s.synced(); !synced.IsZero() {
		t.Error("synced although one account is not loaded")
	}
	s.setAgenda("b", Agenda{}, nil)
	if synced, ok := s.synced(); !ok || !synced.Equal(s.Accounts["a"].Updated) {
		t.Errorf("got %s and %v, want the oldest update", synced, ok)
	}
	s.setAgenda("b", Agenda{}, errors.New("offline"))
	if synced, ok := s.synced(); ok || synced.IsZero() {
		t.Errorf("got %s and %v after a failure", synced, ok)
	}
}

func TestPrintable(t *testing.T) {
	for in, want := range map[string]string{
		"🎂 Birthday  Ana\n": "🎂 Birthday Ana", "Café – Müller": "Café – Müller", "🎉": "🎉", "日本 trip": "trip",
		"a\u200Db\uFE0F": "ab", "❤️ 1️⃣": "❤️ 1️⃣", "日本": "",
	} {
		if got := printable(in); got != want {
			t.Errorf("%q became %q, want %q", in, got, want)
		}
	}
}

func BenchmarkFrame(b *testing.B) {
	screen, _, err := fakeScreen(b, "1920,1080", 32, 7680)
	if err != nil {
		b.Fatal(err)
	}
	canvas, s := newCanvas(), sampleState(b, "en")
	for b.Loop() {
		canvas.render(s)
		if err := screen.Show(canvas.RGBA); err != nil {
			b.Fatal(err)
		}
	}
}
