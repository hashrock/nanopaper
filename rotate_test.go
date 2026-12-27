package main

import (
	"image"
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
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

// TestTurnedTiles: a tile on a turned view, drawn through tileShader, looks
// as drawn as an image, whole, cut at the canvas's edge and scaled.
func TestTurnedTiles(t *testing.T) {
	view := ui.Rect{W: 300, H: 300}
	for _, dst := range []ui.Rect{{X: 60, Y: 40, W: 128, H: 128}, {X: -30, Y: -20, W: 128, H: 128}, {X: 60, Y: 40, W: 200, H: 200}} {
		var got [2]*image.RGBA
		for i := range got {
			cv := ui.NewCanvas(128, 128)
			c := &cache{turned: i == 1}
			tt := ui.NewTester(func() {
				ui.Box().Style(s.Width(300), s.Height(300), s.Background(s.RGB(255, 255, 255))).Draw(func(p *ui.Painter, r ui.Rect) {
					cv.Draw(p, func(cp *ui.Painter) {
						cp.Fill(ui.Rect{W: 128, H: 128}, s.RGB(200, 210, 220), 0)
						cp.Fill(ui.Rect{X: 20, Y: 30, W: 60, H: 12}, s.RGB(20, 20, 30), 0)
						cp.Fill(ui.Rect{X: 90, Y: 10, W: 7, H: 110}, s.RGBA(200, 30, 30, 0.5), 0)
					})
					p.Transform(ui.Rotation(17).Around(r.X, r.Y), func() { c.drawTile(p, cv, dst, view) })
				})
			}, 300, 300)
			tt.Frame()
			got[i] = tt.Image()
		}
		worst, dark := 0, 0
		for i, v := range got[0].Pix {
			worst = max(worst, max(int(v)-int(got[1].Pix[i]), int(got[1].Pix[i])-int(v)))
			if v < 100 {
				dark++
			}
		}
		if dark == 0 {
			t.Fatalf("%v: the tile does not show", dst)
		}
		if worst > 3 {
			t.Errorf("%v: drawn turned, a pixel is %d levels off the image's", dst, worst)
		}
	}
}
