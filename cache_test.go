package main

import (
	"image"
	"testing"
	"time"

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
	tt.Drag(ui.Point{X: 50, Y: 50}, ui.Point{X: 350, Y: 250})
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
