package main

import (
	"math"
	"math/rand"
)

// Drawings made up for screenshots (shots_test.go, storeshots.go). Nothing
// in the app calls them, and so they are not in it.

type sk struct {
	d   *Document
	rng *rand.Rand
}

func (k *sk) add(b Brush, size float32, pts []Point) {
	st := &Stroke{Brush: b, Size: size, Color: [3]float32{0.13, 0.13, 0.15}, Flow: 1.1, Pts: pts}
	if b == BrushInk {
		st.Color, st.Flow = [3]float32{0.05, 0.05, 0.08}, 8
	}
	st.build()
	k.d.Strokes = append(k.d.Strokes, st)
}

// line from a to b, a hand's wobble and pressure rising and falling.
func (k *sk) line(b Brush, size float32, x0, y0, x1, y1 float32, pr float32) {
	n := int(math.Hypot(float64(x1-x0), float64(y1-y0))/3) + 2
	j := float32(0.6)
	if b == BrushInk {
		j, n = 0.05, n/4+2
	}
	var pts []Point
	for i := 0; i <= n; i++ {
		t := float32(i) / float32(n)
		w := float32(math.Sin(float64(t) * math.Pi))
		pts = append(pts, Point{x0 + (x1-x0)*t + (k.rng.Float32()-0.5)*j, y0 + (y1-y0)*t + (k.rng.Float32()-0.5)*j, pr * (0.4 + 0.6*w)})
	}
	k.add(b, size, pts)
}

func (k *sk) ellipse(b Brush, size float32, cx, cy, rx, ry float32, pr float32) {
	var pts []Point
	a0 := k.rng.Float64() * 6
	for i := 0; i <= 72; i++ {
		a := a0 + float64(i)/68*2*math.Pi
		pts = append(pts, Point{cx + rx*float32(math.Cos(a)) + (k.rng.Float32()-0.5)*0.8, cy + ry*float32(math.Sin(a)) + (k.rng.Float32()-0.5)*0.8, pr})
	}
	k.add(b, size, pts)
}

func (k *sk) hatch(x0, y0, x1, y1 float32, gap float32, pr float32) {
	for x := x0; x < x1+(y1-y0); x += gap {
		ax, ay := x, y0
		bx, by := x-(y1-y0), y1
		if ax > x1 {
			ay += ax - x1
			ax = x1
		}
		if bx < x0 {
			by -= x0 - bx
			bx = x0
		}
		if ay < by {
			k.line(BrushPencil, 1.4, ax, ay, bx, by, pr)
		}
	}
}

// person: a head, a body and arms, in pencil, at (x, y) the head's middle.
func (k *sk) person(x, y, s float32) {
	k.ellipse(BrushPencil, 2, x, y, 14*s, 16*s, 0.6)
	k.line(BrushPencil, 2, x, y+16*s, x+2*s, y+70*s, 0.6)
	k.line(BrushPencil, 2, x+1*s, y+30*s, x-22*s, y+52*s, 0.5)
	k.line(BrushPencil, 2, x+1*s, y+30*s, x+26*s, y+44*s, 0.5)
	k.line(BrushPencil, 2, x+2*s, y+70*s, x-12*s, y+110*s, 0.5)
	k.line(BrushPencil, 2, x+2*s, y+70*s, x+16*s, y+110*s, 0.5)
	k.line(BrushPencil, 1.6, x-6*s, y-2*s, x-4*s, y+2*s, 0.7)
	k.line(BrushPencil, 1.6, x+5*s, y-2*s, x+7*s, y+2*s, 0.7)
}

// page: an A4 storyboard page with panels at (px, py), w wide.
func (k *sk) page(px, py, w float32, v int) {
	h := w * float32(math.Sqrt2)
	m := w * 0.08
	ix0, iy0, ix1, iy1 := px+m, py+m, px+w-m, py+h-m
	rows := []float32{0, 0.3, 0.62, 1}
	g := float32(6)
	for r := 0; r < 3; r++ {
		y0 := iy0 + (iy1-iy0)*rows[r] + g/2
		y1 := iy0 + (iy1-iy0)*rows[r+1] - g/2
		split := []float32{0.55, 0.4, 0.62}[(r+v)%3]
		cells := [][2]float32{{ix0, ix1}}
		if (r+v)%2 == 0 {
			sx := ix0 + (ix1-ix0)*split
			cells = [][2]float32{{sx + g/2, ix1}, {ix0, sx - g/2}}
		}
		for ci, c := range cells {
			x0, x1 := c[0], c[1]
			k.line(BrushInk, 2.2, x0, y0, x1, y0, 0.8)
			k.line(BrushInk, 2.2, x1, y0, x1, y1, 0.8)
			k.line(BrushInk, 2.2, x1, y1, x0, y1, 0.8)
			k.line(BrushInk, 2.2, x0, y1, x0, y0, 0.8)
			cx, cy := (x0+x1)/2, (y0+y1)/2
			switch (r*2 + ci + v) % 4 {
			case 0:
				k.person(cx-20, cy-30, 0.8)
				k.ellipse(BrushPencil, 1.6, x1-36, y0+30, 26, 18, 0.5)
				k.line(BrushPencil, 1.4, x1-44, y0+26, x1-26, y0+26, 0.5)
				k.line(BrushPencil, 1.4, x1-44, y0+34, x1-30, y0+34, 0.5)
			case 1:
				k.line(BrushPencil, 1.8, x0+8, cy+20, x1-8, cy+14, 0.6)
				k.hatch(x0+4, cy+24, x1-4, y1-4, 7, 0.4)
				k.ellipse(BrushPencil, 2, x0+(x1-x0)*0.7, y0+28, 14, 14, 0.5)
			case 2:
				k.person(cx-30, cy-26, 0.7)
				k.person(cx+30, cy-20, 0.7)
				k.ellipse(BrushPencil, 1.6, cx, y0+24, 30, 14, 0.5)
			case 3:
				k.ellipse(BrushPencil, 2.4, cx, cy, 34, 40, 0.7)
				k.line(BrushPencil, 1.8, cx-12, cy-6, cx-6, cy-6, 0.8)
				k.line(BrushPencil, 1.8, cx+8, cy-6, cx+14, cy-6, 0.8)
				k.line(BrushPencil, 1.8, cx-6, cy+16, cx+8, cy+18, 0.6)
				k.hatch(x0+4, y0+4, cx-40, y1-4, 6, 0.35)
			}
		}
	}
}

func storyboard() *Document {
	k := &sk{d: &Document{}, rng: rand.New(rand.NewSource(3))}
	w := float32(300)
	gap := w * 0.06
	for i := 0; i < 3; i++ {
		x := float32(700) - float32(i)*(w+gap)
		k.page(x, 120, w, i)
		k.d.Boards = append(k.d.Boards, Board{x, 120, w, w * float32(math.Sqrt2)})
	}
	return k.d
}

// curve is a hand's line through pts (x, y pairs), smooth between them,
// drawn times over, each a little off the one before.
func (k *sk) curve(b Brush, size, pr float32, times int, pts ...float32) {
	n := len(pts) / 2
	at := func(i int) (float32, float32) { i = min(max(i, 0), n-1); return pts[2*i], pts[2*i+1] }
	for range times {
		var out []Point
		ox, oy := (k.rng.Float32()-0.5)*2.4*float32(times-1), (k.rng.Float32()-0.5)*2.4*float32(times-1)
		ph := k.rng.Float64() * 6
		for i := range n - 1 {
			x0, y0 := at(i - 1)
			x1, y1 := at(i)
			x2, y2 := at(i + 1)
			x3, y3 := at(i + 2)
			steps := max(int(math.Hypot(float64(x2-x1), float64(y2-y1))/4), 2)
			for j := range steps {
				t := float32(j) / float32(steps)
				c := func(a, b, c, d float32) float32 {
					return 0.5 * (2*b + (c-a)*t + (2*a-5*b+4*c-d)*t*t + (3*b-a-3*c+d)*t*t*t)
				}
				u := (float64(i) + float64(t)) / float64(n-1)
				w := float32(math.Sin(u*9+ph)) * 0.7
				out = append(out, Point{c(x0, x1, x2, x3) + ox + w, c(y0, y1, y2, y3) + oy + w*0.6,
					pr * (0.55 + 0.45*float32(math.Sin(u*math.Pi))) * (0.9 + 0.2*k.rng.Float32())})
			}
		}
		k.add(b, size, out)
	}
}

// cat: a cat sitting beside a plant, its head's middle at (x, y).
func (k *sk) cat(x, y float32) {
	p := func(size, pr float32, times int, pts ...float32) {
		for i := range pts {
			pts[i] += []float32{x, y}[i%2]
		}
		k.curve(BrushPencil, size, pr, times, pts...)
	}
	// Head and ears.
	p(3, 0.7, 2, -62, -38, -80, -8, -72, 28, -40, 52, 0, 60, 40, 52, 72, 28, 80, -8, 62, -38)
	p(3, 0.7, 2, -64, -34, -70, -92, -58, -90, -26, -58)
	p(3, 0.7, 2, 64, -34, 70, -92, 58, -90, 26, -58)
	p(3, 0.65, 2, -28, -58, 0, -63, 28, -58)
	p(2, 0.4, 1, -58, -50, -60, -76, -40, -58)
	p(2, 0.4, 1, 58, -50, 60, -76, 40, -58)
	// Face.
	for _, s := range []float32{-1, 1} {
		p(4.5, 0.95, 2, s*32-5, -4, s*32-6, 4, s*32, 10, s*32+6, 4, s*32+5, -4, s*32, -8, s*32-5, -4)
		p(2, 0.6, 1, s*4, 24, s*10, 32, s*20, 28)
		for i := float32(0); i < 3; i++ {
			p(1.6, 0.5, 1, s*46, 18+i*7, s*80, 12+i*11, s*108, 10+i*15)
		}
	}
	p(4, 0.9, 2, -6, 16, 6, 16, 0, 23, -6, 16)
	p(2, 0.6, 1, 0, 22, 0, 28)
	for _, d := range []float32{-14, 0, 14} {
		p(4, 0.6, 1, d, -56, d*0.8, -34)
	}
	// Body, legs and tail.
	p(3, 0.7, 2, -46, 50, -66, 100, -84, 160, -88, 220, -70, 256, -30, 264)
	p(3, 0.7, 2, 46, 50, 66, 100, 84, 160, 88, 220, 70, 256, 30, 264)
	p(3, 0.65, 2, -24, 150, -26, 210, -30, 256, -14, 268, 0, 260, -2, 200)
	p(3, 0.65, 2, 24, 150, 26, 210, 30, 256, 14, 268, 0, 260, 2, 200)
	p(3, 0.7, 2, 80, 236, 118, 246, 140, 220, 134, 180, 116, 168, 110, 184)
	p(2.4, 0.5, 1, -60, 200, -44, 190, -34, 210, -34, 236)
	p(2.4, 0.5, 1, 60, 200, 44, 190, 34, 210, 34, 236)
	for i := float32(0); i < 4; i++ {
		p(4, 0.55, 1, -64-i*6, 104+i*26, -42-i*3, 110+i*26)
		p(4, 0.55, 1, 64+i*6, 104+i*26, 42+i*3, 110+i*26)
	}
	// The shadow on the floor.
	for i := float32(0); i < 17; i++ {
		p(2, 0.38, 1, -96+i*15, 268, -112+i*15, 288)
	}
	p(2, 0.5, 1, -170, 270, -120, 268, -90, 270)
	p(2, 0.5, 1, 130, 268, 150, 270, 176, 268)
}

func (k *sk) plant(x, y float32) {
	p := func(size, pr float32, times int, pts ...float32) {
		for i := range pts {
			pts[i] += []float32{x, y}[i%2]
		}
		k.curve(BrushPencil, size, pr, times, pts...)
	}
	p(3, 0.7, 2, -30, 0, 30, 0)
	p(3, 0.7, 2, -28, 0, -20, 52, 20, 52, 28, 0)
	for _, l := range [][2]float32{{-46, -70}, {-20, -104}, {14, -112}, {44, -78}} {
		p(2.4, 0.6, 1, 0, 0, l[0]*0.4, l[1]*0.5, l[0], l[1])
		p(2.4, 0.6, 1, l[0]*0.3, l[1]*0.4, l[0]-12, l[1]*0.75, l[0], l[1])
		p(2.4, 0.6, 1, l[0]*0.3, l[1]*0.4, l[0]+12, l[1]*0.7, l[0], l[1])
	}
}

// fillIn is an area of the color c, its edge through pts, smoothed.
func fillIn(d *Document, c [3]uint8, x, y float32, pts ...float32) {
	k := &sk{d: &Document{}, rng: rand.New(rand.NewSource(1))}
	pts = append(pts, pts[0], pts[1])
	for i := range pts {
		pts[i] += []float32{x, y}[i%2]
	}
	k.curve(BrushInk, 3, 1, 1, pts...)
	d.Add(&Stroke{Brush: BrushFill, Color: strokeColor(c, BrushFill), Flow: 0.8, Pts: k.d.Strokes[0].Pts})
}
