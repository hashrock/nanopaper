package main

import (
	"math/rand"
	"testing"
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
