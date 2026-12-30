package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// Screen writes finished pictures to a Linux framebuffer, so neither a desktop
// nor a browser has to run.
type Screen struct {
	device *os.File
	stride int // bytes per line in the framebuffer
	depth  int // bits per pixel
	line   []byte
}

// openScreen opens device, e.g. /dev/fb0, whose properties the kernel lists in
// the info directory, e.g. /sys/class/graphics/fb0.
func openScreen(device, info string) (*Screen, error) {
	read := func(name string) (string, error) {
		data, err := os.ReadFile(filepath.Join(info, name))
		return strings.TrimSpace(string(data)), err
	}
	size, err := read("virtual_size")
	if err != nil {
		return nil, fmt.Errorf("no screen found: %w", err)
	}
	if want := fmt.Sprintf("%d,%d", screenWidth, screenHeight); size != want {
		return nil, fmt.Errorf("the screen is %s pixels, but it has to be %s", size, want)
	}
	s := &Screen{}
	for name, value := range map[string]*int{"stride": &s.stride, "bits_per_pixel": &s.depth} {
		text, err := read(name)
		if err != nil {
			return nil, err
		}
		if *value, err = strconv.Atoi(text); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	if s.depth != 32 && s.depth != 16 {
		return nil, fmt.Errorf("unsupported color depth: %d bits", s.depth)
	}
	if s.stride < screenWidth*s.depth/8 {
		return nil, fmt.Errorf("unexpected line length: %d bytes", s.stride)
	}
	s.line = make([]byte, screenWidth*s.depth/8)
	s.device, err = os.OpenFile(device, os.O_WRONLY, 0)
	return s, err
}

func (s *Screen) Close() error { return s.device.Close() }

// Show copies a picture to the place on the screen given by its bounds.
func (s *Screen) Show(img *image.RGBA) error {
	area := img.Rect.Intersect(image.Rect(0, 0, screenWidth, screenHeight))
	line := s.line[:area.Dx()*s.depth/8]
	for y := area.Min.Y; y < area.Max.Y; y++ {
		convertLine(line, img.Pix[img.PixOffset(area.Min.X, y):], s.depth)
		if _, err := s.device.WriteAt(line, int64(y*s.stride+area.Min.X*s.depth/8)); err != nil {
			return err
		}
	}
	return nil
}

// convertLine turns RGBA pixels into the kernel's XRGB8888 or RGB565 layout,
// both little endian. It fills dst.
func convertLine(dst, rgba []byte, depth int) {
	if depth == 32 {
		for i := 0; i+4 <= len(dst); i += 4 {
			p := rgba[i : i+4 : i+4]
			dst[i], dst[i+1], dst[i+2], dst[i+3] = p[2], p[1], p[0], 0xFF
		}
		return
	}
	for i := 0; i+2 <= len(dst); i += 2 {
		p := rgba[2*i : 2*i+4 : 2*i+4]
		v := uint16(p[0]>>3)<<11 | uint16(p[1]>>2)<<5 | uint16(p[2]>>3)
		binary.LittleEndian.PutUint16(dst[i:], v)
	}
}

// From linux/kd.h.
const (
	kdSetMode     = 0x4B3A
	kdText        = 0
	kdGraphics    = 1
	kdSetKeyboard = 0x4B45
	kdUnicode     = 3
	kdOff         = 4
)

// takeConsole claims the text console on standard input: the kernel then draws
// neither its cursor nor messages over the calendar, and keys typed into the
// calendar do not reach the console, where Ctrl+Z would stop the program.
func takeConsole() error {
	return errors.Join(setConsole(kdSetMode, kdGraphics), setConsole(kdSetKeyboard, kdOff))
}

func releaseConsole() {
	setConsole(kdSetKeyboard, kdUnicode)
	setConsole(kdSetMode, kdText)
}

func setConsole(request, value uintptr) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, os.Stdin.Fd(), request, value); errno != 0 {
		return errno
	}
	return nil
}
