package main

import (
	"encoding/binary"
	"image"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"
)

// rawEvents encodes events of type, code and value like the kernel does.
func rawEvents(events ...[3]int) []byte {
	var buf []byte
	for _, e := range events {
		buf = append(buf, make([]byte, inputTimeSize)...)
		buf = binary.LittleEndian.AppendUint16(buf, uint16(e[0]))
		buf = binary.LittleEndian.AppendUint16(buf, uint16(e[1]))
		buf = binary.LittleEndian.AppendUint32(buf, uint32(int32(e[2])))
	}
	return buf
}

func key(code, value int) [3]int { return [3]int{eventKey, code, value} }

var syn = [3]int{eventSync, 0, 0}

func TestDecodeTouch(t *testing.T) {
	d := decoder{x: axis{0, 4095}, y: axis{0, 4095}}
	d.at = image.Pt(2048, 2048)
	touch := func(events ...[3]int) []Input { return d.decode(rawEvents(append(events, syn)...)) }

	// The button may come before the position.
	got := touch(key(buttonTouch, 1), [3]int{eventAbsolute, axisX, 4095}, [3]int{eventAbsolute, axisY, 0})
	if want := []Input{{Kind: touched, Point: image.Pt(1919, 0)}}; !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	got = touch([3]int{eventAbsolute, axisX, 100})
	if want := []Input{{Kind: touchMoved, Point: image.Pt(46, 0)}}; !slices.Equal(got, want) {
		t.Errorf("moving the finger gave %+v", got)
	}
	if got := touch([3]int{eventAbsolute, axisX, 99}); len(got) != 0 {
		t.Errorf("less than a pixel gave %+v", got)
	}
	if got := touch(key(buttonTouch, 0)); !slices.Equal(got, []Input{{Kind: released}}) {
		t.Errorf("lifting the finger gave %+v", got)
	}
	if got := touch([3]int{eventAbsolute, axisX, 100}); len(got) != 0 {
		t.Errorf("a position without a finger gave %+v", got)
	}
	// Unchanged coordinates are not repeated by the kernel.
	got = touch(key(buttonTouch, 1))
	if want := []Input{{Kind: touched, Point: image.Pt(46, 0)}}; !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestDecodeMouse(t *testing.T) {
	var d decoder
	got := d.decode(rawEvents([3]int{eventRelative, axisX, 5}, [3]int{eventRelative, axisY, -3}, syn, key(buttonLeft, 1), syn, key(buttonLeft, 0), syn))
	want := []Input{{Kind: mouseMoved, Point: image.Pt(5, -3)}, {Kind: mouseClicked}, {Kind: released}}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestDecodeKeyboard(t *testing.T) {
	var d decoder
	got := d.decode(rawEvents(
		key(codeShift, 1), syn, key(35, 1), syn, key(35, 0), syn, key(codeShift, 0), syn, // H
		key(23, 1), syn, key(23, 2), syn, // i, held down
		key(57, 1), syn, key(14, 1), syn, key(28, 1), syn, key(106, 1), syn,
		key(200, 1), syn, // unknown
	))
	var typedKeys []rune
	for _, input := range got {
		typedKeys = append(typedKeys, input.Key)
	}
	if want := []rune{'H', 'i', 'i', ' ', keyBack, keyEnter, keyRight}; !slices.Equal(typedKeys, want) {
		t.Errorf("got %q, want %q", typedKeys, want)
	}
}

// TestInputs plugs a device in, uses it, unplugs it and plugs it in again.
func TestInputs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "event0")
	in := &Inputs{Pattern: filepath.Join(filepath.Dir(path), "event*"), C: make(chan Input)}
	in.Scan() // nothing there yet
	for range 2 {
		if err := syscall.Mkfifo(path, 0o600); err != nil {
			t.Fatal(err)
		}
		in.Scan()
		in.Scan() // must not read the device twice
		device, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		device.Write(rawEvents(key(30, 1), syn))
		select {
		case input := <-in.C:
			if input != (Input{Kind: typed, Key: 'a'}) {
				t.Errorf("got %+v", input)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the key did not arrive")
		}
		os.Remove(path)
		device.Close()
		for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
			if _, reading := in.open.Load(path); !reading {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("the unplugged device is still open")
			}
		}
	}
}
