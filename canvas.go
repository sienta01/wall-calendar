package main

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

// The layout is drawn for exactly this screen size.
const (
	screenWidth  = 1920
	screenHeight = 1080
)

var (
	background = color.RGBA{0x12, 0x15, 0x1A, 0xFF}
	panel      = color.RGBA{0x1C, 0x21, 0x29, 0xFF}
	hairline   = color.RGBA{0x2D, 0x34, 0x3F, 0xFF}
	bright     = color.RGBA{0xF3, 0xF1, 0xEA, 0xFF}
	muted      = color.RGBA{0xA3, 0xAA, 0xB5, 0xFF}
	faint      = color.RGBA{0x74, 0x7D, 0x8B, 0xFF}
	accent     = color.RGBA{0xF4, 0xB9, 0x4E, 0xFF}
	nowRed     = color.RGBA{0xFF, 0x5C, 0x5C, 0xFF}
	okGreen    = color.RGBA{0x9C, 0xCC, 0x65, 0xFF}
	sunYellow  = color.RGBA{0xF9, 0xC8, 0x4A, 0xFF}
	moonGrey   = color.RGBA{0xD9, 0xDD, 0xE8, 0xFF}
	cloudGrey  = color.RGBA{0xB4, 0xBE, 0xCC, 0xFF}
	rainBlue   = color.RGBA{0x5F, 0xA8, 0xE6, 0xFF}
)

var (
	regular = mustParse(goregular.TTF)
	bold    = mustParse(gobold.TTF)
)

func mustParse(ttf []byte) *opentype.Font {
	f, err := opentype.Parse(ttf)
	if err != nil {
		panic(err)
	}
	return f
}

// printable drops characters the built-in fonts cannot draw and collapses line
// breaks and repeated spaces.
func printable(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	var kept strings.Builder
	for s != "" {
		size, emoji := nextSymbol(s)
		if r, _ := utf8.DecodeRuneInString(s); emoji != 0 || inTextFont(r) {
			kept.WriteString(s[:size])
		}
		s = s[size:]
	}
	return strings.Join(strings.Fields(kept.String()), " ")
}

type style struct {
	font *opentype.Font
	size float64
}

// hit is an area that reacts to a touch or a click.
type hit struct {
	area  image.Rectangle
	do    func(at image.Point)
	event *Event // that is there
}

type Canvas struct {
	*image.RGBA
	hits   []hit // of the picture drawn last, the topmost at the end
	drops  []drop
	drag   *Drag // nil if nothing is held
	faces  map[style]font.Face
	emojis map[emojiKey]*image.RGBA
	shape  vector.Rasterizer
}

func newCanvas() *Canvas {
	return &Canvas{
		RGBA:   image.NewRGBA(image.Rect(0, 0, screenWidth, screenHeight)),
		faces:  map[style]font.Face{},
		emojis: map[emojiKey]*image.RGBA{},
	}
}

func (c *Canvas) face(st style) font.Face {
	face, ok := c.faces[st]
	if !ok {
		var err error
		face, err = opentype.NewFace(st.font, &opentype.FaceOptions{Size: st.size, DPI: 72})
		if err != nil {
			panic(err) // cannot happen: the fonts are built in
		}
		c.faces[st] = face
	}
	return face
}

func (c *Canvas) onTap(area image.Rectangle, do func(at image.Point)) {
	c.hits = append(c.hits, hit{area: area, do: do})
}

// onEvent is onTap for an event, which can also be dragged from there.
func (c *Canvas) onEvent(area image.Rectangle, e Event, do func(at image.Point)) {
	c.hits = append(c.hits, hit{area, do, &e})
}

func (c *Canvas) hitAt(at image.Point) *hit {
	for i := len(c.hits) - 1; i >= 0; i-- {
		if at.In(c.hits[i].area) {
			return &c.hits[i]
		}
	}
	return nil
}

// tap runs what is at a point of the picture.
func (c *Canvas) tap(at image.Point) {
	if h := c.hitAt(at); h != nil {
		h.do(at)
	}
}

// window clears an area for a window. What is behind it no longer reacts.
func (c *Canvas) window(area image.Rectangle) {
	c.hits, c.drops = c.hits[:0], c.drops[:0]
	c.rect(hairline, area.Min.X-3, area.Min.Y-3, area.Dx()+6, area.Dy()+6)
	c.rect(background, area.Min.X, area.Min.Y, area.Dx(), area.Dy())
}

// button draws a button with a text in the middle. A strong one stands out.
func (c *Canvas) button(area image.Rectangle, label string, strong bool, do func(at image.Point)) {
	fill, col := panel, bright
	if strong {
		fill, col = accent, background
	}
	c.round(fill, float32(area.Min.X), float32(area.Min.Y), float32(area.Dx()), float32(area.Dy()), 8)
	st := c.shrink(style{regular, min(float64(area.Dy())*0.5, 32)}, label, area.Dx()-12)
	middle := area.Min.Add(area.Size().Div(2))
	c.textCenter(st, col, middle.X, middle.Y+int(st.size*0.35), label)
	c.onTap(area, do)
}

// toggle draws a button with a box that is ticked or empty.
func (c *Canvas) toggle(area image.Rectangle, label string, on bool, do func(at image.Point)) {
	c.button(area, "", false, do)
	x, y := float32(area.Min.X)+18, float32(area.Min.Y+area.Dy()/2)
	c.round(faint, x, y-14, 28, 28, 6)
	if on {
		c.round(accent, x, y-14, 28, 28, 6)
		c.line(background, x+7, y, x+12, y+6, 4)
		c.line(background, x+12, y+6, x+21, y-6, 4)
	} else {
		c.round(panel, x+3, y-11, 22, 22, 4)
	}
	st := c.shrink(style{regular, 28}, label, area.Dx()-72)
	c.text(st, bright, area.Min.X+60, int(y)+10, label)
}

// shrink returns st, or a smaller size of it in which s is at most max wide.
func (c *Canvas) shrink(st style, s string, max int) style {
	if w := c.width(st, s); w > max {
		st.size = math.Floor(st.size * float64(max) / float64(w))
	}
	return st
}

func (c *Canvas) width(st style, s string) int {
	return c.write(nil, st, color.RGBA{}, 0, 0, s)
}

// text draws s with its baseline at y and returns the x where it ends.
func (c *Canvas) text(st style, col color.RGBA, x, y int, s string) int {
	return c.write(c.RGBA, st, col, x, y, s)
}

// write draws s on dst, or only measures it if dst is nil.
func (c *Canvas) write(dst *image.RGBA, st style, col color.RGBA, x, y int, s string) int {
	d := font.Drawer{Src: image.NewUniform(col), Face: c.face(st), Dot: fixed.P(x, y)}
	text := func(s string) {
		if dst == nil {
			d.Dot.X += d.MeasureString(s)
		} else if s != "" {
			d.Dst = dst
			d.DrawString(s)
		}
	}
	start := 0 // of the text since the last emoji
	for i := 0; i < len(s); {
		size, emoji := nextSymbol(s[i:])
		if emoji != 0 {
			text(s[start:i])
			if dst != nil {
				c.emoji(dst, st, col, d.Dot.X.Round(), y, emoji)
			}
			width, _ := emojiSize(st)
			d.Dot.X += fixed.I(width)
			start = i + size
		}
		i += size
	}
	text(s[start:])
	return d.Dot.X.Ceil()
}

func (c *Canvas) textRight(st style, col color.RGBA, right, y int, s string) {
	c.text(st, col, right-c.width(st, s), y, s)
}

func (c *Canvas) textCenter(st style, col color.RGBA, x, y int, s string) {
	c.text(st, col, x-c.width(st, s)/2, y, s)
}

// textCut draws s and cuts it off at right.
func (c *Canvas) textCut(st style, col color.RGBA, x, y, right int, s string) {
	area := c.SubImage(image.Rect(0, 0, right, screenHeight)).(*image.RGBA)
	c.write(area, st, col, x, y, s)
}

// split breaks s after the last word that fits into max pixels. A first word
// that is too long is shortened instead.
func (c *Canvas) split(st style, s string, max int) (line, rest string) {
	if c.width(st, s) <= max {
		return s, ""
	}
	for i, r := range s {
		if r == ' ' {
			if c.width(st, s[:i]) > max {
				break
			}
			line, rest = s[:i], s[i+1:]
		}
	}
	if line == "" {
		return c.fit(st, s, max), ""
	}
	return line, rest
}

// fit shortens s with an ellipsis until it is at most max pixels wide.
func (c *Canvas) fit(st style, s string, max int) string {
	if c.width(st, s) <= max {
		return s
	}
	var ends []int // of the symbols, so that no emoji is cut apart
	for end := 0; end < len(s); {
		ends = append(ends, end)
		size, _ := nextSymbol(s[end:])
		end += size
	}
	short, long := 0, len(ends)
	for long-short > 1 {
		half := (short + long) / 2
		if c.width(st, s[:ends[half]]+"…") <= max {
			short = half
		} else {
			long = half
		}
	}
	return strings.TrimRight(s[:ends[short]], " ") + "…"
}

func (c *Canvas) rect(col color.RGBA, x, y, w, h int) {
	draw.Draw(c.RGBA, image.Rect(x, y, x+w, y+h), image.NewUniform(col), image.Point{}, draw.Src)
}

// fill paints a shape. The path uses coordinates relative to bounds, which have
// to be inside the picture: the rasterizer does not clip.
func (c *Canvas) fill(col color.RGBA, bounds image.Rectangle, path func(z *vector.Rasterizer)) {
	c.shape.Reset(bounds.Dx(), bounds.Dy())
	path(&c.shape)
	c.shape.ClosePath()
	c.shape.Draw(c.RGBA, bounds, image.NewUniform(col), image.Point{})
}

// round paints a rectangle with rounded corners of radius r.
func (c *Canvas) round(col color.RGBA, x, y, w, h, r float32) {
	bounds := image.Rect(int(x), int(y), int(x+w)+1, int(y+h)+1)
	c.fill(col, bounds, func(z *vector.Rasterizer) {
		x, y := x-float32(bounds.Min.X), y-float32(bounds.Min.Y)
		k := r * 0.4477 // distance of the curve's control points from the corner
		z.MoveTo(x+r, y)
		z.LineTo(x+w-r, y)
		z.CubeTo(x+w-k, y, x+w, y+k, x+w, y+r)
		z.LineTo(x+w, y+h-r)
		z.CubeTo(x+w, y+h-k, x+w-k, y+h, x+w-r, y+h)
		z.LineTo(x+r, y+h)
		z.CubeTo(x+k, y+h, x, y+h-k, x, y+h-r)
		z.LineTo(x, y+r)
		z.CubeTo(x, y+k, x+k, y, x+r, y)
	})
}

func (c *Canvas) disc(col color.RGBA, x, y, r float32) {
	c.round(col, x-r, y-r, 2*r, 2*r, r)
}

// line paints a straight stroke with round ends.
func (c *Canvas) line(col color.RGBA, x1, y1, x2, y2, width float32) {
	r := width / 2
	length := float32(math.Hypot(float64(x2-x1), float64(y2-y1)))
	nx, ny := (y1-y2)/length*r, (x2-x1)/length*r
	left, top := min(x1, x2)-r, min(y1, y2)-r
	bounds := image.Rect(int(left), int(top), int(max(x1, x2)+r)+2, int(max(y1, y2)+r)+2)
	ox, oy := float32(bounds.Min.X), float32(bounds.Min.Y)
	c.fill(col, bounds, func(z *vector.Rasterizer) {
		z.MoveTo(x1+nx-ox, y1+ny-oy)
		z.LineTo(x2+nx-ox, y2+ny-oy)
		z.LineTo(x2-nx-ox, y2-ny-oy)
		z.LineTo(x1-nx-ox, y1-ny-oy)
	})
	c.disc(col, x1, y1, r)
	c.disc(col, x2, y2, r)
}

// blend mixes share (0 to 1) of col into the base color.
func blend(base, col color.RGBA, share float64) color.RGBA {
	mix := func(a, b uint8) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*share) }
	return color.RGBA{mix(base.R, col.R), mix(base.G, col.G), mix(base.B, col.B), 0xFF}
}

func pointerArea(at image.Point) image.Rectangle {
	return image.Rect(at.X-2, at.Y-2, at.X+22, at.Y+30)
}

// withPointer returns the part of the picture around the mouse pointer with the
// pointer on it. The picture itself stays without it. At the edges the part
// reaches beyond the picture.
func (c *Canvas) withPointer(at image.Point) *image.RGBA {
	area := pointerArea(at)
	part := c.withGhost(area)
	arrow := func(col color.RGBA, grow float32) {
		x, y := float32(at.X-area.Min.X), float32(at.Y-area.Min.Y)
		part.fill(col, area, func(z *vector.Rasterizer) {
			z.MoveTo(x-grow, y-grow*2)
			z.LineTo(x+16+grow*2, y+17+grow)
			z.LineTo(x+7+grow, y+18+grow)
			z.LineTo(x-grow, y+24+grow*2)
		})
	}
	arrow(background, 1)
	arrow(bright, 0)
	return part.RGBA
}
