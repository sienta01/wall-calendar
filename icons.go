package main

import "math"

// icon draws a weather symbol centered on (x, y) in a square of the given size.
func (c *Canvas) icon(kind condition, daylight bool, x, y, size float32) {
	switch kind {
	case clearSky, mostlyClear:
		if daylight {
			c.sun(x, y, size)
		} else {
			c.moon(x, y, size)
		}
	case partlyCloudy:
		if daylight {
			c.sun(x+size*0.16, y-size*0.14, size*0.72)
		} else {
			c.moon(x+size*0.16, y-size*0.16, size*0.62)
		}
		c.cloud(x-size*0.06, y+size*0.12, size*0.84)
	case overcast, unknown:
		c.cloud(x, y, size)
	case fog:
		c.cloud(x, y-size*0.14, size*0.84)
		for i, half := range []float32{0.34, 0.26} {
			line := y + size*(0.26+0.13*float32(i))
			c.line(cloudGrey, x-size*half, line, x+size*half, line, size*0.05)
		}
	case drizzle, lightRain, rain, heavyRain, freezingRain, showers:
		c.cloud(x, y-size*0.12, size*0.88)
		for _, dx := range []float32{-0.2, 0.02, 0.24} {
			c.line(rainBlue, x+size*dx, y+size*0.24, x+size*(dx-0.07), y+size*0.42, size*0.05)
		}
	case snow, snowShowers:
		c.cloud(x, y-size*0.12, size*0.88)
		for i, dx := range []float32{-0.22, 0, 0.22} {
			c.disc(bright, x+size*dx, y+size*(0.28+0.1*float32(i%2)), size*0.045)
		}
	case thunderstorm:
		c.cloud(x, y-size*0.12, size*0.88)
		c.line(sunYellow, x+size*0.05, y+size*0.14, x-size*0.06, y+size*0.29, size*0.055)
		c.line(sunYellow, x-size*0.06, y+size*0.29, x+size*0.07, y+size*0.29, size*0.055)
		c.line(sunYellow, x+size*0.07, y+size*0.29, x-size*0.04, y+size*0.45, size*0.055)
	}
}

func (c *Canvas) sun(x, y, size float32) {
	c.disc(sunYellow, x, y, size*0.22)
	for i := range 8 {
		sin, cos := math.Sincos(float64(i) * math.Pi / 4)
		dx, dy := float32(cos)*size, float32(sin)*size
		c.line(sunYellow, x+dx*0.32, y+dy*0.32, x+dx*0.43, y+dy*0.43, size*0.05)
	}
}

func (c *Canvas) moon(x, y, size float32) {
	c.disc(moonGrey, x, y, size*0.34)
	c.disc(background, x+size*0.15, y-size*0.11, size*0.28)
}

func (c *Canvas) cloud(x, y, size float32) {
	c.disc(cloudGrey, x-size*0.2, y+size*0.06, size*0.17)
	c.disc(cloudGrey, x+size*0.03, y-size*0.07, size*0.25)
	c.disc(cloudGrey, x+size*0.27, y+size*0.08, size*0.15)
	c.round(cloudGrey, x-size*0.2, y, size*0.47, size*0.23, 0)
}
