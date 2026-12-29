package main

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"nanopaper/locales"
)

// artApp is an app with two pages side by side, the drawing in and about them,
// and the pages edited with moveArt on. in are the strokes in the first page.
func artApp(t *testing.T) (a *app, tt *ui.Tester, in []int) {
	t.Helper()
	a = newApp()
	tt = ui.NewTester(a.layout, 900, 700)
	add := func(st *Stroke) int {
		a.doc.Add(st)
		return st.idx
	}
	line := func(layer int, pts ...Point) *Stroke {
		for i := range pts {
			pts[i].Pressure = 0.5
		}
		// Without the paper's grain, which stays as strokes move over it.
		return &Stroke{Brush: BrushPencilSmooth, Size: 3, Flow: 1.1, Layer: layer, Pts: pts}
	}
	a.doc.SetLayers([]Layer{{ID: 0}, {ID: 1}, {ID: 2, Hidden: true}}, nil)
	in = append(in,
		add(line(0, Point{X: 220, Y: 220}, Point{X: 260, Y: 260}, Point{X: 300, Y: 230})),
		add(line(1, Point{X: 230, Y: 300}, Point{X: 280, Y: 310})),                        // another layer
		add(line(2, Point{X: 230, Y: 330}, Point{X: 280, Y: 340})),                        // hidden
		add(square(240, 200, 40, 2, 0)),                                                   // a fill
		add(line(0, Point{X: 180, Y: 280}, Point{X: 220, Y: 280}, Point{X: 250, Y: 285}))) // out by a third
	add(line(0, Point{X: 150, Y: 250}, Point{X: 180, Y: 250}, Point{X: 210, Y: 250})) // in by a third
	add(line(0, Point{X: 100, Y: 100}, Point{X: 150, Y: 120}))
	add(line(0, Point{X: 440, Y: 220}, Point{X: 500, Y: 300})) // in the second page
	gone := add(line(0, Point{X: 250, Y: 250}, Point{X: 270, Y: 250}))
	a.doc.setDeleted(a.doc.Strokes[gone], true)
	a.doc.Erase([]int{gone})
	a.doc.SetBoards([]Board{{200, 180, 150, 200}, {420, 180, 150, 200}})
	a.afterChange()
	a.startBoards()
	a.moveArt.Set(true)
	tt.Frame()
	return a, tt, in
}

// places are where the strokes shown or on hidden layers are, erased left out.
func places(a *app) []string {
	var out []string
	for _, st := range a.doc.Strokes {
		if !st.deleted {
			out = append(out, fmt.Sprint(st.Brush, st.Layer, st.Size, st.hidden, st.Pts))
		}
	}
	slices.Sort(out)
	return out
}

// TestMoveArt: a page dragged takes the drawing in it along, by the mouse, a
// finger and the pencil: strokes of all layers with half their samples in it
// or more, whole, and no others. One undo puts both back, one redo moves them
// again, and the log keeps them. With the switch off the page moves alone.
func TestMoveArt(t *testing.T) {
	for _, by := range pressers {
		for _, on := range []bool{true, false} {
			t.Run(fmt.Sprint(by.name, on), func(t *testing.T) {
				a, tt, in := artApp(t)
				if by.name != "mouse" {
					a.tracker, a.touchscreen = iPadTracker{}, true
				}
				a.moveArt.Set(on)
				dir := t.TempDir()
				a.saver = &saver{dir: dir}
				a.save()
				was, pages := places(a), slices.Clone(a.doc.Boards)
				undos := len(a.doc.undo)

				by.press(a, tt, ui.Point{X: 320, Y: 350}, ui.Point{X: 350, Y: 430})
				tt.Frame()
				b := a.doc.Boards[0]
				if b != (Board{230, 260, 150, 200}) || a.doc.Boards[1] != pages[1] {
					t.Fatalf("pages %v", a.doc.Boards)
				}
				if len(a.doc.undo) != undos+1 {
					t.Fatalf("%d changes to undo, had %d", len(a.doc.undo), undos)
				}
				moved := places(a)
				if len(moved) != len(was) {
					t.Fatalf("%d strokes from %d", len(moved), len(was))
				}
				want := 0
				if on {
					want = len(in)
				}
				kept := 0
				for _, p := range moved {
					if slices.Contains(was, p) {
						kept++
					}
				}
				if kept != len(was)-want {
					t.Errorf("%d strokes stay, want %d", kept, len(was)-want)
				}
				if on {
					for _, i := range in {
						st := a.doc.Strokes[i]
						at := fmt.Sprint(st.Brush, st.Layer, st.Size, false, st.transformed(1, 30, 80).Pts)
						if !st.deleted || !slices.Contains(moved, at) {
							t.Errorf("stroke %d is not moved with the page", i)
						}
					}
				}
				a.undo()
				if !slices.Equal(places(a), was) || !slices.Equal(a.doc.Boards, pages) {
					t.Error("one undo does not put the page and its drawing back")
				}
				a.redo()
				if !slices.Equal(places(a), moved) || a.doc.Boards[0] != b {
					t.Error("one redo does not move them again")
				}
			})
		}
	}
}

// TestMoveArtSaved: the log has the page and its drawing where they got to.
func TestMoveArtSaved(t *testing.T) {
	a, tt, _ := artApp(t)
	dir := t.TempDir()
	a.saver = &saver{dir: dir}
	// The drawing there already, before the saver was.
	a.doc.journal = appendLayersRecord(nil, a.doc.Layers)
	for _, st := range a.doc.Strokes {
		a.doc.journal = appendStrokeRecord(a.doc.journal, st)
		if st.deleted {
			a.doc.journal = appendDeletedRecord(a.doc.journal, st.idx, true)
		}
	}
	a.save()
	drag(tt, ui.Point{X: 320, Y: 350}, ui.Point{X: 350, Y: 430})
	a.saver.flush()
	d, _, _ := load(dir)
	if !slices.Equal(d.Boards, a.doc.Boards) {
		t.Errorf("pages %v, want %v", d.Boards, a.doc.Boards)
	}
	same(t, "loaded", d.Strokes, shown(a.doc))
}

// TestMoveArtCanceled: a drag given up, and one another change comes into,
// leave all where it was and the strokes on the sheet.
func TestMoveArtCanceled(t *testing.T) {
	for name, stop := range map[string]func(a *app){
		"canceled": func(a *app) { a.end(ui.Point{X: 350, Y: 430}, true) },
		"done":     func(a *app) { a.stopBoards() },
		"undo and redo": func(a *app) {
			a.undo()
			a.redo()
		},
	} {
		a, tt, _ := artApp(t)
		was, pages := places(a), slices.Clone(a.doc.Boards)
		a.begin(ui.Point{X: 320, Y: 350}, 0.5)
		a.move(ui.Point{X: 350, Y: 430}, 0.5)
		tt.Frame()
		if a.bd.art == nil {
			t.Fatal("the drawing is not taken along")
		}
		stop(a)
		a.move(ui.Point{X: 360, Y: 440}, 0.5)
		a.end(ui.Point{X: 360, Y: 440}, false)
		tt.Frame()
		if got := places(a); !slices.Equal(got, was) {
			t.Errorf("%s: strokes\n%v\nwant\n%v", name, got, was)
		}
		if !slices.Equal(a.doc.Boards, pages) {
			t.Errorf("%s: pages %v, want %v", name, a.doc.Boards, pages)
		}
	}
	// Erased while the page is dragged, by a button another finger presses:
	// it does not come back as the drag ends.
	a, _, _ := artApp(t)
	a.begin(ui.Point{X: 320, Y: 350}, 0.5)
	a.move(ui.Point{X: 350, Y: 430}, 0.5)
	a.layer.Set(1)
	a.deleteLayer()
	n := len(places(a))
	a.end(ui.Point{X: 350, Y: 430}, false)
	if got := len(places(a)); got != n {
		t.Errorf("%d strokes after the drag, %d with the layer deleted", got, n)
	}
}

// TestMoveArtOverlap: a page dropped over another, then moved on, takes its
// own drawing and leaves the other's, whichever is on top.
func TestMoveArtOverlap(t *testing.T) {
	for i := range 2 {
		a, tt, _ := artApp(t)
		was := places(a)
		other := a.doc.Boards[1-i]
		from := a.doc.Boards[i]
		// Over the other but for a strip at its bottom, by which it is taken
		// again, whatever is on top.
		grab := ui.Point{X: from.X + 100, Y: from.Y + from.H - 10}
		on := ui.Point{X: grab.X + other.X - from.X, Y: grab.Y + 30}
		drag(tt, grab, on)
		drag(tt, on, ui.Point{X: on.X, Y: on.Y + 100})
		drag(tt, ui.Point{X: on.X, Y: on.Y + 100}, grab)
		tt.Frame()
		if a.doc.Boards[i] != from || a.doc.Boards[1-i] != other {
			t.Fatalf("pages %v", a.doc.Boards)
		}
		if got := places(a); !slices.Equal(got, was) {
			t.Errorf("page %d: strokes\n%v\nwant\n%v", i+1, got, was)
		}
	}
}

// TestMoveArtFrames: while a page moves with its drawing, no tile is drawn
// again, nor the sheet, and what shows is what shows once it is dropped, on a
// turned view too.
func TestMoveArtFrames(t *testing.T) {
	for _, angle := range []float32{0, 0.3} {
		a, tt, _ := artApp(t)
		a.placeWorld(300, 280, 450, 330, 1.3, angle)
		a.canvas.Repaint()
		for range 3 {
			tt.Frame()
		}
		w := func(x, y float32) ui.Point {
			return ui.Point{X: x*a.view.Zoom + a.view.TX, Y: y*a.view.Zoom + a.view.TY}
		}
		a.begin(w(320, 350), 0.5)
		for range 3 {
			a.move(w(322, 356), 0.5)
			tt.Frame()
		}
		art := a.bd.art
		if art == nil {
			t.Fatal("the drawing is not taken along")
		}
		tiles, sheets, own := a.cache.tilesDrawn, a.cache.sheet.draws, art.cache.tilesDrawn
		for i := range 20 {
			a.move(w(322+float32(i), 356), 0.5)
			tt.Frame()
		}
		if a.cache.tilesDrawn != tiles || a.cache.sheet.draws != sheets || art.cache.tilesDrawn != own {
			t.Errorf("at %v, 20 frames draw %d tiles, %d sheets and %d of the page's tiles again", angle,
				a.cache.tilesDrawn-tiles, a.cache.sheet.draws-sheets, art.cache.tilesDrawn-own)
		}
		// By whole pixels, as the drawing moves.
		to := w(320, 350)
		to.X, to.Y = to.X+26, to.Y+39
		a.move(to, 0.5)
		tt.Frame()
		during := tt.Image()
		a.end(to, false)
		for range 3 {
			tt.Frame()
		}
		after := tt.Image()
		diff, most := 0, 0
		for y := 90; y < 600; y++ { // off the bars
			for x := 70; x < 900; x++ {
				p, q := during.RGBAAt(x, y), after.RGBAAt(x, y)
				if d := int(math.Abs(float64(p.R) - float64(q.R))); d > 12 {
					diff++
					most = max(most, d)
				}
			}
		}
		if diff > 40 {
			t.Errorf("at %v, dropped, %d pixels change, by %d at most", angle, diff, most)
		}
	}
}

// TestMoveArtSetting: off with no setting, and kept as the bar's switch sets it.
func TestMoveArtSetting(t *testing.T) {
	dir := t.TempDir()
	a := newApp()
	a.applySettings(loadSettings(dir))
	if a.moveArt.Peek() {
		t.Fatal("on with no settings")
	}
	a.dataDir = dir
	tt := ui.NewTester(a.layout, 900, 600)
	a.startBoards()
	tt.Frame()
	if err := tt.Click(locales.MoveArt()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	b := newApp()
	b.applySettings(loadSettings(dir))
	if !a.moveArt.Peek() || !b.moveArt.Peek() {
		t.Error("the switch is not kept")
	}
}

// TestMoveArtLarge logs what taking and dropping a page full of strokes costs.
func TestMoveArtLarge(t *testing.T) {
	a := newApp()
	a.doc = sketchDoc(3000)
	for i, st := range a.doc.Strokes {
		st.idx = i
	}
	tt := ui.NewTester(a.layout, 900, 700)
	a.doc.SetBoards([]Board{{-300, -300, 4600, 4600}, {5000, 0, 100, 100}})
	a.afterChange()
	a.placeWorld(2000, 2000, 450, 350, 0.15, 0)
	a.startBoards()
	a.moveArt.Set(true)
	tt.Frame()
	t0 := time.Now()
	a.begin(ui.Point{X: 450, Y: 350}, 0.5)
	a.move(ui.Point{X: 470, Y: 350}, 0.5)
	lift := time.Since(t0)
	n := len(a.bd.art.idx)
	tt.Frame()
	t0 = time.Now()
	a.end(ui.Point{X: 470, Y: 350}, false)
	t.Logf("%d strokes: taken in %v, dropped in %v", n, lift, time.Since(t0))
}
