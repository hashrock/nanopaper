package main

import (
	"image"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestGestureSheet: two fingers moving the view, the picture looks as the
// sheet painted without it but for blur, at every turn and zoom, also past
// the picture's edges; it is made once while they stay about where they
// were, never an old one, and is let go as they lift.
func TestGestureSheet(t *testing.T) {
	newDrawing := func(off bool) (*app, *ui.Tester) {
		a := newApp()
		tt := ui.NewTester(a.layout, 600, 450)
		tt.Frame()
		for i := range 26 {
			st := &Stroke{Brush: BrushInk, Size: 7, Flow: 1, Color: [3]float32{0.1, 0.1, 0.1}}
			for k := range 90 {
				st.Pts = append(st.Pts, Point{X: -900 + float32(k)*27, Y: -900 + float32(i)*90 + float32(k%9)*5, Pressure: 0.7})
			}
			a.doc.Add(st)
		}
		a.view = View{TX: 13, TY: -7, Zoom: 1}
		a.angle = 0.2
		a.cache.gesture.off = off
		return a, tt
	}
	a, ta := newDrawing(false)
	b, tb := newDrawing(true)
	frame := func(a *app, tt *ui.Tester) *image.RGBA {
		a.canvas.Repaint()
		tt.Frame()
		return tt.Image()
	}
	frame(a, ta)
	frame(b, tb)
	// compare returns the mean and the worst difference of 4×4 blocks' means,
	// which a pixel's blur moves little and a gap or a double line much.
	compare := func(p, q *image.RGBA) (mean float64, worst float64) {
		const n = 4
		w, h := p.Rect.Dx()/n, p.Rect.Dy()/n
		for y := range h {
			for x := range w {
				d := 0
				for j := range n {
					for i := range n {
						d += int(p.RGBAAt(x*n+i, y*n+j).G) - int(q.RGBAAt(x*n+i, y*n+j).G)
					}
				}
				v := math.Abs(float64(d)) / (n * n)
				mean += v
				worst = max(worst, v)
			}
		}
		return mean / float64(w*h), worst
	}
	for _, s := range []struct {
		name           string
		zoom, turn, dx float32
		draws          int
	}{
		{"start", 1.01, 0.2, 0, 1},
		{"turned", 1.01, 0.9, 0, 1},
		{"upright", 1.01, 0, 0, 1},
		{"in", 1.6, 1.3, 0, 1},
		{"out", 0.75, 0.6, 0, 1},
		{"moved", 1.01, -0.5, 170, 1},
		{"far out", 0.4, 0.7, 0, 2},
		{"back", 1.01, 0.3, 0, 3},
	} {
		var m [2]*image.RGBA
		for i, x := range []*app{a, b} {
			x.two.on = true
			x.placeWorld(300, 250, 300+s.dx, 225, s.zoom, s.turn)
			m[i] = frame(x, []*ui.Tester{ta, tb}[i])
		}
		mean, worst := compare(m[0], m[1])
		t.Logf("%s: mean %.2f worst %.1f", s.name, mean, worst)
		if mean > 1.5 || worst > 45 {
			t.Errorf("%s: %.2f levels off, a block %.1f", s.name, mean, worst)
		}
		if n := a.cache.gesture.draws; n != s.draws {
			t.Errorf("%s: the picture was made %d times, not %d", s.name, n, s.draws)
		}
	}
	// Undone under the fingers: the old picture is not shown, not once.
	for _, x := range []*app{a, b} {
		x.doc.setDeleted(x.doc.Strokes[13], true)
	}
	for i := range 3 {
		if mean, worst := compare(frame(a, ta), frame(b, tb)); mean > 1.5 || worst > 45 {
			t.Errorf("frame %d after a stroke went: %.2f levels off, a block %.1f", i, mean, worst)
		}
	}
	// Lifted: the same pixels as without the picture, which is let go.
	a.two.on, b.two.on = false, false
	if _, worst := compare(frame(a, ta), frame(b, tb)); worst > 1 {
		t.Errorf("after the fingers lift, a block is %.1f levels off", worst)
	}
	if a.cache.gesture.cv != nil {
		t.Error("the picture is kept after the gesture")
	}
}
