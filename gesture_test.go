package main

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"nanopaper/modules/pencil"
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
	a.pencilOnly.Set(1) // fingers pan, the pencil drawing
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
	a.pencilOnly.Set(1) // fingers pan, the pencil drawing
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

// TestSecondFingerLate: a finger panning, turned, and a second landing,
// whose press MyGo moves to the window's corner and cancels before the
// system tells of the second finger: the view stays (it jumped there).
func TestSecondFingerLate(t *testing.T) {
	a := newApp()
	a.pencilOnly.Set(1) // fingers pan, the pencil drawing
	tt := ui.NewTester(a.layout, 800, 600)
	tt.Frame()
	a.angle = 1.316
	ev := func(k ui.PointerEventKind, x, y float32) {
		a.pointer(ui.PointerEvent{Kind: k, X: x, Y: y, Pointer: ui.PointerTouch})
	}
	a.fingers([]pencil.Finger{{ID: 1, X: 300, Y: 600}})
	ev(ui.PointerPress, 300, 560)
	ev(ui.PointerMove, 320, 565)
	if !a.panning {
		t.Fatal("a finger does not pan")
	}
	v := a.view
	b := a.canvas.Bounds()
	ev(ui.PointerMove, -b.X, -b.Y)
	ev(ui.PointerCancel, -b.X, -b.Y)
	if a.view != v {
		t.Errorf("the view jumped to %+v from %+v", a.view, v)
	}
}

// TestFingerDraws: at first a finger draws; a second finger landing takes
// what it began away, and the fingers move the view. A pencil seen, fingers
// pan from then on.
func TestFingerDraws(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	tt.Frame()
	ev := func(k ui.PointerEventKind, x, y float32) {
		a.pointer(ui.PointerEvent{Kind: k, X: x, Y: y, Pointer: ui.PointerTouch})
	}
	ev(ui.PointerPress, 100, 100)
	ev(ui.PointerMove, 150, 120)
	ev(ui.PointerMove, 200, 160)
	ev(ui.PointerRelease, 200, 160)
	if len(a.doc.Strokes) != 1 || a.view.TX != 0 {
		t.Fatalf("a finger drew %d strokes, the view at %v", len(a.doc.Strokes), a.view)
	}

	// Two fingers: the system tells the second before MyGo cancels the
	// first's press, moving it far off.
	a.fingers([]pencil.Finger{{ID: 1, X: 300, Y: 300}})
	ev(ui.PointerPress, 300, 300)
	ev(ui.PointerMove, 320, 310)
	a.fingers([]pencil.Finger{{ID: 1, X: 320, Y: 310}, {ID: 2, X: 420, Y: 310}})
	ev(ui.PointerMove, -1e6, -1e6)
	ev(ui.PointerCancel, -1e6, -1e6)
	a.fingers([]pencil.Finger{{ID: 1, X: 340, Y: 330}, {ID: 2, X: 440, Y: 330}})
	a.fingers(nil)
	if len(a.doc.Strokes) != 1 || a.cur != nil {
		t.Errorf("two fingers left %d strokes (one under way: %v)", len(a.doc.Strokes), a.cur != nil)
	}

	// A pencil: fingers pan.
	a.pencilSamples([]pencil.Sample{{X: 500, Y: 500, Pressure: 0.5, Phase: pencil.Began}})
	a.pencilSamples([]pencil.Sample{{X: 520, Y: 520, Pressure: 0.5, Phase: pencil.Ended}})
	if a.pencilOnly.Peek() != 1 || !a.pencilSeen {
		t.Fatal("a pencil does not make it the pencil's")
	}
	n := len(a.doc.Strokes)
	v := a.view
	ev(ui.PointerPress, 100, 400)
	ev(ui.PointerMove, 130, 420)
	ev(ui.PointerRelease, 130, 420)
	if len(a.doc.Strokes) != n || a.view.TX != v.TX+30 {
		t.Errorf("after the pencil, a finger drew (%d strokes from %d) or did not pan (%v)", len(a.doc.Strokes), n, a.view)
	}
	// Chosen again, fingers draw, and the pencil leaves it so.
	a.pencilOnly.Set(0)
	a.pencilSamples([]pencil.Sample{{X: 500, Y: 500, Pressure: 0.5, Phase: pencil.Began}})
	a.pencilSamples([]pencil.Sample{{X: 520, Y: 520, Pressure: 0.5, Phase: pencil.Ended}})
	if a.pencilOnly.Peek() != 0 {
		t.Error("the pencil takes over again after fingers were chosen")
	}
}

// TestEraseCanceled: a finger erasing, a second landing cancels it: the
// strokes it took come back, and nothing is left to undo.
func TestEraseCanceled(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	tt.Frame()
	a.doc.Add(&Stroke{Size: 3, Flow: 1.1, Pts: []Point{{100, 300, 0.5}, {700, 300, 0.5}}})
	a.afterChange()
	undos := len(a.doc.undo)
	a.tool.Set(int(ToolEraser))
	ev := func(k ui.PointerEventKind, x, y float32) {
		a.pointer(ui.PointerEvent{Kind: k, X: x, Y: y, Pointer: ui.PointerTouch})
	}
	a.fingers([]pencil.Finger{{ID: 1, X: 400, Y: 280}})
	ev(ui.PointerPress, 400, 280)
	ev(ui.PointerMove, 400, 320)
	if !a.doc.Strokes[0].deleted {
		t.Fatal("the finger erased nothing")
	}
	a.fingers([]pencil.Finger{{ID: 1, X: 400, Y: 320}, {ID: 2, X: 500, Y: 320}})
	ev(ui.PointerCancel, -1e6, -1e6)
	if a.doc.Strokes[0].deleted {
		t.Error("the stroke stays erased after the erase was canceled")
	}
	if len(a.doc.undo) != undos {
		t.Errorf("%d actions to undo, %d before", len(a.doc.undo), undos)
	}
}

// TestEraserRingGoes: two fingers moving the view hide the eraser's ring
// the pencil left, and the eraser put down shows it again.
func TestEraserRingGoes(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	tt.Frame()
	a.tool.Set(int(ToolEraser))
	a.begin(ui.Point{X: 300, Y: 300}, 0.5)
	if !a.showEraser {
		t.Fatal("erasing shows no ring")
	}
	a.end(ui.Point{X: 300, Y: 300}, false)
	a.fingerOnCanvas = true
	a.fingersDown = 2
	a.twoFingers([2]int{1, 2}, [2]ui.Point{{X: 200, Y: 300}, {X: 400, Y: 300}})
	a.twoFingers([2]int{1, 2}, [2]ui.Point{{X: 150, Y: 300}, {X: 450, Y: 300}})
	a.hover(200, 300) // a finger moving
	if a.showEraser {
		t.Error("the ring stays as two fingers zoom")
	}
	a.fingersDown, a.two.on = 0, false
	a.begin(ui.Point{X: 350, Y: 300}, 0.5)
	if !a.showEraser {
		t.Error("erasing again shows no ring")
	}
}
