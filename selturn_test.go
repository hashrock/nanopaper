package main

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// turnHandleAt is where the handle turning the selection is, in the
// window's DIPs.
func turnHandleAt(a *app) ui.Point {
	_, q := a.turnStemAt(a.turnSide())
	return onWindow(a, q)
}

func onWindow(a *app, q ui.Point) ui.Point {
	b := a.canvas.Bounds()
	q = a.turn(q.X, q.Y)
	return ui.Point{X: q.X + b.X, Y: q.Y + b.Y}
}

// turnedAbout is q turned by t about the middle of the selection's box, both
// in the window's DIPs.
func turnedAbout(a *app, q ui.Point, t float32) ui.Point {
	m := a.sel.middle()
	v := a.view
	return rotated(q, onWindow(a, ui.Point{X: m.X*v.Zoom + v.TX, Y: m.Y*v.Zoom + v.TY}), t)
}

// TestSelectTurn drags the handle a quarter around, near enough to snap: the
// strokes turn exactly about the box's middle, as one change.
func TestSelectTurn(t *testing.T) {
	for _, angle := range []float32{0, 0.7} {
		a, tt := selectFixture(t)
		if angle != 0 {
			b := a.canvas.Bounds()
			a.placeWorld(350, 230, b.W/2, b.H/2, 0.8, angle)
			tt.Frame()
		}
		a.setSelection([]int{0, 1})
		tt.Frame()
		m := a.sel.middle()
		h := turnHandleAt(a)
		drag(tt, h, turnedAbout(a, h, 0.8), turnedAbout(a, h, math.Pi/2+0.05))
		if len(a.sel.idx) != 2 || a.sel.idx[0] != 3 || !a.doc.Strokes[0].deleted || a.doc.Strokes[2].deleted {
			t.Fatalf("view at %v: selected after turning: %v", angle, a.sel.idx)
		}
		for n := range 2 {
			old, now := a.doc.Strokes[n], a.doc.Strokes[3+n]
			if now.Size != old.Size {
				t.Errorf("size %v from %v", now.Size, old.Size)
			}
			for i, p := range old.Pts {
				q := now.Pts[i]
				if !near(q.X, m.X-(p.Y-m.Y)) || !near(q.Y, m.Y+(p.X-m.X)) || q.Pressure != p.Pressure {
					t.Errorf("view at %v: %v turned to %v about %v", angle, p, q, m)
				}
			}
		}
		n := len(a.doc.undo)
		a.undo()
		if a.doc.Strokes[0].deleted || !a.doc.Strokes[3].deleted || len(a.doc.undo) != n-1 {
			t.Error("undo of the turn")
		}

		// Around and back to where it was: no change.
		a.setSelection([]int{0, 1})
		tt.Frame()
		n = len(a.doc.undo)
		h = turnHandleAt(a)
		drag(tt, h, turnedAbout(a, h, 1), turnedAbout(a, h, 0.02))
		if len(a.doc.undo) != n || a.doc.Strokes[0].hidden || a.doc.Strokes[0].deleted {
			t.Error("a turn back to where it was is a change")
		}
	}
}

// TestSelectTurnCanceled: a second finger landing leaves them as they were.
func TestSelectTurnCanceled(t *testing.T) {
	a, tt := selectFixture(t)
	a.setSelection([]int{0, 1})
	tt.Frame()
	_, h := a.turnStemAt(a.turnSide())
	a.begin(h, 0.5)
	a.move(ui.Point{X: h.X + 80, Y: h.Y + 40}, 0.5)
	if a.sel.turn.by == 0 {
		t.Fatal("the handle does not turn them")
	}
	n := len(a.doc.undo)
	a.end(h, true)
	if len(a.doc.undo) != n || a.sel.turn.on || a.sel.xf || a.doc.Strokes[0].hidden || len(a.sel.idx) != 2 {
		t.Error("canceled, the turn stays")
	}
}

// TestTurnHandleSide: the handle is where it can be taken: under the box
// where above is off the canvas, and never under a panel.
func TestTurnHandleSide(t *testing.T) {
	a, tt := selectFixture(t)
	a.setSelection([]int{0, 1})
	tt.Frame()
	if s := a.turnSide(); s != 0 {
		t.Errorf("with room above, off side %d", s)
	}
	_, y0, _, _ := a.selBox()
	a.panBy(0, 10-y0)
	tt.Frame()
	if s := a.turnSide(); s != 1 {
		t.Errorf("at the canvas's top, off side %d", s)
	}
	b := a.canvas.Bounds()
	for x := float32(0); x < b.W; x += 40 {
		x0, _, x1, _ := a.selBox()
		a.panBy(x-(x0+x1)/2, 0)
		if q := turnHandleAt(a); !a.canvasTakes(q.X, q.Y) {
			t.Errorf("the box about %v: the handle at %v is under a panel", x, q)
		}
	}
}

// TestSelectTurnShows: midway through a turn, all kinds of strokes show where
// they go when it ends.
func TestSelectTurnShows(t *testing.T) {
	for _, angle := range []float32{0, 0.5} {
		a := newApp()
		tt := ui.NewTester(a.layout, 800, 500)
		tt.Frame()
		a.addLayer()
		line := func(y, fade float32, layer int) {
			a.doc.Add(&Stroke{Brush: BrushInk, Size: 6, Flow: 8, Fade: fade, Layer: layer,
				Pts: []Point{{300, y, 1}, {400, y, 1}, {500, y, 1}}})
		}
		line(200, 0, 0)
		line(230, 0.4, 0)
		line(260, 0, 1)
		a.doc.Add(&Stroke{Brush: BrushFill, Flow: 1, Pts: []Point{{300, 290, 1}, {500, 290, 1}, {500, 320, 1}, {300, 320, 1}}})
		a.doc.Layers[1].Fade = 0.4
		a.afterChange()
		b := a.canvas.Bounds()
		a.placeWorld(400, 260, b.W/2, b.H/2, 1, angle)
		a.tool.Set(int(ToolSelect))
		tt.Frame()
		a.setSelection([]int{0, 1, 2, 3})
		tt.Frame()
		m := a.sel.middle()
		_, h := a.turnStemAt(a.turnSide())
		a.begin(h, 0.5)
		v := a.view
		const by = 1.1
		a.move(rotated(h, ui.Point{X: m.X*v.Zoom + v.TX, Y: m.Y*v.Zoom + v.TY}, by), 0.5)
		if abs32(a.sel.turn.by-by) > 1e-3 {
			t.Fatalf("turned by %v, want %v", a.sel.turn.by, by)
		}
		// How dark it is along each of the four, and between them.
		look := func() (out []int) {
			tt.Frame()
			img := tt.Image()
			sc := float32(img.Bounds().Dx()) / 800
			for _, y := range []float32{200, 215, 230, 245, 260, 275, 305} {
				for _, x := range []float32{330, 370, 430, 470} {
					q := rotated(ui.Point{X: x, Y: y}, ui.Point{X: m.X, Y: m.Y}, by)
					w := onWindow(a, ui.Point{X: q.X*v.Zoom + v.TX, Y: q.Y*v.Zoom + v.TY})
					out = append(out, int(img.RGBAAt(int(w.X*sc), int(w.Y*sc)).G))
				}
			}
			return out
		}
		mid := look()
		a.end(ui.Point{}, false)
		after := look()
		for i := range mid {
			if d := mid[i] - after[i]; d > 12 || d < -12 {
				t.Errorf("view at %v, spot %d: %d midway, %d after", angle, i, mid[i], after[i])
			}
			on := i/4%2 == 0
			if on && mid[i] > 170 || !on && mid[i] < 200 {
				t.Errorf("view at %v, spot %d is %d midway", angle, i, mid[i])
			}
		}
	}
}

// TestSelectTurnRoute: turning takes no slow way over much of the canvas,
// as the model of moving and scaling says (specs/routes.qnt).
func TestSelectTurnRoute(t *testing.T) {
	h := newHand(t)
	a := h.a
	a.doc.Add(&Stroke{Brush: BrushFill, Flow: 1, Pts: []Point{{300, 250, 1}, {1000, 250, 1}, {1000, 700, 1}, {300, 700, 1}}})
	a.afterChange()
	a.selectAll()
	h.tt.Frame()
	_, at := a.turnStemAt(a.turnSide())
	a.begin(at, 0.5)
	var w routeWatch
	w.read(h.tt)
	for i := range 6 {
		a.move(ui.Point{X: at.X + 40*float32(i+1), Y: at.Y + 25*float32(i+1)}, 0.5)
		h.tt.Frame()
		r := w.read(h.tt)
		if g := r.general / r.scr; g > 0.05 {
			t.Errorf("move %d: MyGo's own shader over %.0f%% of the canvas", i, 100*g)
		}
		if m := (r.mask + r.bitmap) / r.scr; i > 0 && m > 0.05 {
			t.Errorf("move %d: made on the CPU, %.0f%% of the canvas", i, 100*m)
		}
	}
}
