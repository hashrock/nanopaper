package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSheet: a frame like the one before shows the sheet's picture, made
// once, which looks as the sheet painted anew; and never an old one.
func TestSheet(t *testing.T) {
	for _, angle := range []float32{0, 0.4} {
		a := newApp()
		tt := ui.NewTester(a.layout, 500, 400)
		tt.Frame()
		for i := range 8 {
			st := &Stroke{Brush: BrushInk, Size: 5, Flow: 1, Color: [3]float32{0.1, 0.1, 0.1}}
			for k := range 30 {
				st.Pts = append(st.Pts, Point{X: 40 + float32(k)*14, Y: 40 + float32(i)*40 + float32(k%7)*4, Pressure: 0.7})
			}
			a.doc.Add(st)
		}
		frame := func() []uint8 {
			a.canvas.Repaint()
			tt.Frame()
			return tt.Image().Pix
		}
		worst := func(p, q []uint8) (w int) {
			for i := range p {
				w = max(w, max(int(p[i])-int(q[i]), int(q[i])-int(p[i])))
			}
			return w
		}
		a.angle = angle
		a.view = View{TX: 13, TY: -7, Zoom: 1.3}
		direct := frame()
		if n := a.cache.sheet.draws; n != 0 {
			t.Fatalf("angle %v: a picture made on the first frame of a view", angle)
		}
		shown := frame()
		frame()
		if n := a.cache.sheet.draws; n != 1 {
			t.Errorf("angle %v: the picture was made %d times, not once", angle, n)
		}
		if w := worst(direct, shown); w > 3 {
			t.Errorf("angle %v: the picture is %d levels off the sheet painted anew", angle, w)
		}
		// Erased, moved: shown at once, and the same once a picture.
		a.doc.setDeleted(a.doc.Strokes[3], true)
		erased := frame()
		if worst(erased, shown) < 50 {
			t.Errorf("angle %v: a stroke erased still shows", angle)
		}
		if w := worst(erased, frame()); w > 3 {
			t.Errorf("angle %v: after erasing, the picture is %d levels off", angle, w)
		}
		a.view.TX += 60
		moved := frame()
		if worst(moved, erased) < 50 {
			t.Errorf("angle %v: the view moved, the picture did not", angle)
		}
		if w := worst(moved, frame()); w > 3 {
			t.Errorf("angle %v: after moving, the picture is %d levels off", angle, w)
		}
	}
}

// TestCanvasToEdges: the canvas goes under what the system draws at the
// screen's edges, and draws there; the controls stay clear of it.
func TestCanvasToEdges(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	tt.SetInsets(24, 0, 20, 0)
	tt.Frame()
	if b := a.canvas.Bounds(); b != (ui.Rect{W: 800, H: 600}) {
		t.Fatalf("the canvas is %v, not the whole window", b)
	}
	a.tool.Set(int(ToolInk))
	a.size.Set(6)
	drag(tt, ui.Point{X: 300, Y: 592}, ui.Point{X: 400, Y: 592}, ui.Point{X: 500, Y: 592})
	if len(a.doc.Strokes) != 1 {
		t.Fatalf("drawing at the bottom edge made %d strokes", len(a.doc.Strokes))
	}
	for range 3 {
		a.canvas.Repaint()
		tt.Frame()
		img := tt.Image()
		sc := float32(img.Bounds().Dx()) / 800
		if v := img.RGBAAt(int(400*sc), int(592*sc)).G; v > 90 {
			t.Errorf("the stroke at the bottom edge does not show: %d", v)
		}
	}
}
