package main

import (
	_ "embed"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"
	"unicode/utf8"

	xdraw "golang.org/x/image/draw"
)

// The font package cannot read color fonts, so this file reads the parts of
// Noto Color Emoji that are needed: which characters have a picture (table
// cmap), which sequences, such as flags and families, share one (GSUB), and the
// pictures (CBLC and CBDT). As a string the font stays in the program file, and
// only the pages in use take up memory.
//
//go:embed emoji/NotoColorEmoji.ttf
var emojiData string

var emojis = openEmoji(emojiData)

type emojiFont struct {
	data      string
	groups    int // of characters, in cmap
	ligatures int // the table with the sequences, in GSUB
	index     int // the list of pictures, in CBLC
	pictures  int // CBDT
}

func openEmoji(data string) *emojiFont {
	f := &emojiFont{data: data}
	for i := range f.u16(4) {
		entry := 12 + 16*i
		table := f.u32(entry + 8)
		switch data[entry : entry+4] {
		case "cmap":
			for j := range f.u16(table + 2) {
				if sub := table + f.u32(table+4+8*j+4); f.u16(sub) == 12 {
					f.groups = sub + 12
				}
			}
		case "GSUB":
			lookups := table + f.u16(table+8)
			lookup := lookups + f.u16(lookups+2) // the first has all sequences
			f.ligatures = lookup + f.u16(lookup+6)
		case "CBLC":
			f.index = table + 8 // the only size
		case "CBDT":
			f.pictures = table
		}
	}
	return f
}

func (f *emojiFont) u16(at int) int { return int(f.data[at])<<8 | int(f.data[at+1]) }
func (f *emojiFont) u32(at int) int { return f.u16(at)<<16 | f.u16(at+2) }

// glyph returns the number of a character's glyph, 0 if there is none.
func (f *emojiFont) glyph(r rune) int {
	low, high := 0, f.u32(f.groups)
	for low < high {
		middle := (low + high) / 2
		group := f.groups + 4 + 12*middle
		switch {
		case int(r) < f.u32(group):
			high = middle
		case int(r) > f.u32(group+4):
			low = middle + 1
		default:
			return f.u32(group+8) + int(r) - f.u32(group)
		}
	}
	return 0
}

// picture returns the PNG file of a glyph, "" if it has none.
func (f *emojiFont) picture(glyph int) string {
	list := f.index - 8 + f.u32(f.index)
	for i := range f.u32(f.index + 8) {
		entry := list + 8*i
		first, last := f.u16(entry), f.u16(entry+2)
		if glyph < first || glyph > last {
			continue
		}
		sub := list + f.u32(entry+4)
		offsets := sub + 8 + 4*(glyph-first)
		from, to := f.u32(offsets), f.u32(offsets+4)
		const metrics = 5
		if to-from <= metrics+4 {
			return ""
		}
		at := f.pictures + f.u32(sub+4) + from + metrics
		return f.data[at+4 : at+4+f.u32(at)]
	}
	return ""
}

// sequence finds the first sequence that glyphs start with, which is the
// longest. It returns its glyph and how many glyphs it replaces.
func (f *emojiFont) sequence(glyphs []int) (glyph, count int) {
	coverage := f.ligatures + f.u16(f.ligatures+2)
	set := -1
	for i := range f.u16(coverage + 2) {
		if f.u16(coverage) == 1 {
			if f.u16(coverage+4+2*i) == glyphs[0] {
				set = i
				break
			}
		} else if r := coverage + 4 + 6*i; glyphs[0] >= f.u16(r) && glyphs[0] <= f.u16(r+2) {
			set = f.u16(r+4) + glyphs[0] - f.u16(r)
			break
		}
	}
	if set < 0 {
		return 0, 0
	}
	sequences := f.ligatures + f.u16(f.ligatures+6+2*set)
next:
	for i := range f.u16(sequences) {
		sequence := sequences + f.u16(sequences+2+2*i)
		count := f.u16(sequence + 2)
		if count > len(glyphs) {
			continue
		}
		for j := 1; j < count; j++ {
			if f.u16(sequence+2+2*j) != glyphs[j] {
				continue next
			}
		}
		return f.u16(sequence), count
	}
	return 0, 0
}

const (
	asEmoji       = '\uFE0F' // follows characters that exist as text too
	longestEmoji  = 10       // characters, without asEmoji
	pictureWidth  = 136
	pictureHeight = 128
	pictureAscent = 101 // above the baseline
)

// nextSymbol returns the size in bytes of what s starts with: an emoji, with
// the number of its glyph, or one other character, with 0.
func nextSymbol(s string) (size, glyph int) {
	first, size := utf8.DecodeRuneInString(s)
	next, _ := utf8.DecodeRuneInString(s[size:])
	if next < 0x80 && first < 0x2000 || first < 0x80 && next != asEmoji && next != '\u20E3' {
		return size, 0 // the usual case
	}
	start := emojis.glyph(first)
	if start == 0 {
		return size, 0
	}
	var glyphs, ends [longestEmoji]int
	count, end := 0, 0
	for end < len(s) {
		r, n := utf8.DecodeRuneInString(s[end:])
		if r != asEmoji {
			g := emojis.glyph(r)
			if g == 0 || count == longestEmoji {
				break
			}
			glyphs[count] = g
			count++
		}
		end += n
		ends[count-1] = end
	}
	if glyph, n := emojis.sequence(glyphs[:count]); n > 0 {
		return ends[n-1], glyph
	}
	// Alone, digits are always text. Other characters that the text font has
	// are emoji only on request.
	if first < 0x80 || next != asEmoji && inTextFont(first) || emojis.picture(start) == "" {
		return size, 0
	}
	return ends[0], start
}

func inTextFont(r rune) bool {
	glyph, err := regular.GlyphIndex(nil, r)
	return err == nil && glyph != 0
}

type emojiKey struct{ glyph, height int }

// emojiSize fits an emoji to a text size.
func emojiSize(st style) (width, height int) {
	height = int(st.size*1.1 + 0.5)
	return height * pictureWidth / pictureHeight, height
}

// emoji draws an emoji with its baseline at y, dimmed like faint text.
func (c *Canvas) emoji(dst *image.RGBA, st style, col color.RGBA, x, y, glyph int) {
	width, height := emojiSize(st)
	key := emojiKey{glyph, height}
	small := c.emojis[key]
	if small == nil {
		if len(c.emojis) >= 200 { // months of new events must not fill the memory
			clear(c.emojis)
		}
		small = image.NewRGBA(image.Rect(0, 0, width, height))
		if large, err := png.Decode(strings.NewReader(emojis.picture(glyph))); err == nil {
			xdraw.CatmullRom.Scale(small, small.Bounds(), large, large.Bounds(), draw.Src, nil)
		}
		c.emojis[key] = small
	}
	opacity := uint8(0xFF)
	if col == faint {
		opacity = 0x70
	}
	at := image.Pt(x, y-height*pictureAscent/pictureHeight)
	draw.DrawMask(dst, small.Bounds().Add(at), small, image.Point{}, image.NewUniform(color.Alpha{opacity}), image.Point{}, draw.Over)
}
