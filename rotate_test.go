package main

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestTurnSnap turns two fingers a little, then more: a little stays
// upright; more turns as far, with the drawing between the fingers held.
func TestTurnSnap(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	tt.Frame()
	a.fingerOnCanvas = true
	ids := [2]int{1, 2}
	at := func(deg float64) [2]ui.Point {
		s, c := math.Sincos(deg * math.Pi / 180)
		return [2]ui.Point{
			{X: 400 - 100*float32(c), Y: 300 - 100*float32(s)},
			{X: 400 + 100*float32(c), Y: 300 + 100*float32(s)},
		}
	}
	a.twoFingers(ids, at(0))
	wx, wy := a.toWorld(400, 300)
	a.twoFingers(ids, at(2))
	if a.angle != 0 {
		t.Errorf("turned by 2°, the view is at %v°", a.angle*180/math.Pi)
	}
	a.twoFingers(ids, at(30))
	if got := a.angle * 180 / math.Pi; math.Abs(float64(got-30)) > 1e-2 {
		t.Errorf("turned by 30°, the view is at %v°", got)
	}
	if x, y := a.toWorld(400, 300); math.Hypot(float64(x-wx), float64(y-wy)) > 1e-3 {
		t.Errorf("between the fingers is (%v, %v), was (%v, %v)", x, y, wx, wy)
	}
	if got := a.zoomText.Peek(); got != "100% 30°" {
		t.Errorf("the zoom shows %q", got)
	}
	// ⌘0 puts it upright, the middle where it was.
	mx, my := a.toWorld(a.canvas.Bounds().W/2, a.canvas.Bounds().H/2)
	a.unturnView()
	if a.angle != 0 {
		t.Error("not upright")
	}
	if x, y := a.toWorld(a.canvas.Bounds().W/2, a.canvas.Bounds().H/2); math.Hypot(float64(x-mx), float64(y-my)) > 1e-3 {
		t.Error("the middle moved as the view turned upright")
	}
}

// TestTurnDraw draws with the pen on a view turned a quarter: the stroke
// is where the pen went in the world, and shows under it.
func TestTurnDraw(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	tt.Frame()
	b := a.canvas.Bounds()
	a.placeWorld(0, 0, b.W/2, b.H/2, 1, math.Pi/2)
	a.tool.Set(int(ToolInk))
	a.size.Set(6)
	a.canvas.Repaint()
	tt.Frame()
	from, to := ui.Point{X: b.X + 300, Y: b.Y + 300}, ui.Point{X: b.X + 500, Y: b.Y + 300}
	drag(tt, from, ui.Point{X: b.X + 400, Y: b.Y + 300}, to)
	if len(a.doc.Strokes) != 1 {
		t.Fatalf("%d strokes", len(a.doc.Strokes))
	}
	pts := a.doc.Strokes[0].Pts
	for i, sp := range []ui.Point{from, to} {
		wx, wy := a.toWorld(sp.X-b.X, sp.Y-b.Y)
		p := pts[0]
		if i == 1 {
			p = pts[len(pts)-1]
		}
		if math.Hypot(float64(p.X-wx), float64(p.Y-wy)) > 1 {
			t.Errorf("the stroke's end %d is at (%v, %v) in the world, the pen at (%v, %v)", i, p.X, p.Y, wx, wy)
		}
	}
	tt.Advance(1e9)
	tt.Frame()
	img := tt.Image()
	sc := float32(img.Bounds().Dx()) / 800
	px := func(x, y float32) uint8 { return img.RGBAAt(int(x*sc), int(y*sc)).G }
	if v := px(b.X+400, b.Y+300); v > 90 {
		t.Errorf("under the pen's line the canvas is %d", v)
	}
	if v := px(b.X+400, b.Y+340); v < 180 {
		t.Errorf("beside it the canvas is %d", v)
	}
}

// TestEraserTurned: with the paper turned, the eraser shows and erases
// where the pencil hovers and touches.
func TestEraserTurned(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	tt.Frame()
	a.tool.Set(int(ToolEraser))
	a.angle = 0.7
	a.hover(400, 300)
	if want := a.unturn(400, 300); a.eraserAt != want {
		t.Errorf("hovering at (400, 300) puts the eraser at %v, not %v", a.eraserAt, want)
	}
	// It paints there: its ring darkens the paper around (400, 300).
	tt.Frame()
	img := tt.Image()
	sc := float64(img.Bounds().Dx()) / 800
	b := a.canvas.Bounds()
	at := func(x, y float64) int {
		c := img.RGBAAt(int((x+float64(b.X))*sc), int((y+float64(b.Y))*sc))
		return int(c.R) + int(c.G) + int(c.B)
	}
	paper := at(400, 300)
	rad := float64(a.eraserRadius())
	dark := 0
	for i := range 72 {
		th := float64(i) * math.Pi / 36
		if at(400+rad*math.Cos(th), 300+rad*math.Sin(th)) < paper-30 {
			dark++
		}
	}
	if dark < 36 {
		t.Errorf("the eraser's ring is not about (400, 300): %d of 72 points on it are dark", dark)
	}
}
