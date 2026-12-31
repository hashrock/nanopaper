package main

import (
	"image"
	"nanopaper/locales"
	"testing"

	"github.com/egoist/mygo/ui"
)

// loopStroke crosses itself, over the corner of four tiles.
func loopStroke(b Brush, fade float32) *Stroke {
	st := &Stroke{Brush: b, Size: 14, Flow: 8, Color: strokeColor(colBlue, b), Fade: fade}
	if b != BrushInk {
		st.Flow = 1.1
	}
	for _, p := range [][2]float32{{430, 520}, {500, 530}, {580, 520}, {590, 460}, {530, 440}, {505, 500}, {500, 570}} {
		st.Pts = append(st.Pts, Point{p[0], p[1], 0.9})
	}
	return st
}

// worst is the most a channel of a and b differs, and where.
func worst(a, b *image.RGBA) (d int, at image.Point) {
	for y := range a.Rect.Dy() {
		for x := range a.Rect.Dx() {
			p, q := a.RGBAAt(x, y), b.RGBAAt(x, y)
			for _, v := range [3]int{int(p.R) - int(q.R), int(p.G) - int(q.G), int(p.B) - int(q.B)} {
				if v = max(v, -v); v > d {
					d, at = v, image.Pt(x, y)
				}
			}
		}
	}
	return d, at
}

// mixed is a and b, half of each.
func mixed(a, b *image.RGBA) *image.RGBA {
	out := image.NewRGBA(a.Rect)
	for i := range a.Pix {
		out.Pix[i] = uint8((int(a.Pix[i]) + int(b.Pix[i]) + 1) / 2)
	}
	return out
}

// TestStrokeFadedEven: a stroke at half its opacity is half way from the
// paper to the stroke opaque at every pixel, where it crosses itself and
// where tiles meet too, with every brush, on the canvas and exported.
func TestStrokeFadedEven(t *testing.T) {
	for _, b := range []Brush{BrushInk, BrushPencilFaint, BrushPencilSmooth} {
		area := Rect{400, 400, 620, 620}
		export := func(ss ...*Stroke) *image.RGBA {
			for _, s := range ss {
				s.build()
			}
			img, err := renderArea(ss, area, 2, PaperSketch)
			if err != nil {
				t.Fatal(err)
			}
			return img
		}
		want := mixed(export(), export(loopStroke(b, 0)))
		if d, at := worst(want, export(loopStroke(b, 0.5))); d > 2 {
			t.Errorf("brush %d exported: %d off at %v", b, d, at)
		}
		canvas := func(ss ...*Stroke) *image.RGBA {
			a := newApp()
			tt := ui.NewTester(a.layout, 800, 700)
			for _, s := range ss {
				a.doc.Add(s)
			}
			tt.Frame()
			return tt.Image()
		}
		want = mixed(canvas(), canvas(loopStroke(b, 0)))
		if d, at := worst(want, canvas(loopStroke(b, 0.5))); d > 2 {
			t.Errorf("brush %d on the canvas: %d off at %v", b, d, at)
		}
	}
}

// TestLayerFaded: a layer at half its opacity shows as a whole: what is
// under another stroke of it does not show through.
func TestLayerFaded(t *testing.T) {
	draw := func(fade float32, ss ...*Stroke) *image.RGBA {
		for _, s := range ss {
			s.build()
		}
		img, err := renderArea(ss, Rect{0, 0, 300, 300}, 1, PaperSketch, Layer{ID: 0}, Layer{ID: 1, Fade: fade})
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	below := square(20, 20, 260, standard[7], 0)
	ink := loopStroke(BrushInk, 0)
	ink = ink.transformed(1, -400, -400)
	ink.Layer = 1
	on := []*Stroke{below, square(50, 50, 120, colRed, 1), square(100, 100, 120, colBlue, 1), ink}
	want := mixed(draw(0, below), draw(0, on...))
	if d, at := worst(want, draw(0.5, on...)); d > 2 {
		t.Errorf("%d off at %v", d, at)
	}
	if d, at := worst(draw(0, below), draw(1, on...)); d != 0 {
		t.Errorf("a layer clear shows: %d at %v", d, at)
	}
}

// TestExportInParts: a large picture with something faded, drawn in parts,
// is the same as drawn whole.
func TestExportInParts(t *testing.T) {
	st := loopStroke(BrushInk, 0.5)
	st.build()
	area := Rect{490, 490, 541, 500}
	got, err := renderArea([]*Stroke{st}, area, 42, PaperSketch)
	if err != nil {
		t.Fatal(err)
	}
	want, err := renderPart([]*Stroke{st}, area, 42, PaperSketch, BackPaper, nil, 0, 0, 2142, 420)
	if err != nil {
		t.Fatal(err)
	}
	if d, at := worst(want, got); got.Rect != want.Rect || d > 2 {
		t.Errorf("%d off at %v", d, at)
	}
}

// TestFadedLimit: strokes faded past the most pixels draw smaller, and show
// where they do else.
func TestFadedLimit(t *testing.T) {
	pic := func(limit int) (*image.RGBA, int) {
		a := newApp()
		var e easel
		tt := ui.NewTester(func() {
			ui.Box().Style().Draw(func(p *ui.Painter, r ui.Rect) {})
			a.layout()
			a.canvas.Draw(func(p *ui.Painter, r ui.Rect) {
				st := loopStroke(BrushInk, 0.5)
				st.build()
				tg := target{zoom: 1, unitPx: p.Scale(), clip: Rect{0, 0, r.W, r.H}}
				e.begin()
				e.plan(p, []*Stroke{st, st.transformed(1, -200, -200)}, nil, tg, limit, nil).show(p)
			})
		}, 800, 700)
		tt.Frame()
		return tt.Image(), e.px
	}
	full, n := pic(0)
	small, m := pic(20000)
	if m >= n {
		t.Errorf("%d pixels at the limit, %d without", m, n)
	}
	// In the middle of the line, away from its edges.
	for _, p := range []image.Point{{470, 527}, {270, 327}} {
		if a, b := full.RGBAAt(p.X, p.Y), small.RGBAAt(p.X, p.Y); max(a.R, b.R)-min(a.R, b.R) > 3 {
			t.Errorf("at %v %v, %v smaller", p, a, b)
		}
	}
}

// TestLiveFaded: the stroke being drawn shows as it does once drawn, on a
// view turned or not, on a layer faded too.
func TestLiveFaded(t *testing.T) {
	for _, angle := range []float32{0, 0.5} {
		a := newApp()
		tt := ui.NewTester(a.layout, 800, 600)
		a.tool.Set(int(ToolInk))
		a.size.Set(10)
		a.opacity.Set(50)
		a.angle = angle
		tt.Frame()
		a.fadeLayer(60)
		a.settleFade()
		a.begin(ui.Point{X: 200, Y: 300}, 1)
		for i := 1; i < 60; i++ {
			a.move(ui.Point{X: 200 + float32(i)*6, Y: 300 + float32(i%20)*4}, 1)
		}
		st := a.cur
		tt.Frame()
		live := tt.Image()
		a.cur = nil
		a.doc.Add(st)
		a.afterChange()
		tt.Frame()
		tol := 3
		if angle != 0 {
			tol = 40 // drawn at the tiles' pixels, then turned: its edges differ
		}
		if d, at := worst(live, tt.Image()); d > tol {
			t.Errorf("angle %v: %d off at %v", angle, d, at)
		}
		if st.Fade != 0.5 {
			t.Errorf("fade %v", st.Fade)
		}
	}
}

// TestFadedMoving: strokes faded show the same as they start to move.
func TestFadedMoving(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 700)
	a.doc.Add(loopStroke(BrushInk, 0.5))
	sq := square(300, 300, 150, colRed, 0)
	sq.Fade = 0.3
	a.doc.Add(sq)
	a.afterChange()
	a.fadeLayer(50)
	a.settleFade()
	a.selectAll()
	tt.Frame()
	before := tt.Image()
	a.startTransform(ui.Point{})
	tt.Frame()
	if d, at := worst(before, tt.Image()); d > 3 {
		t.Errorf("%d off at %v", d, at)
	}
	a.selMove(ui.Point{X: 20})
	a.selEnd(false)
	if st := a.doc.Strokes[a.sel.idx[0]]; st.Fade != 0.5 {
		t.Errorf("moved, its fade is %v", st.Fade)
	}
}

// TestOpacitySaved: opacities come back from the log, whatever the layer,
// and what is opaque is written as before there were any.
func TestOpacitySaved(t *testing.T) {
	for _, s := range []*Stroke{{Fade: 0.35}, {Fade: 0.95, Layer: 300}, {Layer: 2}, {}} {
		s.Pts = []Point{{1, 2, 1}, {3, 4, 1}}
		rec := appendStrokeRecord(nil, s)
		got, err := decodeStroke(rec[2:])
		if err != nil || got.Fade != s.Fade || got.Layer != s.Layer || len(got.Pts) != 2 {
			t.Errorf("%+v came back %+v, %v", s, got, err)
		}
	}
	for _, ls := range [][]Layer{{{ID: 0, Fade: 0.5}, {ID: 3, Hidden: true}}, {{ID: 0}, {ID: 1}}, {{ID: 0, Fade: 1}}} {
		got, err := decodeLayers(appendLayersRecord(nil, ls)[2:])
		if err != nil || len(got) != len(ls) {
			t.Fatal(got, err)
		}
		for i := range ls {
			if got[i] != ls[i] {
				t.Errorf("%+v came back %+v", ls[i], got[i])
			}
		}
	}
	if n := len(appendLayersRecord(nil, []Layer{{ID: 0}, {ID: 1}})); n != 2+1+4 {
		t.Errorf("layers opaque take %d bytes", n)
	}
	dir := t.TempDir()
	a := newApp()
	a.opacity.Set(40)
	saveSettings(dir, a.settingsNow())
	b := newApp()
	b.applySettings(loadSettings(dir))
	if b.opacity.Peek() != 40 {
		t.Errorf("the opacity drawn with came back %v", b.opacity.Peek())
	}
}

// TestOpacitySliders: a drag of the layer's slider is one change to undo;
// that of the color's changes the strokes selected, at once too.
func TestOpacitySliders(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 900, 700)
	a.doc.Add(loopStroke(BrushInk, 0))
	a.afterChange()
	a.layersOpen.Set(true)
	tt.Frame()
	drag := func(name string) {
		t.Helper()
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("no slider %q", name)
		}
		tt.Drag(ui.Point{X: r.X + r.W*0.9, Y: r.Y + r.H/2}, ui.Point{X: r.X + r.W*0.5, Y: r.Y + r.H/2})
		tt.Frame()
	}
	drag(locales.LayerOpacity())
	if f := layerFade(a.doc.Layers, 0); f < 0.3 || f > 0.7 {
		t.Fatalf("the layer's fade is %v", f)
	}
	if n := len(a.doc.undo); n != 2 {
		t.Errorf("%d changes to undo, not the stroke and the opacity", n)
	}
	a.undo()
	tt.Frame()
	if f := layerFade(a.doc.Layers, 0); f != 0 || a.layerOpacity.Peek() != 100 {
		t.Errorf("undone, the fade is %v and the slider at %v", f, a.layerOpacity.Peek())
	}
	a.layersOpen.Set(false)
	tt.Frame()
	a.selectAll()
	a.sizeOpen.Set(true)
	tt.Frame()
	drag(locales.ColorOpacity())
	st := a.doc.Strokes[a.sel.idx[0]]
	if st.Fade < 0.3 || st.Fade > 0.7 || len(a.doc.undo) != 2 {
		t.Errorf("the stroke selected has the fade %v, with %d changes", st.Fade, len(a.doc.undo))
	}
}
