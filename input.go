package main

import (
	"encoding/binary"
	"image"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"unsafe"
)

type inputKind int

const (
	mouseMoved   inputKind = iota // by Point
	mouseClicked                  // where the pointer is
	touched                       // at Point
	touchMoved                    // to Point
	released                      // the finger or the mouse button
	typed                         // Key
)

type Input struct {
	Kind  inputKind
	Point image.Point
	Key   rune
}

// Keys without a character. Enter, backspace and escape use their ASCII codes.
const (
	keyLeft  rune = -1
	keyRight rune = -2
	keyEnter rune = '\n'
	keyBack  rune = '\b'
	keyEsc   rune = 0x1B
)

// From linux/input-event-codes.h.
const (
	eventSync, eventKey, eventRelative, eventAbsolute = 0, 1, 2, 3

	axisX, axisY          = 0, 1
	buttonLeft            = 0x110
	buttonTouch           = 0x14A
	codeShift, codeShift2 = 42, 54
)

// keymap is the US layout: the character without and with shift.
var keymap = func() map[uint16][2]rune {
	keys := map[uint16][2]rune{
		1: {keyEsc, keyEsc}, 14: {keyBack, keyBack}, 28: {keyEnter, keyEnter}, 96: {keyEnter, keyEnter},
		57: {' ', ' '}, 43: {'\\', '|'}, 105: {keyLeft, keyLeft}, 106: {keyRight, keyRight},
	}
	for _, row := range []struct {
		first          uint16
		plain, shifted string
	}{
		{2, "1234567890-=", "!@#$%^&*()_+"},
		{16, "qwertyuiop[]", "QWERTYUIOP{}"},
		{30, "asdfghjkl;'`", "ASDFGHJKL:\"~"},
		{44, "zxcvbnm,./", "ZXCVBNM<>?"},
	} {
		for i := range row.plain {
			keys[row.first+uint16(i)] = [2]rune{rune(row.plain[i]), rune(row.shifted[i])}
		}
	}
	return keys
}()

// axis is the range of positions a touchscreen reports in one direction.
type axis struct{ min, max int }

// decoder turns the raw events of one device into inputs.
type decoder struct {
	x, y        axis // zero for devices without absolute positions
	at, moved   image.Point
	last        image.Point // of the finger, on the screen
	down, up    bool        // since the last sync
	held, shift bool
}

// A struct input_event is a time of two C longs, then type and code (16 bits
// each) and value (32 bits).
const (
	inputTimeSize  = 2 * strconv.IntSize / 8
	inputEventSize = inputTimeSize + 8
)

func (d *decoder) decode(buf []byte) []Input {
	var inputs []Input
	for ; len(buf) >= inputEventSize; buf = buf[inputEventSize:] {
		e := buf[inputTimeSize:]
		kind, code := binary.LittleEndian.Uint16(e), binary.LittleEndian.Uint16(e[2:])
		value := int(int32(binary.LittleEndian.Uint32(e[4:])))
		switch {
		case kind == eventRelative && code == axisX:
			d.moved.X += value
		case kind == eventRelative && code == axisY:
			d.moved.Y += value
		case kind == eventAbsolute && code == axisX:
			d.at.X = value
		case kind == eventAbsolute && code == axisY:
			d.at.Y = value
		case kind == eventKey && (code == buttonLeft || code == buttonTouch):
			d.down, d.up = d.down || value == 1, d.up || value == 0
		case kind == eventKey && (code == codeShift || code == codeShift2):
			d.shift = value != 0
		case kind == eventKey && value != 0: // pressed or repeating
			if key, known := keymap[code]; known {
				r := key[0]
				if d.shift {
					r = key[1]
				}
				inputs = append(inputs, Input{Kind: typed, Key: r})
			}
		case kind == eventSync:
			// The position can follow the button, so both count only now.
			if d.moved != (image.Point{}) {
				inputs = append(inputs, Input{Kind: mouseMoved, Point: d.moved})
			}
			if d.down {
				press := d.press()
				inputs = append(inputs, press)
				d.held, d.last = true, press.Point
			} else if at := d.press(); d.held && at.Kind == touched && at.Point != d.last {
				inputs = append(inputs, Input{Kind: touchMoved, Point: at.Point})
				d.last = at.Point
			}
			if d.up {
				inputs = append(inputs, Input{Kind: released})
				d.held = false
			}
			d.moved, d.down, d.up = image.Point{}, false, false
		}
	}
	return inputs
}

func (d *decoder) press() Input {
	if d.x.max <= d.x.min || d.y.max <= d.y.min {
		return Input{Kind: mouseClicked}
	}
	scale := func(value int, a axis, size int) int {
		return min(max((value-a.min)*size/(a.max-a.min+1), 0), size-1)
	}
	return Input{Kind: touched, Point: image.Pt(scale(d.at.X, d.x, screenWidth), scale(d.at.Y, d.y, screenHeight))}
}

// absInfo asks the kernel for the range and the current position of an axis.
func absInfo(device *os.File, number uintptr) (a axis, value int) {
	var info [6]int32 // struct input_absinfo: value, minimum, maximum, ...
	raw, err := device.SyscallConn()
	if err != nil {
		return a, 0
	}
	const eviocgabs = 0x80184540
	var errno syscall.Errno
	err = raw.Control(func(fd uintptr) {
		_, _, errno = syscall.Syscall(syscall.SYS_IOCTL, fd, eviocgabs+number, uintptr(unsafe.Pointer(&info)))
	})
	if err != nil || errno != 0 {
		return axis{}, 0
	}
	return axis{int(info[1]), int(info[2])}, int(info[0])
}

// Inputs reads all touchscreens, mice and keyboards.
type Inputs struct {
	Pattern string // e.g. /dev/input/event*
	C       chan Input
	open    sync.Map
	warn    sync.Once
}

// Scan starts reading devices that were plugged in since the last call.
func (in *Inputs) Scan() {
	paths, _ := filepath.Glob(in.Pattern)
	for _, path := range paths {
		if _, reading := in.open.LoadOrStore(path, true); !reading {
			go in.read(path)
		}
	}
}

func (in *Inputs) read(path string) {
	defer in.open.Delete(path) // unplugged, or not readable yet
	device, err := os.Open(path)
	if err != nil {
		in.warn.Do(func() { log.Printf("touch, mouse and keyboard: %v", err) })
		return
	}
	defer device.Close()
	var d decoder
	// The kernel reports a position only when it changes, so the first touch
	// needs the values from before.
	d.x, d.at.X = absInfo(device, axisX)
	d.y, d.at.Y = absInfo(device, axisY)
	buf := make([]byte, 64*inputEventSize)
	for {
		n, err := device.Read(buf)
		if err != nil {
			return
		}
		for _, input := range d.decode(buf[:n]) {
			in.C <- input
		}
	}
}
