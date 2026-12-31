package main

import (
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"nanopaper/locales"

	"github.com/egoist/mygo/ui"
)

// wave is a curving line of few samples, far apart, its pressure changing.
func wave(b Brush, size, x, y float32) *Stroke {
	st := &Stroke{Brush: b, Size: size, Color: strokeColor(standard[0], b), Flow: 1.1}
	if b == BrushInk {
		st.Flow = 8
	}
	for i := range 13 {
		f := float32(i) / 12
		st.Pts = append(st.Pts, Point{x + 500*f*f*0.4 + 300*f, y + 50*float32(math.Sin(float64(i)*0.9)), 0.3 + 0.6*f})
	}
	return st
}

// drawnStrokes are the strokes shown, in the order they draw.
func drawnStrokes(d *Document) []*Stroke { return append([]*Stroke(nil), d.ordered()...) }

// TestErasePart: the eraser taking parts clears what it goes over and leaves
// every other pixel as it was, the tiles kept show what drawing anew does,
// and it is one change to undo.
func TestErasePart(t *testing.T) {
	// crop is the drawing alone: the buttons change with what can be undone.
	crop := func(m *image.RGBA) *image.RGBA {
		c := image.NewRGBA(image.Rect(0, 0, 640, 460))
		draw.Draw(c, c.Bounds(), m, image.Pt(130, 120), draw.Src)
		return c
	}
	for _, fade := range []float32{0, 0.5} {
		for _, b := range []Brush{BrushInk, BrushPencilFaint} {
			a := newApp()
			tt := ui.NewTester(a.layout, 800, 600)
			tt.SetScale(1)
			tt.Frame()
			st := wave(b, 6, 150, 300)
			st.Fade = fade
			a.doc.Add(st)
			a.afterChange()
			tt.Frame()
			before := crop(tt.Image())
			a.tool.Set(int(ToolEraser))
			a.eraseParts.Set(1)
			// Down across it, and up again farther on.
			path := []ui.Point{{X: 300, Y: 200}, {X: 310, Y: 420}, {X: 430, Y: 430}, {X: 440, Y: 190}}
			a.begin(path[0], 1)
			for _, p := range path[1:] {
				a.move(p, 1)
				tt.Frame()
			}
			a.end(path[3], false)
			a.showEraser = false // the ring away
			a.canvas.Repaint()
			tt.Frame()
			if n := len(a.doc.ordered()); n != 3 {
				t.Fatalf("brush %d: %d pieces left, not 3", b, n)
			}
			after := crop(tt.Image())
			r := a.eraserRadius()
			in, out, gone, worst := 0, 0, 0, 0
			o := a.canvas.Bounds()
			for y := 0; y < 460; y++ {
				for x := 0; x < 640; x++ {
					dx, dy := float32(x)+130.5-o.X, float32(y)+120.5-o.Y
					near := float32(1e9)
					for i := 1; i < len(path); i++ {
						near = min(near, distSeg(dx, dy, path[i-1].X, path[i-1].Y, path[i].X, path[i].Y))
					}
					p, q := before.RGBAAt(x, y), after.RGBAAt(x, y)
					d := max(int(p.R)-int(q.R), int(q.R)-int(p.R))
					switch {
					case near < r-1:
						if d > 20 {
							gone++
						}
						if q.R < 200 {
							in++
						}
					case near > r+2*6+1 && d > 255/4:
						// Short segments merge from the piece's end on, which may
						// move an edge by the quarter pixel mergeRun allows.
						out++
						worst = max(worst, d)
					}
				}
			}
			if in > 0 || gone == 0 || out > 0 {
				t.Errorf("brush %d, fade %v: under the eraser %d pixels of ink are left and %d went; away from it %d changed, by up to %d", b, fade, in, gone, out, worst)
			}
			a.cache.invalidateAll()
			a.canvas.Repaint()
			tt.Frame()
			if n, worst := diff(after, crop(tt.Image())); n > 0 {
				t.Errorf("brush %d: %d pixels differ from drawing anew (by up to %d)", b, n, worst)
			}
			a.undo()
			a.showEraser = false
			a.canvas.Repaint()
			tt.Frame()
			if n, _ := diff(before, crop(tt.Image())); n > 0 || len(a.doc.ordered()) != 1 {
				t.Errorf("brush %d: undone, %d pixels are not as before", b, n)
			}
			a.redo()
			tt.Frame()
			if n, _ := diff(after, crop(tt.Image())); n > 0 {
				t.Errorf("brush %d: done again, %d pixels are not as they were", b, n)
			}
		}
	}
}

// TestErasePartPlace: what is left of a line stays under what was over it,
// erased twice, saved and loaded, and drawn over a fill the fill stays whole.
func TestErasePartPlace(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	tt.Frame()
	dir := t.TempDir()
	a.saver = &saver{dir: dir}
	a.doc.Add(square(100, 100, 300, colRed, 0))
	a.doc.Add(wave(BrushInk, 5, 150, 250))
	over := square(420, 150, 200, colBlue, 0)
	a.doc.Add(over)
	a.afterChange()
	a.tool.Set(int(ToolEraser))
	a.eraseParts.Set(1)
	for _, x := range []float32{300, 380} {
		a.begin(ui.Point{X: x, Y: 180}, 1)
		a.move(ui.Point{X: x, Y: 330}, 1)
		a.end(ui.Point{X: x, Y: 330}, false)
	}
	check := func(when string, d *Document) {
		t.Helper()
		got := d.ordered()
		if len(got) != 5 || got[0].Brush != BrushFill || got[4].Brush != BrushFill || got[4].Pts[0].X != 420 {
			t.Fatalf("%s: %d strokes, or out of order", when, len(got))
		}
		for _, s := range got[1:4] {
			if s.Cut.whole() {
				t.Errorf("%s: a piece is whole", when)
			}
		}
	}
	check("erased", a.doc)
	want := drawnStrokes(a.doc)
	a.saver.flush()
	d, _, compact := load(dir)
	check("loaded", d)
	if !compact {
		t.Error("a log with pieces is not written anew")
	}
	// Written anew, they need no places.
	sv := &saver{dir: dir}
	sv.Compact(d.Strokes, nil, nil)
	sv.flush()
	d, _, compact = load(dir)
	check("loaded again", d)
	if compact {
		t.Error("a log written anew is written again")
	}
	for i, s := range d.ordered() {
		s.ensure()
		if len(s.segs) != len(want[i].segs) {
			t.Fatalf("stroke %d: %d segments loaded, not %d", i, len(s.segs)/8, len(want[i].segs)/8)
		}
		for k, v := range s.segs {
			if abs32(v-want[i].segs[k]) > 0.02 {
				t.Fatalf("stroke %d: segment %d is off by %v", i, k/8, v-want[i].segs[k])
			}
		}
	}
}

// TestErasePartCanceled: a second finger landing brings all of it back; the
// whole of a line rubbed away leaves nothing; a dot goes whole.
func TestErasePartCanceled(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	tt.Frame()
	st := wave(BrushInk, 3, 150, 250)
	a.doc.Add(st)
	a.doc.Add(&Stroke{Brush: BrushInk, Size: 3, Flow: 8, Pts: []Point{{100, 100, 0.5}}})
	a.afterChange()
	a.tool.Set(int(ToolEraser))
	a.eraseParts.Set(1)
	a.begin(ui.Point{X: 300, Y: 180}, 1)
	a.move(ui.Point{X: 300, Y: 330}, 1)
	if len(a.doc.ordered()) != 3 {
		t.Fatalf("%d strokes while erasing, not 3", len(a.doc.ordered()))
	}
	a.end(ui.Point{}, true)
	if got := a.doc.ordered(); len(got) != 2 || got[0] != st || len(a.doc.undo) != 2 {
		t.Error("canceled, the line is not as it was")
	}
	a.begin(ui.Point{X: 100, Y: 100}, 1)
	for _, p := range st.Pts {
		a.move(ui.Point{X: p.X, Y: p.Y}, 1)
	}
	a.end(ui.Point{}, false)
	if n := len(a.doc.ordered()); n != 0 {
		t.Errorf("all rubbed away, %d strokes are left", n)
	}
	// Nothing under the eraser: nothing to undo.
	n := len(a.doc.undo)
	a.begin(ui.Point{X: 700, Y: 500}, 1)
	a.end(ui.Point{}, false)
	if len(a.doc.undo) != n {
		t.Error("erasing nothing can be undone")
	}
}

// TestPieceTaken: a piece moves, and the lasso takes it by what shows of it.
func TestPieceTaken(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	tt.Frame()
	// Two samples only: no piece holds more than one of its own.
	a.doc.Add(&Stroke{Brush: BrushInk, Size: 3, Flow: 8, Pts: []Point{{100, 300, 0.5}, {700, 300, 0.5}}})
	a.tool.Set(int(ToolEraser))
	a.eraseParts.Set(1)
	for _, x := range []float32{300, 500} {
		a.begin(ui.Point{X: x, Y: 300}, 1)
		a.end(ui.Point{X: x, Y: 300}, false)
	}
	a.tool.Set(int(ToolSelect))
	got := a.lassoPick([]ui.Point{{X: 300, Y: 250}, {X: 500, Y: 250}, {X: 500, Y: 350}, {X: 300, Y: 350}})
	if len(got) != 1 {
		t.Fatalf("the lasso takes %d strokes, not the middle piece", len(got))
	}
	st := a.doc.Strokes[got[0]]
	m := st.transformed(2, 10, 0)
	m.build()
	if w, v := st.bounds.X1-st.bounds.X0, m.bounds.X1-m.bounds.X0; abs32(v-2*w) > 0.5 {
		t.Errorf("twice as large, the piece is %v wide, not %v", v, 2*w)
	}
}

// TestEraserSetting: the popover has what the eraser takes while it is the
// tool, in the place of the pencil's texture, and it is kept.
func TestEraserSetting(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	a.sizeOpen.Set(true)
	tt.Frame()
	if _, ok := tt.Find(locales.EraserPart()); ok {
		t.Error("the eraser's setting shows with the pencil")
	}
	a.tool.Set(int(ToolEraser))
	for range 40 {
		tt.Frame()
	}
	if _, ok := tt.Find(locales.PencilSmooth()); ok {
		t.Error("the pencil's texture shows with the eraser")
	}
	tt.Click(locales.EraserPart())
	tt.Frame()
	if a.eraseParts.Peek() != 1 {
		t.Fatal("the setting does nothing")
	}
	b := newApp()
	b.applySettings(a.settingsNow())
	if b.eraseParts.Peek() != 1 {
		t.Error("the setting is not kept")
	}
}

// TestErasePartShots writes pictures of it to $HASHPAPER_SHOTS_CUT.
func TestErasePartShots(t *testing.T) {
	dir := os.Getenv("HASHPAPER_SHOTS_CUT")
	if dir == "" {
		t.Skip("HASHPAPER_SHOTS_CUT not set")
	}
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	tt.SetScale(2)
	tt.SetLocale("ja")
	defer tt.SetLocale("")
	for i, b := range []Brush{BrushInk, BrushPencilFaint, BrushPencilSmoothFaint} {
		a.doc.Add(wave(b, 5, 170, 170+float32(i)*130))
	}
	a.afterChange()
	a.tool.Set(int(ToolEraser))
	a.eraseParts.Set(1)
	a.sizeOpen.Set(true)
	for i, x := range []float32{420, 520, 600} {
		a.begin(ui.Point{X: x, Y: 90}, 1)
		a.move(ui.Point{X: x + 30 - 20*float32(i), Y: 540}, 1)
		a.end(ui.Point{X: x, Y: 540}, false)
	}
	for range 60 {
		tt.Frame()
	}
	f, err := os.Create(filepath.Join(dir, "cut.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, tt.Image())
}
