package main

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestPages adds pages through the guide, as a storyboard's, and checks
// their size and places, undo, and that they are saved.
func TestPages(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 900, 600)
	dir := t.TempDir()
	a.saver = &saver{dir: dir}
	a.doc.Add(&Stroke{Size: 3, Flow: 1.1, Pts: []Point{{300, 250, 0.5}, {400, 300, 0.5}}})
	a.afterChange()
	tt.Frame()

	a.startFraming()
	tt.Frame()
	f := a.frameWorld()
	if r := f.H / f.W; math.Abs(float64(r)-math.Sqrt2) > 1e-3 {
		t.Fatalf("an A4 guide %v × %v", f.W, f.H)
	}
	for range 3 {
		tt.Click("ページに追加")
		tt.Frame()
	}
	b := a.doc.Boards
	if len(b) != 3 || a.pageCount.Peek() != 3 {
		t.Fatalf("%d pages", len(b))
	}
	for i := 1; i < 3; i++ {
		if b[i].W != b[0].W || b[i].H != b[0].H {
			t.Errorf("page %d is %v × %v, the first %v × %v", i+1, b[i].W, b[i].H, b[0].W, b[0].H)
		}
		if b[i].X >= b[i-1].X-b[0].W || b[i].Y != b[i-1].Y {
			t.Errorf("page %d at %v, not left of page %d at %v", i+1, b[i], i, b[i-1])
		}
	}

	// Leaving the guide and coming back keeps the pages' size.
	a.stopFraming()
	a.zoomAt(450, 300, 1.7)
	a.startFraming()
	if g := a.frameWorld(); g.W != b[0].W || g.H != b[0].H {
		t.Errorf("guide %v × %v after zooming, pages %v × %v", g.W, g.H, b[0].W, b[0].H)
	}
	a.stopFraming()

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
	sv.Compact(d.Strokes, d.Boards)
	sv.flush()
	d2, _, compact2 := load(dir)
	if !slices.Equal(d2.Boards, want) || compact2 {
		t.Errorf("compacted: pages %v (compact again %v)", d2.Boards, compact2)
	}
	same(t, "compacted", d2.Strokes, shown(a.doc))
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
	img, err := renderArea(j.strokes, j.area, j.ppw)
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
