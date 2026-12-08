package main

import (
	"math"
	"testing"
)

// TestPencilSmooth draws a pencil line with the paper's grain and one
// without, at a zoom where the grain shows: along the line's middle the
// first varies with the grain, the second hardly at all, about as dark.
func TestPencilSmooth(t *testing.T) {
	spread := func(b Brush) (mean, sd float64) {
		st := &Stroke{Brush: b, Size: 6, Color: [3]float32{0, 0, 0}, Flow: 1.1, Pts: []Point{{0, 0, 0.5}, {80, 0, 0.5}}}
		st.build()
		j := jobForTest([]*Stroke{st}, 8)
		img, err := renderArea(j.strokes, j.area, j.ppw)
		if err != nil {
			t.Fatal(err)
		}
		var vs []float64
		y := int((0 - j.area.Y0) * j.ppw)
		for x := 20; x <= 60; x++ {
			vs = append(vs, float64(img.RGBAAt(int((float32(x)-j.area.X0)*j.ppw), y).G))
		}
		for _, v := range vs {
			mean += v
		}
		mean /= float64(len(vs))
		for _, v := range vs {
			sd += (v - mean) * (v - mean)
		}
		return mean, math.Sqrt(sd / float64(len(vs)))
	}
	gm, gsd := spread(BrushPencil)
	sm, ssd := spread(BrushPencilSmooth)
	t.Logf("grain: mean %.0f sd %.1f; smooth: mean %.0f sd %.1f", gm, gsd, sm, ssd)
	if ssd > gsd/3 {
		t.Errorf("the smooth pencil varies by %.1f, the grained one %.1f", ssd, gsd)
	}
	if sm > 230 || math.Abs(sm-gm) > 60 {
		t.Errorf("the smooth pencil's middle is %.0f, the grained one's %.0f", sm, gm)
	}
}

// jobForTest is the export of strokes at ppw pixels a world unit.
func jobForTest(strokes []*Stroke, ppw float32) exportJob {
	area, _ := exportArea(strokes)
	return exportJob{area: area, ppw: ppw, strokes: strokes}
}
