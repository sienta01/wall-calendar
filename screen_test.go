package main

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// fakeScreen is a framebuffer in ordinary files.
func fakeScreen(t testing.TB, size string, depth, stride int) (*Screen, string, error) {
	t.Helper()
	dir := t.TempDir()
	device := filepath.Join(dir, "fb0")
	for name, value := range map[string]string{
		"fb0": "", "virtual_size": size + "\n",
		"bits_per_pixel": strconv.Itoa(depth) + "\n", "stride": strconv.Itoa(stride) + "\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := openScreen(device, dir)
	if err == nil {
		t.Cleanup(func() { s.Close() })
	}
	return s, device, err
}

func TestScreenShow(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, screenWidth, screenHeight))
	img.SetRGBA(1, 1, color.RGBA{0xFF, 0x80, 0x08, 0xFF})
	for _, c := range []struct {
		depth, stride int
		want          []byte
	}{
		{32, 7680, []byte{0x08, 0x80, 0xFF, 0xFF}},
		{32, 7936, []byte{0x08, 0x80, 0xFF, 0xFF}}, // padded lines
		{16, 3840, []byte{0x01, 0xFC}},             // 11111 100000 00001
	} {
		s, device, err := fakeScreen(t, "1920,1080", c.depth, c.stride)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Show(img); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(device)
		if err != nil {
			t.Fatal(err)
		}
		if want := c.stride*(screenHeight-1) + screenWidth*c.depth/8; len(data) != want {
			t.Errorf("%d bits: wrote %d bytes, want %d", c.depth, len(data), want)
		}
		pixel := data[c.stride+c.depth/8:][:c.depth/8]
		if string(pixel) != string(c.want) {
			t.Errorf("%d bits: pixel is % x, want % x", c.depth, pixel, c.want)
		}
	}
}

// TestScreenShowPart checks that a part lands in its place, as the mouse
// pointer needs it.
func TestScreenShowPart(t *testing.T) {
	s, device, err := fakeScreen(t, "1920,1080", 32, 7936)
	if err != nil {
		t.Fatal(err)
	}
	whole := image.NewRGBA(image.Rect(0, 0, screenWidth, screenHeight))
	if err := s.Show(whole); err != nil {
		t.Fatal(err)
	}
	part := image.NewRGBA(image.Rect(-5, -5, 3, 3)) // partly outside
	part.SetRGBA(2, 1, color.RGBA{1, 2, 3, 0xFF})
	if err := s.Show(part); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(device)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data[7936+8:][:4]); got != "\x03\x02\x01\xff" {
		t.Errorf("pixel is % x", got)
	}
	if want := 7936*(screenHeight-1) + 4*screenWidth; len(data) != want {
		t.Errorf("wrote %d bytes, want %d", len(data), want)
	}
}

func TestScreenRejectsOtherSizes(t *testing.T) {
	for _, c := range []struct {
		size          string
		depth, stride int
	}{{"1280,720", 32, 5120}, {"1920,1080", 24, 5760}, {"1920,1080", 32, 100}} {
		if _, _, err := fakeScreen(t, c.size, c.depth, c.stride); err == nil {
			t.Errorf("%+v was accepted", c)
		}
	}
}
