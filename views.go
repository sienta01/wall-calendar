package main

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
	"time"

	"golang.org/x/image/vector"
)

const (
	margin        = 30   // left and right of every column
	contentTop    = 34   //
	contentBottom = 1034 // below it is only the bottom line
	partGap       = 34   // between the parts of a column
)

func (c *Canvas) render(s *State) {
	c.hits, c.drops = c.hits[:0], c.drops[:0]
	c.rect(background, 0, 0, screenWidth, screenHeight)
	edges := columnEdges(s.Columns)
	legend := true // only below the first hour grid
	for i, column := range s.Columns {
		if i > 0 {
			c.rect(hairline, edges[i], contentTop, 2, contentBottom-contentTop)
		}
		y := contentTop
		for j, height := range partHeights(column.Parts, contentBottom-contentTop) {
			part := column.Parts[j]
			area := image.Rect(edges[i]+margin, y, edges[i+1]-margin, y+height)
			switch part.Type {
			case "clock":
				c.renderClock(s, area)
			case "weather":
				c.renderWeather(s, part.place(), area)
			case "month":
				c.renderMonth(s, area)
			default:
				c.renderDays(s, partKinds[part.Type].days, area, legend)
				legend = false
			}
			y += height + partGap
		}
	}
	if problems := s.problems(); len(problems) > 0 {
		st := style{regular, 22}
		c.text(st, accent, margin, 1064, c.fit(st, strings.Join(problems, "   •   "), screenWidth-2*margin))
	} else if !s.window() { // windows reach into this line
		c.renderHelp(s)
	}
	if s.Form != nil {
		c.renderForm(s)
	} else if s.Picker != nil {
		c.renderPicker(s)
	} else if s.GoTo != nil {
		c.renderGoTo(s)
	}
}

// renderHelp draws the bottom line of G-Kalender: when the calendars were loaded
// and what can be done. Problems take its place.
func (c *Canvas) renderHelp(s *State) {
	const y = 1064
	st := style{regular, 20}
	status, col := s.Lang.Syncing, muted
	if synced, ok := s.synced(); !synced.IsZero() && !s.syncing() {
		status, col = fmt.Sprintf(s.Lang.Synced, synced.Format("15:04")), okGreen
		if !ok {
			col = muted
		}
	}
	c.disc(col, margin+6, y-7, 5)
	end := c.text(st, col, margin+22, y, status)
	c.onTap(image.Rect(0, contentBottom, end+20, screenHeight), func(image.Point) { s.syncNow() })
	c.textRight(st, faint, screenWidth-margin, y, s.Lang.Help)
}

func degrees(t float64) string {
	// Adding zero turns a rounded -0 into 0.
	return fmt.Sprintf("%.0f°", math.Round(t)+0)
}

func (c *Canvas) renderClock(s *State, area image.Rectangle) {
	clock := c.shrink(style{bold, 112}, "00:00", area.Dx())
	c.text(clock, bright, area.Min.X-int(clock.size/20), area.Min.Y+int(clock.size*0.76), s.Now.Format("15:04"))
	date := s.Lang.date(s.Now)
	c.text(c.shrink(style{regular, 30}, date, area.Dx()), muted, area.Min.X, area.Min.Y+130, date)
}

func (c *Canvas) renderWeather(s *State, place Place, area image.Rectangle) {
	state := s.Weather[place]
	left, right, y := area.Min.X, area.Max.X, area.Min.Y
	const button = 52
	c.refreshButton(image.Rect(right-button, y, right, y+button), func(image.Point) {
		state.Loading = true
		state.refresh()
	})
	status := ""
	if state.Loading || state.Weather == nil && state.Err == nil {
		status = "…"
	} else if !state.Updated.IsZero() {
		status = state.Updated.Format("15:04")
	}
	small := style{regular, 20}
	c.textRight(small, faint, right-button-12, y+34, status)
	name := style{bold, 28}
	c.text(name, bright, left, y+36, c.fit(name, s.placeName(place), area.Dx()-button-84))

	w := state.Weather
	if w == nil {
		return
	}
	forecast := image.Rect(left, y+226, right, max(area.Max.Y, y+226))
	hasRoom := forecast.Dy() >= shortHourLine
	now, temp := w.Sky, degrees(w.Temp)
	if hasRoom {
		c.hourlyButton(image.Rect(right-button, y+64, right, y+64+button), s)
	}
	if hasRoom && area.Dx() < 300 { // leave space for the button
		c.icon(now, w.Daylight, float32(left)+34, float32(y)+112, 72)
		c.text(c.shrink(style{bold, 48}, temp, area.Dx()-button-88), bright, left+80, y+129, temp)
	} else {
		c.icon(now, w.Daylight, float32(left)+50, float32(y)+112, 104)
		c.text(style{bold, 64}, bright, left+118, y+134, temp)
	}
	words, feels := s.Lang.Weather[now], fmt.Sprintf(s.Lang.FeelsLike, degrees(w.Feels))
	st := style{regular, 25}
	end := c.text(st, bright, left, y+204, words)
	if end+12+c.width(small, feels) <= right {
		c.text(small, muted, end+12, y+204, feels)
	}

	if s.Hourly && hasRoom {
		c.renderSun(s, w.Days, right, y+170)
		c.renderHours(s, w.Hours, forecast)
	} else {
		c.renderForecastDays(s, w.Days, forecast)
	}
}

// renderForecastDays draws one row for each of the next days.
func (c *Canvas) renderForecastDays(s *State, days []Forecast, area image.Rectangle) {
	left, right := area.Min.X, area.Max.X
	small := style{regular, 20}
	// Old forecasts must not show days that are over.
	days = slices.DeleteFunc(slices.Clone(days), func(f Forecast) bool { return f.Date.Before(s.today()) })
	const pitch = 44
	days = days[:min(len(days), 6, area.Dy()/pitch)]
	at := func(share float64) int { return left + int(share*float64(area.Dx())) }
	wide := area.Dx() >= 300
	for i, f := range days {
		y := area.Min.Y + i*pitch
		c.rect(hairline, left, y, right-left, 2)
		name := s.Lang.Days[f.Date.Weekday()]
		if !wide {
			name = s.Lang.ShortDays[f.Date.Weekday()]
		}
		if f.Date.Equal(s.today()) {
			name = s.Lang.Today
		}
		c.text(style{regular, 22}, bright, left, y+30, name)
		c.icon(f.Sky, true, float32(at(0.44)), float32(y)+23, 38)
		if wide {
			c.textRight(small, rainBlue, at(0.68), y+30, fmt.Sprintf("%d%%", f.Rain))
		}
		c.textRight(style{bold, 23}, bright, at(0.85), y+30, degrees(f.Max))
		c.textRight(style{regular, 22}, muted, right, y+30, degrees(f.Min))
	}
}

// renderSun writes when the sun rises and sets next, the earlier one first.
func (c *Canvas) renderSun(s *State, days []Forecast, right, y int) {
	next := func(times func(Forecast) time.Time) time.Time {
		for _, day := range days {
			if t := times(day); t.After(s.Now) {
				return t
			}
		}
		return time.Time{}
	}
	rise := next(func(f Forecast) time.Time { return f.Sunrise })
	set := next(func(f Forecast) time.Time { return f.Sunset })
	if rise.IsZero() || set.IsZero() {
		return
	}
	first, second := rise.Format("↑15:04"), set.Format("↓15:04")
	if set.Before(rise) {
		first, second = second, first
	}
	st := style{regular, 20}
	for _, text := range []string{second, first} {
		x := right - c.width(st, text)
		c.text(st, muted, x, y, text)
		c.disc(sunYellow, float32(x)-18, float32(y)-3, 9) // half of it is below the horizon
		c.rect(background, x-30, y-3, 24, 10)
		c.rect(sunYellow, x-30, y-3, 24, 2)
		right = x - 42
	}
}

const (
	hourLine      = 124 // height of a line of hours
	shortHourLine = 82  // without the chance of rain
)

// renderHours draws the next hours side by side, in one or two lines.
func (c *Canvas) renderHours(s *State, hours []HourForecast, area image.Rectangle) {
	// Old forecasts must not show hours that are over.
	hours = slices.DeleteFunc(slices.Clone(hours), func(h HourForecast) bool { return !h.Start.Add(time.Hour).After(s.Now) })
	perLine := min(area.Dx()/56, 12)
	lines := min(max(area.Dy()/hourLine, 1), 2)
	hours = hours[:min(len(hours), lines*perLine)]
	for i, h := range hours {
		y := area.Min.Y + i/perLine*hourLine
		if i%perLine == 0 {
			c.rect(hairline, area.Min.X, y, area.Dx(), 2)
		}
		x := area.Min.X + (2*(i%perLine)+1)*area.Dx()/(2*perLine)
		c.textCenter(style{regular, 18}, muted, x, y+24, h.Start.Format("15:04"))
		c.icon(h.Sky, h.Daylight, float32(x), float32(y)+45, 36)
		c.textCenter(style{bold, 21}, bright, x, y+80, degrees(h.Temp))
		if area.Dy() >= hourLine {
			c.textCenter(style{regular, 18}, rainBlue, x, y+103, fmt.Sprintf("%d%%", h.Rain))
		}
	}
}

// hourlyButton draws a button with a clock, which stands out while the weather
// parts show hours.
func (c *Canvas) hourlyButton(area image.Rectangle, s *State) {
	c.button(area, "", s.Hourly, func(image.Point) { s.Hourly = !s.Hourly })
	face, hands := panel, muted
	if s.Hourly {
		face, hands = accent, background
	}
	x, y := float32(area.Min.X+area.Dx()/2), float32(area.Min.Y+area.Dy()/2)
	c.disc(hands, x, y, 13)
	c.disc(face, x, y, 10)
	c.line(hands, x, y, x, y-7, 3)
	c.line(hands, x, y, x+5, y+3, 3)
}

// refreshButton draws a button with a round arrow.
func (c *Canvas) refreshButton(area image.Rectangle, do func(image.Point)) {
	c.button(area, "", false, do)
	x, y := float32(area.Min.X+area.Dx()/2), float32(area.Min.Y+area.Dy()/2)
	const radius, steps = 11, 14
	var sin, cos float32
	direction := func(i int) {
		s, c := math.Sincos((10 + 290*float64(i)/steps) * math.Pi / 180)
		sin, cos = float32(s), float32(c)
	}
	direction(0)
	for i := range steps {
		x1, y1 := x+radius*cos, y+radius*sin
		direction(i + 1)
		c.line(muted, x1, y1, x+radius*cos, y+radius*sin, 3)
	}
	// The arrowhead continues in the direction of the circle.
	c.fill(muted, area, func(z *vector.Rasterizer) {
		x, y := x-float32(area.Min.X), y-float32(area.Min.Y)
		z.MoveTo(x+(radius-7)*cos, y+(radius-7)*sin)
		z.LineTo(x+(radius+7)*cos, y+(radius+7)*sin)
		z.LineTo(x+radius*cos-10*sin, y+radius*sin+10*cos)
	})
}

// firstDay returns the first of count days so that the day that is shown is
// among them. Weeks start on Monday.
func (s *State) firstDay(count int) time.Time {
	day := s.day()
	if count == 7 {
		return day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
	}
	return day
}

// renderDays draws the hour grid of G-Kalender for one or more days: all-day
// events on top, below them all 24 hours with the events as blocks and a line
// at the current time.
func (c *Canvas) renderDays(s *State, count int, area image.Rectangle, legend bool) {
	left, right := area.Min.X, area.Max.X
	first := s.firstDay(count)
	last := first.AddDate(0, 0, count-1)
	c.daysHeader(s, first, last, count, image.Rect(left, area.Min.Y, right, area.Min.Y+52))

	bottom, legendRows, maxChips := area.Max.Y, 4, 3
	if area.Dy() < 700 { // leave enough for the hours
		legendRows, maxChips = 2, 2
	}
	if legend {
		bottom = c.renderLegend(s, legendRows, left, right, bottom) - 16
	}
	gridLeft, labelRight := left+70, left+60
	column := float64(right-gridLeft) / float64(count)
	columnLeft := func(i int) int { return gridLeft + int(float64(i)*column) }
	top := area.Min.Y + 70

	if count > 1 {
		for i := range count {
			day, col := first.AddDate(0, 0, i), muted
			if day.Equal(s.today()) {
				col = accent
			}
			label := fmt.Sprintf("%s %d", s.Lang.ShortDays[day.Weekday()], day.Day())
			c.textCenter(style{bold, 21}, col, columnLeft(i)+int(column/2), top+18, label)
		}
		top += 32
	}

	const chip = 30
	chipsTop := top
	allDay, timed := make([][]Event, count), make([][]Event, count)
	rows := 0
	for i := range count {
		events := eventsOn(s.Agenda.Events, first.AddDate(0, 0, i))
		split := slices.IndexFunc(events, func(e Event) bool { return !e.AllDay })
		if split < 0 {
			split = len(events)
		}
		allDay[i], timed[i] = events[:split], events[split:]
		rows = max(rows, min(split, maxChips))
	}
	st := style{regular, 19}
	if missing := s.missing(); missing != "" && rows == 0 {
		c.text(st, faint, gridLeft+4, top+20, missing)
		rows = 1
	} else if rows > 0 {
		c.textRight(c.shrink(style{regular, 16}, s.Lang.AllDay, labelRight-left), faint, labelRight, top+19, s.Lang.AllDay)
	}
	for i, events := range allDay {
		shown := events
		if len(events) > rows {
			shown = events[:rows-1]
		}
		x, width := columnLeft(i)+3, int(column)-5
		for j, e := range shown {
			y := top + j*chip
			c.round(blend(background, e.Color, 0.45), float32(x), float32(y), float32(width), chip-4, 5)
			c.textCut(st, bright, x+8, y+20, x+width-4, s.title(e))
			c.onEvent(image.Rect(x, y, x+width, y+chip), e, func(image.Point) { s.openEvent(e) })
		}
		if n := len(events) - len(shown); n > 0 {
			c.text(st, muted, x+8, top+(rows-1)*chip+20, fmt.Sprintf(s.Lang.More, n))
		}
	}
	top += rows*chip + 8

	hour := float64(bottom-top) / 24
	y := func(hours float64) float64 { return float64(top) + hours*hour }
	labels := 1 // hours from one label to the next
	for _, labels = range []int{1, 2, 3, 6} {
		if float64(labels)*hour >= 18 {
			break
		}
	}
	for h := range 25 {
		c.rect(hairline, gridLeft, int(y(float64(h))), right-gridLeft, 1)
		if h > 0 && h < 24 && h%labels == 0 {
			c.textRight(style{regular, 17}, faint, labelRight, int(y(float64(h)))+6, fmt.Sprintf("%02d:00", h))
		}
	}
	const lowest = 25 // height of a block with one line of text
	for i := range count {
		day, x := first.AddDate(0, 0, i), columnLeft(i)
		c.rect(hairline, x, top, 1, bottom-top)
		c.drops = append(c.drops, drop{image.Rect(x, chipsTop, columnLeft(i+1), bottom), day, top, hour})
		c.onTap(image.Rect(x, top, columnLeft(i+1), bottom), func(at image.Point) {
			half := min(int(float64(at.Y-top)/hour*2), 47)
			s.openNew(time.Date(day.Year(), day.Month(), day.Day(), half/2, half%2*30, 0, 0, day.Location()))
		})
		now := float32(y(float64(s.Now.Hour()) + float64(s.Now.Minute())/60))
		isToday := day.Equal(s.today())
		if isToday {
			// The line runs behind the blocks: across a title it would look
			// crossed out.
			c.rect(nowRed, x, int(now)-1, int(column), 2)
		}
		for _, b := range placeDay(timed[i], day, lowest/hour) {
			width := (column - 4) / float64(b.Columns)
			left, top, height := float64(x+3)+float64(b.Column)*width, y(b.From)+1, (b.To-b.From)*hour-2
			c.block(b, s.title(b.Event), day, s.Now, left, top, width-3, height)
			c.onEvent(image.Rect(int(left), int(top), int(left+width), int(top+height)+1), b.Event, func(image.Point) { s.openEvent(b.Event) })
		}
		if isToday {
			c.disc(nowRed, float32(x), now, 6)
		}
	}
}

// daysHeader draws the title of an hour grid and the buttons to browse and to
// add an event.
func (c *Canvas) daysHeader(s *State, first, last time.Time, count int, area image.Rectangle) {
	today := !s.today().Before(first) && !s.today().After(last)
	x := area.Max.X
	button := func(width int, label string, strong bool, do func()) {
		c.button(image.Rect(x-width, area.Min.Y, x, area.Max.Y), label, strong, func(image.Point) { do() })
		x -= width + 8
	}
	button(56, "+", false, s.openNewToday)
	x -= 10
	button(56, "›", false, func() { s.show(first.AddDate(0, 0, count)) })
	if !today {
		button(112, s.Lang.Today, true, s.comeBack)
	}
	button(56, "‹", false, func() { s.show(first.AddDate(0, 0, -count)) })

	title := s.Lang.shortDate(first) + " – " + s.Lang.shortDate(last)
	if count == 1 {
		title = s.Lang.ShortDays[first.Weekday()] + ", " + s.Lang.shortDate(first)
		if today {
			title = s.Lang.Today
		}
	}
	c.text(c.shrink(style{bold, 44}, title, x-area.Min.X-8), bright, area.Min.X, area.Min.Y+42, title)
}

// block draws one event of the hour grid. Low blocks have a single line with
// the start and the title, higher ones the title and below it the full time.
func (c *Canvas) block(b Block, name string, day, now time.Time, x, y, width, height float64) {
	const lineHeight, inset = 22, 11
	title, detail, tint := bright, muted, b.Color
	if !b.End.After(now) {
		title, detail, tint = faint, faint, blend(background, b.Color, 0.4)
	}
	c.round(tint, float32(x), float32(y), float32(width), float32(height), 4)
	c.round(blend(background, tint, 0.28), float32(x)+4, float32(y), float32(width)-4, float32(height), 4)

	st, small := style{regular, 20}, style{regular, 17}
	left, room := int(x)+inset, int(width)-inset-4
	line := int(y) + 19
	if height < 2*lineHeight {
		text := name
		if !b.Start.Before(day) {
			text = b.Start.Format("15:04 ") + text
		}
		c.text(st, title, left, line, c.fit(st, text, room))
		return
	}
	rest := name
	for lines := int(height)/lineHeight - 1; rest != ""; lines-- {
		text := c.fit(st, rest, room)
		if lines > 1 {
			text, rest = c.split(st, rest, room)
		} else {
			rest = ""
		}
		c.text(st, title, left, line, text)
		line += lineHeight
	}
	c.text(small, detail, left, line-1, c.fit(small, b.Start.Format("15:04")+" – "+b.End.Format("15:04"), room))
}

// renderLegend lists the calendars and their colors at the bottom of an hour
// grid and returns the y where it starts. A tap opens the picker.
func (c *Canvas) renderLegend(s *State, maxRows, left, right, bottom int) int {
	const pitch = 34
	calendars := s.Agenda.Calendars
	if len(calendars) == 0 {
		if len(s.allCalendars()) == 0 {
			return bottom
		}
		calendars = []Calendar{{Name: s.Lang.Calendars, Color: hairline}} // all are hidden
	}
	perRow := max((right-left)/240, 1)
	hidden := 0
	if len(calendars) > perRow*maxRows {
		hidden = len(calendars) - (perRow*maxRows - 1)
		calendars = calendars[:perRow*maxRows-1]
	}
	entries := len(calendars) + min(hidden, 1)
	top := bottom - (entries+perRow-1)/perRow*pitch - 12
	c.rect(hairline, left, top, right-left, 2)
	c.onTap(image.Rect(left, top, right, bottom), func(image.Point) { s.openPicker() })

	st, column := style{regular, 22}, (right-left)/perRow
	place := func(i int) (x, y int) { return left + i%perRow*column, top + 36 + i/perRow*pitch }
	for i, calendar := range calendars {
		x, y := place(i)
		c.round(calendar.Color, float32(x), float32(y)-17, 18, 18, 5)
		c.text(st, muted, x+28, y, c.fit(st, calendar.Name, column-40))
	}
	if hidden > 0 {
		x, y := place(len(calendars))
		c.text(st, muted, x+28, y, fmt.Sprintf(s.Lang.More, hidden))
	}
	return top
}

func (c *Canvas) renderMonth(s *State, area image.Rectangle) {
	shown := s.month()
	c.monthHeader(s, area)

	first, weeks := monthGrid(shown)
	top := area.Min.Y + 104
	width, height := area.Dx()/7, (area.Max.Y-top)/weeks
	for i := range 7 {
		c.textCenter(style{regular, 23}, muted, area.Min.X+i*width+width/2, top-14, s.Lang.ShortDays[(i+1)%7])
	}
	for i := range 7 * weeks {
		x, y := area.Min.X+i%7*width, top+i/7*height
		if i%7 == 0 {
			c.rect(hairline, area.Min.X, y, 7*width, 2)
		}
		c.monthDay(s, first.AddDate(0, 0, i), image.Rect(x, y, x+width, y+height))
	}
	if missing := s.missing(); missing != "" {
		// An empty month must not look like a free one.
		st := c.shrink(style{regular, 26}, missing, area.Dx()-60)
		half, x, y := c.width(st, missing)/2+24, area.Min.X+7*width/2, top+weeks*height/2
		c.round(panel, float32(x-half), float32(y)-28, float32(2*half), 56, 8)
		c.textCenter(st, muted, x, y+9, missing)
	}
}

// monthDay draws one day of the month. Titles are cut off at the edge like in
// Google's own month view on phones.
func (c *Canvas) monthDay(s *State, day time.Time, cell image.Rectangle) {
	st, pitch := style{regular, 17}, 25
	if cell.Dx() >= 110 {
		st, pitch = style{regular, 20}, 28
	}
	const firstLine = 46
	x, y, middle := cell.Min.X, cell.Min.Y, cell.Min.X+cell.Dx()/2
	number, title := bright, bright
	if day.Month() != s.month().Month() {
		number, title = faint, faint
	}
	if day.Equal(s.day()) {
		c.rect(panel, x, y+2, cell.Dx(), cell.Dy()-2)
	}
	if day.Equal(s.today()) {
		c.disc(accent, float32(middle), float32(y)+24, 19)
		number = background
	}
	c.textCenter(style{bold, 26}, number, middle, y+33, day.Format("2"))
	show := func(image.Point) { s.show(day) }
	c.onTap(cell, show)
	c.drops = append(c.drops, drop{area: cell, day: day})

	events := eventsOn(s.Agenda.Events, day)
	slots := (cell.Dy() - firstLine) / pitch
	if slots < 2 { // no room for titles
		events = events[:min(len(events), 4)]
		for i, e := range events {
			c.disc(e.Color, float32(middle+(2*i-len(events)+1)*8), float32(y)+50, 4)
		}
		return
	}
	hidden := 0
	if len(events) > slots {
		hidden = len(events) - (slots - 1)
		events = events[:slots-1]
	}
	for i, e := range events {
		line := y + firstLine + i*pitch
		tint := e.Color
		if title == faint {
			tint = blend(background, tint, 0.4)
		}
		c.onEvent(image.Rect(x, line, cell.Max.X, line+pitch), e, show)
		textLeft := x + 8
		if e.AllDay {
			c.round(blend(background, tint, 0.45), float32(x)+2, float32(line), float32(cell.Dx())-4, float32(pitch)-3, 4)
		} else {
			c.round(tint, float32(x)+2, float32(line)+2, 4, float32(pitch)-7, 2)
			textLeft = x + 11
		}
		c.textCut(st, title, textLeft, line+pitch-9, cell.Max.X-5, s.title(e))
	}
	if hidden > 0 {
		c.text(st, muted, x+11, y+firstLine+(slots-1)*pitch+pitch-9, fmt.Sprintf(s.Lang.More, hidden))
	}
}
