package main

import (
	"math"
	"math/rand"
	"testing"

	"github.com/egoist/mygo/ui"
)

// BenchmarkBuildInstances measures the CPU side of drawing 10,000 strokes
// (about 200,000 segments) for one view.
func BenchmarkBuildInstances(b *testing.B) {
	d := &Document{}
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 10000; i++ {
		x, y := rng.Float32()*4000, rng.Float32()*4000
		st := &Stroke{Size: 2, Flow: 1}
		for j := 0; j < 40; j++ {
			x += rng.Float32()*6 - 2
			y += rng.Float32()*6 - 3
			st.Pts = append(st.Pts, Point{x, y, rng.Float32()})
		}
		d.Add(st)
	}
	segs := 0
	for _, s := range d.Strokes {
		segs += len(s.segs) / 8
	}
	b.ReportMetric(float64(segs), "segments")
	t := target{zoom: 0.5, unitPx: 2, clip: Rect{0, 0, 4000, 4000}}
	var bt batch
	b.ResetTimer()
	for b.Loop() {
		bt.reset()
		for _, s := range d.Strokes {
			bt.addStroke(s, t)
		}
	}
}

// BenchmarkErasePart measures a sample of the eraser taking parts of a line
// of 4,000 samples it goes along, in a drawing of 10,000 strokes.
func BenchmarkErasePart(b *testing.B) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	tt.Frame()
	a.doc = sketchDoc(10000)
	st := &Stroke{Brush: BrushInk, Size: 3, Flow: 8}
	for i := range 4000 {
		f := float64(i) / 4000
		st.Pts = append(st.Pts, Point{400 + float32(350*f*math.Cos(f*60)), 300 + float32(250*f*math.Sin(f*60)), 0.5})
	}
	a.doc.Add(st)
	a.tool.Set(int(ToolEraser))
	a.eraseParts.Set(1)
	for i := 0; b.Loop(); i++ {
		if i%200 == 0 {
			a.end(ui.Point{}, true)
			a.begin(ui.Point{X: 20, Y: 300}, 1)
		}
		a.move(ui.Point{X: 20 + float32(i%200)*3.8, Y: 300}, 1)
	}
}
