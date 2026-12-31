package main

import (
	"os"
	"slices"
	"testing"

	"nanopaper/locales"
	"nanopaper/modules/pencil"

	"github.com/egoist/mygo/ui"
)

// TestHideUI: Tab leaves no control on a Mac, and brings them all back;
// Escape does too.
func TestHideUI(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 900, 600)
	tt.Frame()
	names := func() (out []string) {
		for _, el := range controlsOf(a, tt) {
			out = append(out, el.Name)
		}
		return
	}
	drag(tt, ui.Point{X: 300, Y: 300}, ui.Point{X: 400, Y: 300}) // something to undo
	tt.Frame()
	before := names()
	for _, back := range []ui.Key{ui.KeyTab, ui.KeyEscape} {
		// Also with a tool clicked, which may take the focus.
		tt.Click(locales.ToolPen())
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		if n := names(); len(n) != 0 || len(a.floats) != 0 {
			t.Fatalf("hidden, there are %q, %d panels", n, len(a.floats))
		}
		// Where the tools were, it draws; and the keys work.
		n := len(a.doc.Strokes)
		drag(tt, ui.Point{X: 30, Y: 40}, ui.Point{X: 40, Y: 200})
		tt.Key(0, ui.KeyE)
		if len(a.doc.Strokes) != n+1 || Tool(a.tool.Peek()) != ToolEraser {
			t.Errorf("hidden: %d strokes, tool %d", len(a.doc.Strokes)-n, a.tool.Peek())
		}
		tt.Key(0, back)
		tt.Frame()
		if n := names(); !slices.Equal(n, before) {
			t.Errorf("back by %v: %q, not %q", back, n, before)
		}
	}
	if u := tt.Untracked(); len(u) != 0 {
		t.Error(u)
	}
}

// TestTabInPopover: with a popover or a dialog open, Tab goes on in it.
func TestTabInPopover(t *testing.T) {
	a, tt := padApp(t)
	for _, open := range []*ui.Signal[bool]{a.sizeOpen, a.layersOpen, a.settingsOpen} {
		open.Set(true)
		tt.Frame()
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		if a.uiHidden.Peek() {
			t.Fatal("Tab hides the controls")
		}
		open.Set(false)
		tt.Frame()
	}
}

// TestHideUITouch: four fingers tapping hide the controls and bring them
// back, as does the button left, at the tools' other side, by a finger and by
// the pencil, and it draws nothing.
func TestHideUITouch(t *testing.T) {
	for side := range 2 {
		for _, by := range pressers[1:] {
			a, tt := controlApp(t, 0)
			a.toolSide.Set(side)
			tt.Frame()
			a.fingerTap(4)
			tt.Frame()
			els := controlsOf(a, tt)
			if len(els) != 1 || els[0].Name != locales.ShowUI() {
				t.Fatalf("hidden, there are %v", els)
			}
			b := els[0].Bounds
			if left := b.X < 450; left != (side == 1) || b.W < 44 || b.H < 44 {
				t.Errorf("tools at %d, the button at %v", side, b)
			}
			was := canvasTold(a)
			p := ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
			by.press(a, tt, p, p)
			tt.Frame()
			if a.uiHidden.Peek() || canvasTold(a) != was {
				t.Errorf("the %s on the button: hidden %v, the canvas %s from %s", by.name, a.uiHidden.Peek(), canvasTold(a), was)
			}
			a.fingerTap(4)
			a.fingerTap(4)
			if a.uiHidden.Peek() {
				t.Error("four fingers do not bring them back")
			}
		}
	}
	// The hand holding the pencil.
	a, tt := padApp(t)
	penWith(a, tt, ui.Point{X: 300, Y: 300}, ui.Point{X: 400, Y: 300}, func() { a.fingerTap(4) })
	if a.uiHidden.Peek() {
		t.Error("the hand hides the controls")
	}
}

// TestHideUIModes: what has its way out in the controls does not go on
// without them.
func TestHideUIModes(t *testing.T) {
	a, tt := padApp(t)
	a.startBoards()
	tt.Frame()
	a.toggleUI()
	tt.Frame()
	if a.boardMode.Peek() || len(controlsOf(a, tt)) != 1 {
		t.Error("the pages are still edited")
	}
	a.startBoards()
	tt.Frame()
	if a.uiHidden.Peek() {
		t.Error("the pages are edited with no controls")
	}
	a.stopBoards()
	a.hideUI()
	tt.Frame()
	a.pencilTap(pencil.ActionShowInk)
	tt.Frame()
	if _, ok := tt.Find(locales.ColorOpacity()); a.uiHidden.Peek() || !ok {
		t.Error("the pencil's squeeze does not open the ink's settings")
	}
	a.startPicking()
	a.hideUI()
	if a.pickOn.Peek() || a.sizeOpen.Peek() {
		t.Error("the eyedropper still waits, or its popover is open")
	}
}

// TestHideShots draws the controls shown and hidden, on an iPad and an
// iPhone, into the folder HIDESHOTS names.
func TestHideShots(t *testing.T) {
	dir := os.Getenv("HIDESHOTS")
	if dir == "" {
		t.Skip("HIDESHOTS is not set")
	}
	t.Setenv("SHOTS", dir)
	for _, d := range []struct {
		name string
		w, h float32
	}{{"ipad", 1180, 820}, {"iphone", 375, 724}} {
		a := newApp()
		a.tracker, a.touchscreen, a.phone = iPadTracker{}, true, d.name == "iphone"
		tt := ui.NewTester(a.layout, d.w, d.h)
		tt.SetScale(2)
		sb := storyboard()
		for _, st := range sb.Strokes {
			a.doc.Add(st)
		}
		a.afterChange()
		a.view = View{TX: 60, TY: 40, Zoom: 1}
		shot(t, tt, d.name+"-shown.png")
		a.hideUI()
		shot(t, tt, d.name+"-hidden.png")
	}
}
