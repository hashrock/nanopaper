package main

import (
	"math"
	"nanopaper/locales"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestPages adds pages in the artboard mode, as a storyboard's, and
// checks their size and places, undo, and that they are saved.
func TestPages(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 900, 600)
	dir := t.TempDir()
	a.saver = &saver{dir: dir}
	a.doc.Add(&Stroke{Size: 3, Flow: 1.1, Pts: []Point{{300, 250, 0.5}, {400, 300, 0.5}}})
	a.afterChange()
	tt.Frame()

	a.startBoards()
	tt.Frame()
	for range 3 {
		tt.Click(locales.AddPage())
		tt.Frame()
		a.boardSel.Set(-1) // the bar adds again
		tt.Frame()
	}
	b := a.doc.Boards
	if len(b) != 3 || a.pageCount.Peek() != 3 {
		t.Fatalf("%d pages", len(b))
	}
	if r := b[0].H / b[0].W; math.Abs(float64(r)-math.Sqrt2) > 1e-3 {
		t.Fatalf("an A4 page %v × %v", b[0].W, b[0].H)
	}
	for i := 1; i < 3; i++ {
		if b[i].W != b[0].W || b[i].H != b[0].H {
			t.Errorf("page %d is %v × %v, the first %v × %v", i+1, b[i].W, b[i].H, b[0].W, b[0].H)
		}
		if b[i].X >= b[i-1].X-b[0].W || b[i].Y != b[i-1].Y {
			t.Errorf("page %d at %v, not left of page %d at %v", i+1, b[i], i, b[i-1])
		}
	}

	a.undo()
	if len(a.doc.Boards) != 2 {
		t.Fatalf("undo leaves %d pages", len(a.doc.Boards))
	}
	a.redo()
	a.movePage(0, 1)
	if a.doc.Boards[0] != b[1] || a.doc.Boards[1] != b[0] {
		t.Error("moving a page")
	}
	a.deletePage(2)
	want := slices.Clone(a.doc.Boards)

	a.saver.flush()
	d, _, compact := load(dir)
	if !slices.Equal(d.Boards, want) {
		t.Errorf("loaded pages %v, want %v", d.Boards, want)
	}
	if !compact {
		t.Error("a log setting the pages many times is not compacted")
	}
	// Compacted, the log keeps them, once.
	sv := &saver{dir: dir}
	sv.Compact(d.Strokes, d.Boards, nil)
	sv.flush()
	d2, _, compact2 := load(dir)
	if !slices.Equal(d2.Boards, want) || compact2 {
		t.Errorf("compacted: pages %v (compact again %v)", d2.Boards, compact2)
	}
	same(t, "compacted", d2.Strokes, shown(a.doc))
}

// TestBoardEdit drags a page out, moves it, sizes it by a corner (its
// proportions kept) and an edge, and taps off it.
func TestBoardEdit(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 900, 600)
	a.startBoards()
	a.frameRatio.Set(2) // square
	tt.Frame()

	// Dragged out from (300, 200) to (400, 260): a square of the larger, 100.
	drag(tt, ui.Point{X: 300, Y: 200}, ui.Point{X: 350, Y: 230}, ui.Point{X: 400, Y: 260})
	if len(a.doc.Boards) != 1 || a.boardSel.Peek() != 0 {
		t.Fatalf("%d pages, selected %d", len(a.doc.Boards), a.boardSel.Peek())
	}
	if b := a.doc.Boards[0]; b != (Board{300, 200, 100, 100}) {
		t.Fatalf("a page dragged out at %v", b)
	}
	// A short drag off the pages makes none.
	drag(tt, ui.Point{X: 600, Y: 400}, ui.Point{X: 605, Y: 402})
	if len(a.doc.Boards) != 1 || a.boardSel.Peek() != -1 {
		t.Fatalf("after a tap off: %d pages, selected %d", len(a.doc.Boards), a.boardSel.Peek())
	}

	// Moved by its body.
	drag(tt, ui.Point{X: 350, Y: 250}, ui.Point{X: 360, Y: 250}, ui.Point{X: 380, Y: 270})
	if b := a.doc.Boards[0]; b != (Board{330, 220, 100, 100}) {
		t.Fatalf("moved to %v", b)
	}
	// Sized by its bottom right corner, about the top left, kept square.
	drag(tt, ui.Point{X: 430, Y: 320}, ui.Point{X: 450, Y: 330}, ui.Point{X: 480, Y: 340})
	if b := a.doc.Boards[0]; b != (Board{330, 220, 150, 150}) {
		t.Fatalf("sized by a corner to %v", b)
	}
	// By its left edge: wider only.
	drag(tt, ui.Point{X: 330, Y: 295}, ui.Point{X: 320, Y: 295}, ui.Point{X: 300, Y: 295})
	if b := a.doc.Boards[0]; b != (Board{300, 220, 180, 150}) {
		t.Fatalf("sized by an edge to %v", b)
	}
	a.undo()
	if b := a.doc.Boards[0]; b != (Board{330, 220, 150, 150}) {
		t.Errorf("undo leaves %v", b)
	}

	// Nothing is drawn meanwhile; a tool leaves the pages.
	if len(a.doc.Strokes) != 0 {
		t.Errorf("%d strokes drawn editing pages", len(a.doc.Strokes))
	}
	a.tool.Set(int(ToolInk))
	tt.Frame()
	if a.boardMode.Peek() {
		t.Error("still editing pages with the pen chosen")
	}
}

// TestPagesPanelDelete deletes every page from the list of pages: it shows
// them as they go, and the last goes without a crash.
func TestPagesPanelDelete(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 900, 600)
	a.doc.SetBoards([]Board{{0, 0, 100, 141}, {200, 0, 100, 141}})
	a.afterChange()
	tt.Frame()
	tt.Click(locales.Pages())
	tt.Frame()
	tt.Click(locales.Delete())
	tt.Frame()
	if _, ok := tt.Find(locales.PageN(2)); ok || len(a.doc.Boards) != 1 {
		t.Fatalf("after deleting one: %d pages, page 2 still listed %v", len(a.doc.Boards), ok)
	}
	tt.Click(locales.Delete())
	tt.Frame()
	if len(a.doc.Boards) != 0 {
		t.Fatalf("%d pages", len(a.doc.Boards))
	}
	if _, ok := tt.Find(locales.PagesEmpty()); !ok {
		t.Error("the list does not say there are none")
	}
}

// TestPageDrag drags a page by its tab with the select tool.
func TestPageDrag(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 900, 600)
	a.doc.SetBoards([]Board{{200, 200, 100, 141}})
	a.afterChange()
	a.tool.Set(int(ToolSelect))
	tt.Frame()
	tab := a.pageTab(0)
	from := ui.Point{X: tab.X + 5, Y: tab.Y + 5}
	drag(tt, from, ui.Point{X: from.X + 20, Y: from.Y}, ui.Point{X: from.X + 50, Y: from.Y + 30})
	if b := a.doc.Boards[0]; b.X != 250 || b.Y != 230 {
		t.Fatalf("page at %v after a drag by (50, 30)", b)
	}
	if a.sel.any() {
		t.Error("dragging a page selects strokes")
	}
	a.undo()
	if b := a.doc.Boards[0]; b.X != 200 || b.Y != 200 {
		t.Errorf("undo leaves the page at %v", b)
	}
}

// TestPageExport draws a page: its proportions at the size the settings
// ask, with the strokes inside it and not the others.
func TestPageExport(t *testing.T) {
	a := newApp()
	in := &Stroke{Brush: BrushInk, Size: 4, Color: [3]float32{0, 0, 0}, Flow: 8, Pts: []Point{{20, 70, 0.8}, {80, 70, 0.8}}}
	out := &Stroke{Brush: BrushInk, Size: 4, Color: [3]float32{0, 0, 0}, Flow: 8, Pts: []Point{{500, 70, 0.8}, {560, 70, 0.8}}}
	a.doc.Add(in)
	a.doc.Add(out)
	a.exportSize.Set(0) // 1024
	j := a.boardJob(Board{0, 0, 100, 141.42}, "page-001")
	if len(j.strokes) != 1 {
		t.Fatalf("%d strokes in the page", len(j.strokes))
	}
	path := filepath.Join(t.TempDir(), "p.png")
	if err := writeJob(j, path); err != nil {
		t.Fatal(err)
	}
	img, err := renderArea(j.strokes, j.area, j.ppw, PaperSketch)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := img.Bounds().Dx(), img.Bounds().Dy(); w != 725 || h != 1024 {
		t.Errorf("a page of %d × %d pixels", w, h)
	}
	if v := img.RGBAAt(int(50*j.ppw), int(70*j.ppw)).G; v > 60 {
		t.Errorf("the stroke in the page is %d", v)
	}
	if st, err := os.Stat(path); err != nil || st.Size() == 0 {
		t.Errorf("no PNG written: %v", err)
	}
}

// TestBoardFinger moves a page with a finger; a finger off the pages pans,
// and a tap of it there selects none.
func TestBoardFinger(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 900, 600)
	a.doc.SetBoards([]Board{{300, 200, 100, 100}})
	a.afterChange()
	a.startBoards()
	tt.Frame()
	// What the canvas hears from MyGo of a finger on iPad.
	ev := func(k ui.PointerEventKind, x, y float32) {
		a.pointer(ui.PointerEvent{Kind: k, X: x, Y: y, Pointer: ui.PointerTouch})
	}
	ev(ui.PointerPress, 350, 250)
	ev(ui.PointerMove, 370, 250)
	ev(ui.PointerMove, 390, 260)
	ev(ui.PointerRelease, 390, 260)
	tt.Frame()
	if b := a.doc.Boards[0]; b != (Board{340, 210, 100, 100}) || a.boardSel.Peek() != 0 {
		t.Fatalf("a finger moved the page to %v, selected %d", b, a.boardSel.Peek())
	}
	v := a.view
	ev(ui.PointerPress, 700, 450)
	ev(ui.PointerMove, 650, 420)
	ev(ui.PointerRelease, 650, 420)
	tt.Frame()
	if a.view.TX != v.TX-50 || a.view.TY != v.TY-30 || a.doc.Boards[0] != (Board{340, 210, 100, 100}) {
		t.Fatalf("a finger off the pages: view %v from %v, page %v", a.view, v, a.doc.Boards[0])
	}
	if a.boardSel.Peek() != 0 {
		t.Error("a pan unselects the page")
	}
	ev(ui.PointerPress, 700, 450)
	ev(ui.PointerRelease, 701, 450)
	tt.Frame()
	if a.boardSel.Peek() != -1 {
		t.Error("a tap off the pages leaves one selected")
	}
}
