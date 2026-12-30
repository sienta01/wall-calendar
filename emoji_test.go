package main

import (
	"image/png"
	"strings"
	"testing"
)

// TestEmojiFont reads every picture of the font.
func TestEmojiFont(t *testing.T) {
	pictures := 0
	for glyph := range 5000 {
		data := emojis.picture(glyph)
		if data == "" {
			continue
		}
		pictures++
		if conf, err := png.DecodeConfig(strings.NewReader(data)); err != nil || conf.Width != pictureWidth || conf.Height != pictureHeight {
			t.Fatalf("glyph %d: %+v, %v", glyph, conf, err)
		}
	}
	if pictures < 3900 {
		t.Errorf("only %d pictures", pictures)
	}
}

func TestNextSymbol(t *testing.T) {
	for _, c := range []struct {
		text  string
		emoji bool
	}{
		{"😀", true}, {"❤️", true}, {"👍🏽", true}, {"🇮🇩", true}, {"1️⃣", true}, {"#⃣", true}, {"👨‍👩‍👧‍👦", true},
		{"🏃🏽‍♀️", true}, {"🏴󠁧󠁢󠁥󠁮󠁧󠁿", true}, {"🧑🏻‍❤️‍💋‍🧑🏿", true}, {"🏳️‍🌈", true},
		{"a", false}, {"1", false}, {"é", false}, {"–", false}, {"日", false}, {"©", false}, {"\xff", false},
	} {
		// What follows must not matter, neither text nor another emoji.
		for _, rest := range []string{"", " x", "1", "é", "🎂"} {
			size, glyph := nextSymbol(c.text + rest)
			if size != len(c.text) || (glyph != 0) != c.emoji {
				t.Errorf("%q before %q: size %d of %d, glyph %d", c.text, rest, size, len(c.text), glyph)
			}
			if c.emoji && emojis.picture(glyph) == "" {
				t.Errorf("%q has no picture", c.text)
			}
		}
	}
}

func TestEmojiStayWhole(t *testing.T) {
	const family = "👨‍👩‍👧‍👦"
	c, st := newCanvas(), style{regular, 20}
	title := strings.Repeat(family, 6)
	for width := 30; width < c.width(st, title); width += 5 {
		short := strings.TrimSuffix(c.fit(st, title, width), "…")
		if strings.ReplaceAll(short, family, "") != "" {
			t.Fatalf("an emoji was cut at %d pixels: %q", width, short)
		}
		if w := c.width(st, short+"…"); w > width {
			t.Fatalf("%d pixels wide, only %d fit", w, width)
		}
	}
	f := &Form{title: "Ana 1" + family}
	f.key(keyBack)
	if f.title != "Ana 1" {
		t.Errorf("backspace left %q", f.title)
	}
}
