// Wallcal shows the time, the weather and Google calendars on a wall-mounted
// screen. It draws straight to the Linux framebuffer.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"syscall"
	"time"
)

const (
	calendarInterval = 10 * time.Minute
	weatherInterval  = 30 * time.Minute
	retryInterval    = time.Minute
)

const usage = `Usage:
  wallcal                 show the calendar on this machine's screen
  wallcal auth NAME       sign in to a Google account, repeat for each account
  wallcal snapshot FILE   save the current picture as a PNG file

Options:
`

func main() {
	log.SetFlags(0) // the system journal adds the time
	defaultDir := ""
	if base, err := os.UserConfigDir(); err == nil {
		defaultDir = filepath.Join(base, "wallcal")
	}
	dir := flag.String("dir", defaultDir, "folder with config.json and client.json")
	flag.Usage = func() {
		fmt.Fprint(flag.CommandLine.Output(), usage)
		flag.PrintDefaults()
	}
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := command(ctx, *dir, flag.Args()); err != nil {
		log.Fatalf("wallcal: %v", err)
	}
}

func command(ctx context.Context, dir string, args []string) error {
	switch {
	case len(args) == 0:
		return show(ctx, dir)
	case args[0] == "auth" && len(args) == 2:
		conf, err := oauthConfig(dir)
		if err != nil {
			return err
		}
		if err := signIn(ctx, conf, dir, args[1], os.Stdin, os.Stdout); err != nil {
			return err
		}
		fmt.Printf("\nSigned in as %q. Restart wallcal if it is already running.\n", args[1])
		return nil
	case args[0] == "snapshot" && len(args) == 2:
		return snapshot(ctx, dir, args[1])
	}
	flag.Usage()
	return errors.New("unknown command")
}

func show(ctx context.Context, dir string) error {
	conf, err := loadConfig(dir)
	if err != nil {
		return err
	}
	accounts, err := loadAccounts(ctx, dir)
	if err != nil {
		return err
	}
	screen, err := openScreen("/dev/fb0", "/sys/class/graphics/fb0")
	if err != nil {
		return err
	}
	defer screen.Close()
	store, err := openStore(filepath.Join(dir, "data"))
	if err != nil {
		return err
	}
	if err := takeConsole(); err != nil {
		log.Printf("console text may appear over the calendar: %v", err)
	}
	defer releaseConsole()

	state := newState(conf, accounts, store)
	updates := make(chan func(*State))
	// change runs update in the main loop and waits until it is done.
	change := func(update func(*State)) {
		done := make(chan struct{})
		select {
		case updates <- func(s *State) { update(s); close(done) }:
			<-done
		case <-ctx.Done():
		}
	}
	for _, a := range accounts {
		go poll(ctx, calendarInterval, state.Accounts[a.Name].wake, func() error { return syncAccount(ctx, a, change) })
		go poll(ctx, calendarInterval, state.Accounts[a.Name].Far.wake, func() error { return syncFar(ctx, a, change) })
	}
	for place, weather := range state.Weather {
		go poll(ctx, weatherInterval, weather.wake, func() error {
			w, err := fetchWeather(ctx, conf, place)
			change(func(s *State) { s.setWeather(place, w, err) })
			return err
		})
	}
	inputs := &Inputs{Pattern: "/dev/input/event*", C: make(chan Input, 16)}
	comeBack := time.Duration(conf.ReturnMinutes * float64(time.Minute))
	return run(ctx, screen, state, inputs, updates, comeBack)
}

// syncAccount sends the changes made on the screen, then loads the events.
func syncAccount(ctx context.Context, a *Account, change func(func(*State))) error {
	var pending []Change
	change(func(s *State) { pending = s.pending(a.Name) })
	for _, c := range pending {
		err := a.Send(ctx, c)
		if err != nil && !refused(err) {
			change(func(s *State) { s.setAgenda(a.Name, Agenda{}, err) })
			return fmt.Errorf("account %s: %w", a.Name, err)
		}
		if err != nil {
			log.Printf("account %s: Google refused a change: %v", a.Name, err)
		}
		change(func(s *State) { s.finish(c, err) })
	}
	var choices Choices
	change(func(s *State) { choices = s.Choices })
	agenda, err := currentAgenda(ctx, a, choices)
	change(func(s *State) { s.setAgenda(a.Name, agenda, err) })
	return err
}

// syncFar loads the events of the months that are shown but not always loaded.
func syncFar(ctx context.Context, a *Account, change func(func(*State))) error {
	var window *Window
	var choices Choices
	change(func(s *State) { window, choices = s.Far, s.Choices })
	if window == nil {
		return nil
	}
	agenda, err := a.Agenda(ctx, choices, *window)
	if err != nil {
		err = fmt.Errorf("account %s: %w", a.Name, err)
	}
	change(func(s *State) { s.setFar(a.Name, window, agenda.Events, err) })
	return err
}

// pointerTime is how long the mouse pointer stays after its last movement.
const pointerTime = 10 * time.Second

// run shows the state, reacts to input and data, and sleeps the rest of the
// time. After comeBack without input it returns to today; 0 turns that off.
func run(ctx context.Context, screen *Screen, state *State, inputs *Inputs, updates <-chan func(*State), comeBack time.Duration) error {
	canvas := newCanvas()
	var lastInput, lastMove time.Time
	pointer := image.Pt(screenWidth/2, screenHeight/2)
	pointerShown := false
	redraw := true // everything, not only the pointer
	var drawn time.Time
	away := func() bool { return state.away() || canvas.drag != nil }
	// overlay shows parts of the picture again, with what lies over it: the
	// frame of a dragged event and the mouse pointer.
	overlay := func(areas ...image.Rectangle) error {
		for _, area := range areas {
			if err := screen.Show(canvas.withGhost(area).RGBA); err != nil {
				return err
			}
		}
		if pointerShown {
			return screen.Show(canvas.withPointer(pointer))
		}
		return nil
	}
	for {
		state.Now = time.Now()
		if minute := state.Now.Truncate(time.Minute); !minute.Equal(drawn) {
			drawn, redraw = minute, true
		}
		if comeBack > 0 && away() && time.Since(lastInput) >= comeBack {
			state.comeBack()
			canvas.drag, redraw = nil, true
		}
		if pointerShown && time.Since(lastMove) >= pointerTime {
			pointerShown, redraw = false, true
		}
		if redraw {
			canvas.render(state)
			if err := screen.Show(canvas.RGBA); err != nil {
				return err
			}
			if err := overlay(canvas.ghost()); err != nil {
				return err
			}
			inputs.Scan()
		}
		redraw = true

		wait := time.Until(state.Now.Truncate(time.Minute).Add(time.Minute))
		if comeBack > 0 && away() {
			wait = min(wait, time.Until(lastInput.Add(comeBack)))
		}
		if pointerShown {
			wait = min(wait, time.Until(lastMove.Add(pointerTime)))
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		case update := <-updates:
			update(state)
		case input := <-inputs.C:
			lastInput = time.Now()
			switch input.Kind {
			case mouseClicked, touched, typed:
				state.Notice = "" // it has been read
			}
			ghost := canvas.ghost()
			switch input.Kind {
			case mouseMoved:
				old := pointer
				pointer = pointer.Add(input.Point)
				pointer.X = min(max(pointer.X, 0), screenWidth-1)
				pointer.Y = min(max(pointer.Y, 0), screenHeight-1)
				lastMove, pointerShown, redraw = lastInput, true, false
				canvas.dragTo(pointer)
				areas := []image.Rectangle{pointerArea(old)}
				if canvas.ghost() != ghost {
					areas = append(areas, ghost, canvas.ghost())
				}
				if err := overlay(areas...); err != nil {
					return err
				}
			case touchMoved:
				redraw = false
				canvas.dragTo(input.Point)
				if canvas.ghost() != ghost {
					if err := overlay(ghost, canvas.ghost()); err != nil {
						return err
					}
				}
			case mouseClicked:
				canvas.press(pointer)
			case touched:
				canvas.press(input.Point)
			case released:
				redraw = canvas.drag != nil
				canvas.release(state)
			case typed:
				canvas.drag = nil
				state.key(input.Key)
			}
		}
	}
}

// poll calls fetch at every interval, when woken, and sooner after a failure.
// It gives up when only a new sign-in can help.
func poll(ctx context.Context, every time.Duration, wake <-chan struct{}, fetch func() error) {
	failing := false
	for {
		wait := every
		err := fetch()
		if ctx.Err() != nil {
			return
		}
		debug.FreeOSMemory() // give the memory used for the download back
		if err != nil {
			if !failing { // one line per outage is enough for the SD card
				log.Print(err)
			}
			if errors.Is(err, errSignIn) {
				return
			}
			wait = retryInterval
		}
		failing = err != nil
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-time.After(wait):
		}
	}
}

func currentAgenda(ctx context.Context, a *Account, choices Choices) (Agenda, error) {
	agenda, err := a.Agenda(ctx, choices, alwaysLoaded(time.Now()))
	if err != nil {
		return Agenda{}, fmt.Errorf("account %s: %w", a.Name, err)
	}
	return agenda, nil
}

func snapshot(ctx context.Context, dir, path string) error {
	conf, err := loadConfig(dir)
	if err != nil {
		return err
	}
	accounts, err := loadAccounts(ctx, dir)
	if err != nil {
		return err
	}
	state := newState(conf, accounts, nil)
	store, err := openStore(filepath.Join(dir, "data"))
	if err != nil {
		return err
	}
	store.load(choicesFile, &state.Choices)
	for _, a := range accounts {
		agenda, err := currentAgenda(ctx, a, state.Choices)
		if err != nil {
			log.Print(err)
		}
		state.setAgenda(a.Name, agenda, err)
	}
	for place := range state.Weather {
		w, err := fetchWeather(ctx, conf, place)
		if err != nil {
			log.Print(err)
		}
		state.setWeather(place, w, err)
	}

	state.Now = time.Now()
	canvas := newCanvas()
	canvas.render(state)
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	return errors.Join(png.Encode(file, canvas.RGBA), file.Close())
}
