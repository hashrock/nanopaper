package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"nanopaper/locales"
	"nanopaper/modules/pencil"
)

// iPadTracker stands for the pencil module on an iPad.
type iPadTracker struct{ pencil.Tracker }

// padApp is the app as on an iPad with a pencil.
func padApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a := newApp()
	a.tracker, a.touchscreen = iPadTracker{}, true
	tt := ui.NewTester(a.layout, 900, 600)
	tt.UsePointer(ui.PointerPen, 0.3)
	tt.Frame()
	return a, tt
}

// pen presses with the pencil at p, moves it to to and lifts it, as an iPad
// tells it: the module first, wherever it is, a batch of samples at a time,
// with those it predicts, and the end twice; then MyGo, what it is on.
func pen(a *app, tt *ui.Tester, p, to ui.Point) {
	penWith(a, tt, p, to, nil)
}

// penWith is pen with what else happens while the pencil is down.
func penWith(a *app, tt *ui.Tester, p, to ui.Point, while func()) {
	at := func(f float32) ui.Point { return ui.Point{X: p.X + (to.X-p.X)*f, Y: p.Y + (to.Y-p.Y)*f} }
	s := func(ph pencil.Phase, p ui.Point, predicted bool) pencil.Sample {
		return pencil.Sample{X: float64(p.X), Y: float64(p.Y), Pressure: 0.3, Phase: ph, Predicted: predicted}
	}
	a.pencilSamples([]pencil.Sample{s(pencil.Began, p, false), s(pencil.Moved, at(0.1), true)})
	tt.UsePointer(ui.PointerPen, 0.3)
	tt.Press(p, 0)
	tt.Frame()
	if while != nil {
		while()
	}
	for _, f := range []float32{0.25, 0.75} {
		a.pencilSamples([]pencil.Sample{s(pencil.Moved, at(f), false), s(pencil.Moved, at(f+0.25), false), s(pencil.Moved, at(f+0.5), true)})
		tt.UsePointer(ui.PointerPen, 0.3)
		tt.MoveTo(at(f + 0.25))
		tt.Frame()
	}
	a.pencilSamples([]pencil.Sample{s(pencil.Ended, to, false), s(pencil.Ended, to, false)})
	tt.UsePointer(ui.PointerPen, 0)
	tt.Release(to)
	tt.Frame()
}

// penOn taps the control named name with the pencil.
func penOn(t *testing.T, a *app, tt *ui.Tester, name string) {
	t.Helper()
	r, ok := tt.Find(name)
	if !ok {
		t.Fatalf("no %q", name)
	}
	p := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	pen(a, tt, p, p)
}

// TestPencilOnBoardBar: the pencil presses the bar's buttons while the
// pages are edited, with a page under the bar, which it leaves as it is.
func TestPencilOnBoardBar(t *testing.T) {
	a, tt := padApp(t)
	under := Board{0, 300, 900, 400}
	a.doc.SetBoards([]Board{{300, 100, 100, 141}, under})
	a.afterChange()
	a.startBoards()
	a.frameRatio.Set(2)
	tt.Frame()

	penOn(t, a, tt, locales.AddPage())
	if len(a.doc.Boards) != 3 || a.doc.Boards[1] != under || a.boardSel.Peek() != 2 {
		t.Fatalf("add: pages %v, selected %d", a.doc.Boards, a.boardSel.Peek())
	}
	penOn(t, a, tt, locales.Duplicate())
	if len(a.doc.Boards) != 4 || a.boardSel.Peek() != 3 {
		t.Fatalf("duplicate: %d pages, selected %d", len(a.doc.Boards), a.boardSel.Peek())
	}
	penOn(t, a, tt, locales.DeleteKey())
	if len(a.doc.Boards) != 3 {
		t.Fatalf("delete: %d pages", len(a.doc.Boards))
	}

	// Between the buttons, and dragged off the bar: nothing.
	a.boardSel.Set(0)
	tt.Frame()
	want := append([]Board(nil), a.doc.Boards...)
	r, _ := tt.Find(locales.Done())
	pen(a, tt, ui.Point{X: r.X + r.W + 4, Y: r.Y + 3}, ui.Point{X: 450, Y: 350})
	for i, b := range a.doc.Boards {
		if b != want[i] {
			t.Errorf("a drag from the bar moves page %d to %v", i+1, b)
		}
	}
	if len(a.doc.Boards) != len(want) || a.boardSel.Peek() != 0 {
		t.Errorf("a drag from the bar: %d pages, selected %d", len(a.doc.Boards), a.boardSel.Peek())
	}

	penOn(t, a, tt, locales.Done())
	if a.boardMode.Peek() || len(a.doc.Strokes) != 0 {
		t.Errorf("done: still editing %v, %d strokes", a.boardMode.Peek(), len(a.doc.Strokes))
	}
}

// TestPencilOnControls: the pencil on the tools, their popovers and the
// dialogs draws nothing under them, and off them, from the canvas over them
// and where a popover was, it draws.
func TestPencilOnControls(t *testing.T) {
	a, tt := padApp(t)
	strokes := func(what string, want int) {
		t.Helper()
		if n := len(a.doc.Strokes); n != want {
			t.Fatalf("%s: %d strokes, want %d", what, n, want)
		}
	}
	penOn(t, a, tt, locales.ToolPen())
	if Tool(a.tool.Peek()) != ToolInk {
		t.Error("the pencil does not choose the pen")
	}
	strokes("a tool", 0)

	penOn(t, a, tt, locales.Size())
	tt.Frame()
	if !a.sizeOpen.Peek() {
		t.Fatal("the size's popover is closed")
	}
	r, ok := tt.Find(locales.PencilSmooth())
	if !ok {
		t.Fatal("no pencil's texture in the popover")
	}
	in := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	pen(a, tt, in, in)
	if a.pencilSmooth.Peek() != 1 {
		t.Error("the pencil does not choose the texture")
	}
	strokes("the size's popover", 0)

	// Off the popover it closes and the pencil draws, there and where the
	// popover was.
	pen(a, tt, ui.Point{X: 700, Y: 450}, ui.Point{X: 750, Y: 500})
	if a.sizeOpen.Peek() {
		t.Error("the popover is still open")
	}
	strokes("off the popover", 1)
	for range 60 {
		tt.Frame()
	}
	pen(a, tt, in, ui.Point{X: in.X + 40, Y: in.Y})
	strokes("where the popover was", 2)

	// From the canvas over the tools: one stroke.
	r, _ = tt.Find(locales.ToolPen())
	pen(a, tt, ui.Point{X: 300, Y: 300}, ui.Point{X: r.X + 5, Y: r.Y + 5})
	strokes("over the tools", 3)

	for _, open := range []*ui.Signal[bool]{a.settingsOpen, a.galleryOpen, a.renameOpen, a.deleteOpen} {
		open.Set(true)
		tt.Frame()
		pen(a, tt, ui.Point{X: 450, Y: 300}, ui.Point{X: 460, Y: 310})
		strokes("a dialog", 3)
		open.Set(false)
		tt.Frame()
	}

	for _, name := range []string{locales.Pages(), locales.Layers()} {
		n := len(a.floats)
		penOn(t, a, tt, name)
		tt.Frame()
		if len(a.floats) <= n-1 || !a.floats[len(a.floats)-1].Valid() {
			t.Fatalf("%s: no popover", name)
		}
		b := a.floats[len(a.floats)-1].Bounds()
		p := ui.Point{X: b.X + b.W - 3, Y: b.Y + b.H - 3}
		pen(a, tt, p, p)
		strokes(name, 3)
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
	}
}

// TestPanelTakesPress: a mouse or a finger between a panel's buttons does
// nothing to the canvas under it.
func TestPanelTakesPress(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 900, 600)
	tt.Frame()
	r, _ := tt.Find(locales.ToolPen())
	from, to := ui.Point{X: r.X - 2, Y: r.Y + 5}, ui.Point{X: r.X + 120, Y: r.Y + 60}
	drag(tt, from, to)
	v := a.view
	a.pencilOnly.Set(1)
	tt.FingerDown(from)
	tt.FingerMove(to)
	tt.FingerUp(to)
	tt.Frame()
	if len(a.doc.Strokes) != 0 || a.view != v {
		t.Errorf("%d strokes, the view %v from %v", len(a.doc.Strokes), a.view, v)
	}
}
