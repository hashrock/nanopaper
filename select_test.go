package main

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// selectFixture is three strokes: two side by side at y 200–260 and one
// far right.
func selectFixture(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 500)
	for _, x := range []float32{100, 200, 600} {
		a.doc.Add(&Stroke{Size: 3, Flow: 1.1, Pts: []Point{{x, 200, 0.5}, {x + 40, 230, 0.6}, {x + 60, 260, 0.5}}})
	}
	a.afterChange()
	tt.Frame()
	a.tool.Set(int(ToolSelect))
	tt.Frame()
	return a, tt
}

func drag(tt *ui.Tester, pts ...ui.Point) {
	tt.PressButton(pts[0], 0, 1)
	for _, p := range pts[1:] {
		tt.MoveTo(p)
	}
	tt.ReleaseButton(pts[len(pts)-1], 0)
	tt.Frame()
}

func near(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-3 }

func TestSelectMoveScale(t *testing.T) {
	a, tt := selectFixture(t)

	// A lasso about the first two.
	drag(tt, ui.Point{X: 80, Y: 180}, ui.Point{X: 300, Y: 180}, ui.Point{X: 300, Y: 290}, ui.Point{X: 80, Y: 290}, ui.Point{X: 81, Y: 181})
	if !slices.Equal(a.sel.idx, []int{0, 1}) {
		t.Fatalf("lasso selected %v", a.sel.idx)
	}

	// Drag inside the box: moved by (50, 20).
	drag(tt, ui.Point{X: 150, Y: 230}, ui.Point{X: 180, Y: 240}, ui.Point{X: 200, Y: 250})
	if !a.doc.Strokes[0].deleted || !a.doc.Strokes[1].deleted || a.doc.Strokes[2].deleted {
		t.Fatal("the strokes moved are not replaced")
	}
	if !slices.Equal(a.sel.idx, []int{3, 4}) {
		t.Fatalf("selected after moving: %v", a.sel.idx)
	}
	if p := a.doc.Strokes[3].Pts[0]; !near(p.X, 150) || !near(p.Y, 220) {
		t.Fatalf("moved to %v, want (150, 220)", p)
	}

	// The bottom right handle, dragged so the box doubles about its top
	// left corner.
	x0, y0, x1, y1 := a.selBox()
	drag(tt, ui.Point{X: x1, Y: y1}, ui.Point{X: x1 + 20, Y: y1 + 20}, ui.Point{X: 2*x1 - x0, Y: 2*y1 - y0})
	if !slices.Equal(a.sel.idx, []int{5, 6}) {
		t.Fatalf("selected after scaling: %v", a.sel.idx)
	}
	s3, s5 := a.doc.Strokes[3], a.doc.Strokes[5]
	if !near(s5.Size, 2*s3.Size) {
		t.Errorf("size %v after doubling %v", s5.Size, s3.Size)
	}
	wx0, wy0 := a.view.ToWorld(x0, y0)
	if p, q := s5.Pts[2], s3.Pts[2]; !near(p.X-wx0, 2*(q.X-wx0)) || !near(p.Y-wy0, 2*(q.Y-wy0)) {
		t.Errorf("scaled point %v from %v about (%v, %v)", p, q, wx0, wy0)
	}

	// Undo the scale, then the move: the first strokes are back.
	a.undo()
	if !a.doc.Strokes[5].deleted || a.doc.Strokes[3].deleted {
		t.Error("undo of the scale")
	}
	a.undo()
	if a.doc.Strokes[0].deleted || !a.doc.Strokes[3].deleted {
		t.Error("undo of the move")
	}
	if a.sel.any() {
		t.Error("undo keeps the selection")
	}
	a.redo()
	if a.doc.Strokes[3].deleted || !a.doc.Strokes[0].deleted {
		t.Error("redo of the move")
	}
}

func TestSelectDeleteAndEscape(t *testing.T) {
	a, tt := selectFixture(t)
	drag(tt, ui.Point{X: 560, Y: 180}, ui.Point{X: 700, Y: 180}, ui.Point{X: 700, Y: 290}, ui.Point{X: 560, Y: 290})
	if !slices.Equal(a.sel.idx, []int{2}) {
		t.Fatalf("lasso selected %v", a.sel.idx)
	}
	tt.KeyPress(0, ui.KeyEscape)
	tt.Frame()
	if a.sel.any() {
		t.Fatal("Escape keeps the selection")
	}
	drag(tt, ui.Point{X: 560, Y: 180}, ui.Point{X: 700, Y: 180}, ui.Point{X: 700, Y: 290}, ui.Point{X: 560, Y: 290})
	tt.KeyPress(0, ui.KeyBackspace)
	tt.Frame()
	if !a.doc.Strokes[2].deleted || a.sel.any() {
		t.Fatal("Backspace does not erase the selection")
	}
	a.undo()
	if a.doc.Strokes[2].deleted {
		t.Error("undo of the erase")
	}
	// A click outside clears; a tool change too.
	drag(tt, ui.Point{X: 80, Y: 180}, ui.Point{X: 300, Y: 180}, ui.Point{X: 300, Y: 290}, ui.Point{X: 80, Y: 290})
	a.tool.Set(int(ToolPencil))
	tt.Frame()
	if a.sel.any() {
		t.Error("changing the tool keeps the selection")
	}
}

// TestSelectSavedAndDrawn checks that a move is saved as the log replays
// it, and that the tiles show what drawing everything anew does, during
// and after the move.
func TestSelectSavedAndDrawn(t *testing.T) {
	a, tt := selectFixture(t)
	dir := t.TempDir()
	a.saver = &saver{dir: dir}
	a.saver.Compact(slices.Clone(a.doc.Strokes), nil, nil)
	drag(tt, ui.Point{X: 80, Y: 180}, ui.Point{X: 300, Y: 180}, ui.Point{X: 300, Y: 290}, ui.Point{X: 80, Y: 290})

	// Midway through a drag: the strokes show moving, not at their place.
	tt.PressButton(ui.Point{X: 150, Y: 230}, 0, 1)
	tt.MoveTo(ui.Point{X: 160, Y: 300})
	tt.Frame()
	mid := tt.Image()
	a.cache.invalidateAll()
	a.canvas.Repaint()
	tt.Frame()
	if n, w := diff(mid, tt.Image()); n > 0 {
		t.Errorf("midway: %d pixels differ from drawing everything anew (by up to %d)", n, w)
	}
	tt.ReleaseButton(ui.Point{X: 160, Y: 300}, 0)
	tt.Frame()
	tt.Advance(time.Second)
	got := tt.Image()
	a.cache.invalidateAll()
	a.canvas.Repaint()
	tt.Frame()
	if n, w := diff(got, tt.Image()); n > 0 {
		t.Errorf("after: %d pixels differ from drawing everything anew (by up to %d)", n, w)
	}

	a.saver.flush()
	d, _, _ := load(dir)
	same(t, "loaded", shown(d), shown(a.doc))
}

func TestExportArea(t *testing.T) {
	st := &Stroke{Size: 2, Flow: 1.1, Pts: []Point{{0, 0, 0.5}, {100, 50, 0.5}}}
	st.build()
	area, ppw := exportArea([]*Stroke{st})
	if area.X0 > st.bounds.X0-exportMargin+1e-3 || area.X1 < st.bounds.X1+exportMargin-1e-3 || ppw != exportScale {
		t.Errorf("area %v at %v for bounds %v", area, ppw, st.bounds)
	}
	big := &Stroke{Size: 2, Flow: 1.1, Pts: []Point{{0, 0, 0.5}, {10000, 0, 0.5}}}
	big.build()
	area, ppw = exportArea([]*Stroke{big})
	if long := (area.X1 - area.X0) * ppw; long > exportMax+1 {
		t.Errorf("an export %v pixels long", long)
	}
}

// TestRenderStrokes draws an export on the CPU (no window): dark where
// the stroke is, the paper elsewhere.
func TestRenderStrokes(t *testing.T) {
	st := &Stroke{Brush: BrushInk, Size: 3, Color: [3]float32{0, 0, 0}, Flow: 8, Pts: []Point{{0, 0, 0.8}, {60, 0, 0.8}}}
	st.build()
	img, err := renderStrokes([]*Stroke{st})
	if err != nil {
		t.Fatal(err)
	}
	area, ppw := exportArea([]*Stroke{st})
	if w := img.Bounds().Dx(); w != int(math.Ceil(float64((area.X1-area.X0)*ppw))) {
		t.Errorf("width %d", w)
	}
	at := func(x, y float32) uint8 {
		return img.RGBAAt(int((x-area.X0)*ppw), int((y-area.Y0)*ppw)).G
	}
	if v := at(30, 0); v > 60 {
		t.Errorf("the stroke's middle is %d", v)
	}
	if v := at(30, 12); v < 200 {
		t.Errorf("the paper is %d", v)
	}
}
