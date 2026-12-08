package main

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"hashpaper/modules/pencil"
)

// TestTwoFingers moves two fingers apart, around and together, in many
// small steps, one finger at a time as touches arrive: the world point
// that was between them stays between them, and the zoom follows their
// spread.
func TestTwoFingers(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	a.view = View{Zoom: 1.3, TX: -40, TY: 25}
	tt.Frame()
	a.fingerOnCanvas = true
	ids := [2]int{1, 2}
	p := [2]ui.Point{{X: 300, Y: 300}, {X: 420, Y: 260}}
	a.twoFingers(ids, p)
	wx, wy := a.toWorld(360, 280)
	for i := range 400 {
		f := float64(i) / 400
		// Apart and around, then together, the center wandering.
		cx := 360 + 150*float32(math.Sin(f*5))
		cy := 280 + 90*float32(math.Cos(f*3))
		r := 63 * (1 + 1.5*float32(math.Sin(f*math.Pi)))
		th := float64(-0.32 + f*2)
		k := i % 2 // one finger moves at a time
		q := ui.Point{X: cx + r*float32(math.Cos(th+math.Pi*float64(k))), Y: cy + r*float32(math.Sin(th+math.Pi*float64(k)))}
		p[k] = q
		a.twoFingers(ids, p)
	}
	mx, my := (p[0].X+p[1].X)/2, (p[0].Y+p[1].Y)/2
	gx, gy := a.toWorld(mx, my)
	if math.Hypot(float64(gx-wx), float64(gy-wy)) > 1e-3 {
		t.Errorf("between the fingers is (%v, %v), was (%v, %v)", gx, gy, wx, wy)
	}
	d := math.Hypot(float64(p[1].X-p[0].X), float64(p[1].Y-p[0].Y))
	d0 := math.Hypot(120, 40)
	if want := 1.3 * d / d0; math.Abs(float64(a.view.Zoom)-want) > 1e-3 {
		t.Errorf("zoom %v, want %v", a.view.Zoom, want)
	}

	// They turned it as the line from the first to the second turned.
	if want := snapTurn(direction(p) - direction([2]ui.Point{{X: 300, Y: 300}, {X: 420, Y: 260}})); math.Abs(float64(a.angle-want)) > 1e-3 {
		t.Errorf("angle %v, want %v", a.angle, want)
	}

	// Fingers that went down on the controls move nothing.
	a.fingers(nil)
	v := a.view
	a.twoFingers([2]int{3, 4}, [2]ui.Point{{X: 10, Y: 10}, {X: 50, Y: 10}})
	a.twoFingers([2]int{3, 4}, [2]ui.Point{{X: 10, Y: 10}, {X: 150, Y: 60}})
	if a.view != v {
		t.Error("fingers off the canvas moved the view")
	}
}

// TestSecondFingerNoFling: as a second finger goes down MyGo lets the
// first one's press go far off the window (-1e6, -1e6), moving it there
// first; a finger panning then must not take that for a move, which flung
// the view a million points away.
func TestSecondFingerNoFling(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	tt.Frame()
	ev := func(k ui.PointerEventKind, x, y float32) {
		a.pointer(ui.PointerEvent{Kind: k, X: x, Y: y, Pointer: ui.PointerTouch})
	}
	// What the canvas hears from MyGo on iPad: a finger down and moving,
	// then, as the second goes down, the first moved far off and canceled.
	ev(ui.PointerPress, 400, 300)
	ev(ui.PointerMove, 410, 305)
	if a.view.TX != 10 || !a.panning {
		t.Fatalf("a finger does not pan: %v", a.view)
	}
	v := a.view
	ev(ui.PointerMove, -1e6, -1e6)
	ev(ui.PointerCancel, -1e6, -1e6)
	if d := math.Hypot(float64(a.view.TX-v.TX), float64(a.view.TY-v.TY)); d > 1 {
		t.Errorf("the view moved by %v as the press was let go away", d)
	}
}

// TestBothFingersNoJump: two fingers landing at once, MyGo presses for the
// first and moves it to the window's corner as it cancels it; the system
// has told of both fingers first, so the view does not jump there.
func TestBothFingersNoJump(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	tt.Frame()
	ev := func(k ui.PointerEventKind, x, y float32) {
		a.pointer(ui.PointerEvent{Kind: k, X: x, Y: y, Pointer: ui.PointerTouch})
	}
	a.fingers([]pencil.Finger{{ID: 1, X: 500, Y: 400}, {ID: 2, X: 300, Y: 500}})
	v := a.view
	ev(ui.PointerPress, 500, 400)
	ev(ui.PointerMove, 0, -32)
	ev(ui.PointerCancel, 0, -32)
	if a.view != v {
		t.Errorf("the view jumped to %+v from %+v", a.view, v)
	}
}
