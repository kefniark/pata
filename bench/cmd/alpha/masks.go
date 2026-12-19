package main

import "math"

func channel(x float64) byte { return byte(max(0, min(255, 255*x+0.5))) }

func generate(name string, w, h, count int) []byte {
	src := make([]byte, 4*w*h*count)
	for i := range count {
		t := float64(i) * .13
		for row := range h {
			y := (float64(row)+.5)/float64(h) - .5
			for col := range w {
				x := (float64(col)+.5-float64(w)/2)/float64(h) - .18*math.Sin(t)
				p := src[4*((i*h+row)*w+col):]
				r, g, b, a := .98, .55, .16, 0.
				switch name {
				case "hard", "antialiased":
					d := (.3 - math.Hypot(x, y)) * float64(h)
					if name == "hard" {
						if d > 0 {
							a = 1
						}
					} else {
						a = d + .5
					}
				case "smoke":
					v := .78 + .12*math.Sin(19*y+2*t+math.Cos(17*x)) + .1*math.Cos(27*x+9*y+t)
					a = v * (1 - 4*x*x - 5*y*y)
					r, g, b = .64, .72, .83
				case "fire":
					z := .5 + y
					v := math.Sin(32*x+4*t+math.Cos(19*y+t)) + .5*math.Cos(61*x-12*y-7*t)
					a = 2*z - 10*x*x + .26*v - .4
					g, b = .35+.45*a, .22*a
				case "shadow":
					r, g, b = 0, 0, 0
					a = .54 * (1 - 5*x*x - 55*y*y)
				case "layers":
					if math.Abs(x) < .4 && math.Abs(y) < .26 {
						a = .37
					}
					if math.Hypot(x+.32*math.Sin(t), y-.12) < .3 {
						a += .6 * (1 - a)
					}
				}
				p[0], p[1], p[2], p[3] = channel(r), channel(g), channel(b), channel(a)
			}
		}
	}
	return src
}
