package main

import (
	"image"
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestCacheIncremental checks that drawing only the tiles a pan brings
// into view or a change touches shows what drawing everything anew does.
func TestCacheIncremental(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 400, 300)
	tt.SetScale(2)
	d := sketchDoc(300)
	for _, s := range d.Strokes {
		a.doc.Add(s)
	}
	a.view = View{Zoom: 0.15}
	a.canvas.Repaint()
	tt.Frame()
	tt.Advance(time.Second) // the zoom rests
	// Pans in all directions, some by fractions of a DIP, then strokes
	// added, then more pans.
	for i, m := range [][2]float32{{13, 0}, {0, -7.3}, {-21.5, 9}, {3, 3}, {-40, -25}} {
		a.panBy(m[0], m[1])
		tt.Frame()
		if i == 2 {
			for j := 0; j < 3; j++ {
				st := &Stroke{Size: 3, Flow: 1.1, Pts: []Point{{float32(j) * 300, 200, 0.5}, {float32(j)*300 + 900, 1400, 0.8}}}
				a.doc.Add(st)
				a.canvas.Repaint()
				tt.Frame()
			}
		}
	}
	same := func(when string) {
		t.Helper()
		got := tt.Image()
		a.cache.invalidateAll()
		a.canvas.Repaint()
		tt.Frame()
		if n, worst := diff(got, tt.Image()); n > 0 {
			t.Errorf("%s: %d pixels differ from drawing everything anew (by up to %d)", when, n, worst)
		}
	}
	same("after pans and strokes")

	// Erase across the view, then undo it.
	a.tool.Set(int(ToolEraser))
	tt.Drag(ui.Point{X: 90, Y: 50}, ui.Point{X: 350, Y: 250})
	erased := 0
	for _, s := range a.doc.Strokes {
		if s.deleted {
			erased++
		}
	}
	if erased == 0 {
		t.Fatal("the eraser erased nothing")
	}
	a.panBy(5, -9)
	tt.Frame()
	same("after erasing")
	a.undo()
	tt.Frame()
	same("after undo")
}

// diff counts the pixels that differ by more than 2 in a channel.
func diff(a, b *image.RGBA) (n, worst int) {
	for i := range a.Pix {
		d := int(a.Pix[i]) - int(b.Pix[i])
		d = max(d, -d)
		worst = max(worst, d)
		if d > 2 && i%4 == 0 {
			n++
		}
	}
	return n, worst
}

// TestCacheZoom checks that while the zoom changes no tile is drawn (the
// tiles drawn before show scaled), and that once it rests the tiles are
// drawn at it, as drawing everything anew does.
func TestCacheZoom(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 400, 300)
	tt.SetScale(2)
	for _, s := range sketchDoc(300).Strokes {
		a.doc.Add(s)
	}
	a.view = View{Zoom: 0.1}
	a.canvas.Repaint()
	tt.Frame()
	tt.Advance(time.Second)
	before := a.cache.tilesDrawn
	for i := 0; i < 5; i++ { // a pinch, out then in
		k := float32(0.8)
		if i >= 3 {
			k = 1.6
		}
		a.zoomAt(200, 150, k)
		tt.Frame()
	}
	if n := a.cache.tilesDrawn - before; n != 0 {
		t.Errorf("%d tiles drawn while zooming", n)
	}
	if a.cache.ov.cv == nil {
		t.Error("no overview shown while zooming")
	}
	tt.Advance(time.Second)
	if a.cache.tilesDrawn == before {
		t.Fatal("no tiles drawn once the zoom rested")
	}
	got := tt.Image()
	a.cache.invalidateAll()
	a.canvas.Repaint()
	tt.Frame()
	if n, worst := diff(got, tt.Image()); n > 0 {
		t.Errorf("%d pixels differ from drawing everything anew (by up to %d)", n, worst)
	}
}

// TestCacheSameTiles: a tile marked to draw again but with the strokes it
// shows, at the zoom it shows them, is not drawn: a stroke added and erased
// between two frames, many changes at once, a zoom away and back.
func TestCacheSameTiles(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 400, 300)
	tt.SetScale(2)
	for _, s := range sketchDoc(300).Strokes {
		a.doc.Add(s)
	}
	a.view = View{Zoom: 0.15}
	a.canvas.Repaint()
	tt.Frame()
	tt.Advance(time.Second)

	before := a.cache.tilesDrawn
	st := &Stroke{Size: 3, Flow: 1.1, Pts: []Point{{100, 100, 0.5}, {1500, 900, 0.8}}}
	a.doc.Add(st)
	a.doc.setDeleted(st, true)
	a.canvas.Repaint()
	tt.Frame()
	if n := a.cache.tilesDrawn - before; n != 0 {
		t.Errorf("a stroke added and erased between two frames: %d tiles drawn", n)
	}

	// Many changes at once (dirtyAll), each brought back.
	var flipped []*Stroke
	for _, s := range a.doc.Strokes {
		if !s.deleted && len(flipped) < 300 {
			a.doc.setDeleted(s, true)
			flipped = append(flipped, s)
		}
	}
	for _, s := range flipped {
		a.doc.setDeleted(s, false)
	}
	a.canvas.Repaint()
	tt.Frame()
	if n := a.cache.tilesDrawn - before; n != 0 {
		t.Errorf("many changes undone: %d tiles drawn", n)
	}

	// Away and back: the tiles not shown between draw nothing.
	saved := a.view
	a.view = View{Zoom: saved.Zoom * 3, TX: -3000, TY: -3000} // other tiles
	a.canvas.Repaint()
	tt.Frame()
	tt.Advance(time.Second)
	mid := a.cache.tilesDrawn
	a.view = saved
	a.canvas.Repaint()
	tt.Frame()
	tt.Advance(time.Second)
	shown := 0
	for _, tl := range a.cache.tiles {
		if tl.seen == a.cache.frame {
			shown++
		}
	}
	if n := a.cache.tilesDrawn - mid; n != 0 {
		t.Errorf("back at the zoom before: %d of %d tiles drawn", n, shown)
	}
	got := tt.Image()
	for _, tl := range a.cache.tiles {
		tl.drawn = nil
	}
	a.cache.invalidateAll()
	a.canvas.Repaint()
	tt.Frame()
	if n, worst := diff(got, tt.Image()); n > 0 {
		t.Errorf("%d pixels differ from drawing everything anew (by up to %d)", n, worst)
	}
}

// TestCacheDiagonal: a stroke across tiles both ways draws again the tiles
// it crosses, not every tile of its bounds; and shows as drawing
// everything anew does.
func TestCacheDiagonal(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 1024, 1024)
	a.canvas.Repaint()
	tt.Frame()
	b := a.canvas.Bounds()
	// Across the tile of the bottom left, the top left and the top right,
	// passing the bottom right one by.
	st := &Stroke{Size: 3, Flow: 1.1, Pts: []Point{{300 - b.X, 700 - b.Y, 0.8}, {700 - b.X, 300 - b.Y, 0.8}}}
	before := a.cache.tilesDrawn
	a.doc.Add(st)
	a.canvas.Repaint()
	tt.Frame()
	if n := a.cache.tilesDrawn - before; n != 3 {
		t.Errorf("%d tiles drawn for a stroke across 3", n)
	}
	got := tt.Image()
	for _, tl := range a.cache.tiles {
		tl.drawn = nil
	}
	a.cache.invalidateAll()
	a.canvas.Repaint()
	tt.Frame()
	if n, worst := diff(got, tt.Image()); n > 0 {
		t.Errorf("%d pixels differ from drawing everything anew (by up to %d)", n, worst)
	}
}

// TestTilesPaintedAgain: a frame MyGo paints again, as its atlas of glyphs
// and masks filled up, keeps the strokes of the tiles it drew.
func TestTilesPaintedAgain(t *testing.T) {
	// frame shows a stroke, in a frame that fills the atlas or not.
	frame := func(fill bool) (*image.RGBA, int) {
		a := newApp()
		on, paints := false, 0
		var over ui.Element
		tt := ui.NewTester(func() {
			a.layout()
			over = ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(1), s.Height(1)).Draw(func(p *ui.Painter, r ui.Rect) {
				paints++
				for i := 0; on && i < 40; i++ {
					// Masks no frame before made, more than the atlas has room for.
					var path ui.Path
					path.MoveTo(0, 0)
					path.LineTo(300, float32(i))
					path.LineTo(float32(i), 300)
					path.Close()
					p.FillPath(&path, ink)
				}
			})
		}, 800, 600)
		a.doc.Add(&Stroke{Size: 6, Flow: 1.1, Pts: []Point{{100, 100, 0.8}, {700, 500, 0.8}}})
		on, paints = fill, 0
		a.canvas.Repaint()
		over.Repaint()
		tt.Frame()
		n := paints
		on = false
		over.Repaint()
		tt.Frame()
		return tt.Image(), n
	}
	want, _ := frame(false)
	got, paints := frame(true)
	if paints < 2 {
		t.Fatalf("the frame was painted %d times: its atlas did not fill up", paints)
	}
	if n, worst := diff(got, want); n > 0 {
		t.Errorf("%d pixels differ from a frame painted once (by up to %d)", n, worst)
	}
}

// TestLiveDraw draws a long stroke a sample a frame: each frame makes
// instances of the segments the sample changed, not of the whole stroke.
func TestLiveDraw(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	tt.Frame()
	a.begin(ui.Point{X: 100, Y: 300}, 0.5)
	worst := 0
	for i := 1; i <= 400; i++ {
		before := a.liveDraw.held.built + a.liveDraw.tail.built
		a.move(ui.Point{X: 100 + float32(i), Y: 300 + 50*float32(math.Sin(float64(i)/20))}, 0.5)
		a.canvas.Repaint()
		tt.Frame()
		worst = max(worst, a.liveDraw.held.built+a.liveDraw.tail.built-before)
	}
	segs := len(a.cur.segs) / 8
	if worst > 50 || segs < 200 {
		t.Errorf("a frame made instances of %d segments, of a stroke of %d", worst, segs)
	}
	a.end(ui.Point{X: 500, Y: 300}, false)
	if a.liveDraw.s != nil {
		tt.Frame()
	}
	if len(a.doc.Strokes) != 1 {
		t.Fatalf("%d strokes", len(a.doc.Strokes))
	}
}
