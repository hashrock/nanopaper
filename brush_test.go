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
		img, err := renderArea(j.strokes, j.area, j.ppw, PaperSketch)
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

// TestPencilFaint: the pencils as they draw now go down to next to nothing
// at the lightest touch, darken all the way with the pressure, and from half
// of it on are as dark as those before them.
func TestPencilFaint(t *testing.T) {
	// dark is how dark the line's middle is on white, from 0 to 1.
	dark := func(b Brush, pr float32) float64 {
		st := &Stroke{Brush: b, Size: 6, Color: [3]float32{0, 0, 0}, Flow: 1.1, Pts: []Point{{0, 0, pr}, {80, 0, pr}}}
		st.build()
		j := jobForTest([]*Stroke{st}, 2)
		img, err := renderArea(j.strokes, j.area, j.ppw, PaperSketch)
		if err != nil {
			t.Fatal(err)
		}
		y, sum, n := int((0-j.area.Y0)*j.ppw), 0.0, 0
		for x := int((20 - j.area.X0) * j.ppw); x < int((60-j.area.X0)*j.ppw); x++ {
			sum += 1 - float64(img.RGBAAt(x, y).G)/255
			n++
		}
		return sum / float64(n)
	}
	for _, k := range [][2]Brush{{BrushPencil, BrushPencilFaint}, {BrushPencilSmooth, BrushPencilSmoothFaint}} {
		last := -1.0
		for _, pr := range []float32{0, 0.05, 0.08, 0.1, 0.2, 0.3, 0.4, 0.5, 0.75, 1} {
			was, now := dark(k[0], pr), dark(k[1], pr)
			t.Logf("brush %d at %.2f: %.2f, was %.2f", k[1], pr, now, was)
			if now < last-0.005 {
				t.Errorf("brush %d is lighter at %v than below it", k[1], pr)
			}
			if pr == 0 && now > 0.08 {
				t.Errorf("brush %d is %.2f dark at its lightest", k[1], now)
			}
			if pr >= 0.5 && math.Abs(now-was) > 0.01 {
				t.Errorf("brush %d at %v is %.2f dark, was %.2f", k[1], pr, now, was)
			}
			last = now
		}
	}
}
