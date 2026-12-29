package main

import (
	"math/rand"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestOffPages: the rectangles dimmed off the pages cover each point of the
// canvas once if it is on none of them (or on two), and else not at all.
func TestOffPages(t *testing.T) {
	r := ui.Rect{X: 10, Y: 20, W: 400, H: 300}
	rng := rand.New(rand.NewSource(1))
	for n := range 12 {
		pages := make([]Rect, n)
		for i := range pages {
			// On whole numbers, some out of the canvas, over each other or
			// sharing sides.
			x, y := float32(rng.Intn(50)*10-50), float32(rng.Intn(40)*10-50)
			pages[i] = Rect{x, y, x + float32(1+rng.Intn(20))*10, y + float32(1+rng.Intn(20))*10}
		}
		off := offPages(r, pages)
		for y := r.Y + 5; y < r.Y+r.H; y += 10 {
			for x := r.X + 5; x < r.X+r.W; x += 10 {
				on, dims := 0, 0
				for _, b := range pages {
					if x > b.X0 && x < b.X1 && y > b.Y0 && y < b.Y1 {
						on++
					}
				}
				for _, o := range off {
					if x > o.X && x < o.X+o.W && y > o.Y && y < o.Y+o.H {
						dims++
					}
				}
				if dims != 1-on%2 {
					t.Fatalf("%d pages: (%v, %v), on %d of them, is dimmed %d times", n, x, y, on, dims)
				}
			}
		}
		for _, o := range off {
			if o.X < r.X || o.Y < r.Y || o.X+o.W > r.X+r.W || o.Y+o.H > r.Y+r.H {
				t.Errorf("%d pages: %v is out of the canvas", n, o)
			}
		}
	}
}

// TestPagesTurned: while the pages are edited on a turned view, the paper
// off them is dimmed and evenly, without a line where the rectangles
// dimming it meet, the pages are not, and their outlines show.
func TestPagesTurned(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	tt.Frame()
	a.view = View{TX: 200, TY: -40, Zoom: 1}
	a.angle = 0.3
	a.doc.Boards = []Board{{X: 150, Y: 150, W: 120, H: 160}, {X: 330, Y: 190, W: 120, H: 160}}
	a.canvas.Repaint()
	tt.Frame()
	plain := tt.Image()
	a.boardMode.Set(true)
	a.canvas.Repaint()
	tt.Frame()
	img := tt.Image()
	b := a.canvas.Bounds()
	at := func(wx, wy float32) (before, now int) {
		p := a.turn(wx*a.view.Zoom+a.view.TX, wy*a.view.Zoom+a.view.TY)
		x, y := int(b.X+p.X), int(b.Y+p.Y)
		return int(plain.RGBAAt(x, y).G), int(img.RGBAAt(x, y).G)
	}
	off := 0
	for y := float32(120); y < 380; y += 3 {
		// Down between the two pages, past the rows' ends.
		before, now := at(300, y)
		if d := before - now; off == 0 {
			off = d
		} else if d < off-1 || d > off+1 {
			t.Errorf("off the pages, at y %v, dimmed %d levels, %d above", y, d, off)
		}
	}
	if off < 5 {
		t.Errorf("off the pages, dimmed %d levels", off)
	}
	if before, now := at(210, 230); before != now {
		t.Errorf("on a page, dimmed from %d to %d", before, now)
	}
	if _, now := at(150, 230); now > 200 {
		t.Errorf("a page's side is %d light", now)
	}
}
