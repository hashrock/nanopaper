package main

import (
	"image/png"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestQuality draws a sheet of test strokes at several zooms and writes
// them to $HASHPAPER_QUALITY (a folder) to look at.
func TestQuality(t *testing.T) {
	dir := os.Getenv("HASHPAPER_QUALITY")
	if dir == "" {
		t.Skip("HASHPAPER_QUALITY not set")
	}
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	tt.SetScale(2)
	add := func(brush Brush, size float32, pts []Point) {
		st := &Stroke{Brush: brush, Size: size, Color: [3]float32{0.13, 0.13, 0.15}, Flow: 1.1, Pts: pts}
		if brush == BrushInk {
			st.Color, st.Flow = [3]float32{0.05, 0.05, 0.08}, 8
		}
		st.build()
		a.doc.Add(st)
	}
	line := func(x0, y0, x1, y1 float32, n int, p func(f float32) float32, jitter float32, rng *rand.Rand) []Point {
		var out []Point
		for i := 0; i <= n; i++ {
			f := float32(i) / float32(n)
			j := float32(0)
			if jitter > 0 {
				j = (rng.Float32() - 0.5) * jitter
			}
			out = append(out, Point{x0 + (x1-x0)*f, y0 + (y1-y0)*f + j, p(f)})
		}
		return out
	}
	rng := rand.New(rand.NewSource(3))
	ramp := func(f float32) float32 { return 0.05 + 0.95*f }
	arch := func(f float32) float32 { return float32(math.Sin(float64(f) * math.Pi)) }
	flat := func(v float32) func(float32) float32 { return func(float32) float32 { return v } }

	// Row 1: pencil pressure ramps at sizes 1, 3, 8.
	for i, sz := range []float32{1, 3, 8} {
		add(BrushPencil, sz, line(30, 40+float32(i)*30, 380, 40+float32(i)*30, 120, ramp, 0, nil))
	}
	// Ink pressure arches at sizes 1, 3, 8.
	for i, sz := range []float32{1, 3, 8} {
		add(BrushInk, sz, line(420, 40+float32(i)*30, 770, 40+float32(i)*30, 120, arch, 0, nil))
	}
	// Hatching: 25 light strokes, then cross-hatching over half.
	for i := 0; i < 25; i++ {
		x := 30 + float32(i)*6
		add(BrushPencil, 2, line(x, 150, x+60, 290, 60, flat(0.3), 0, nil))
	}
	for i := 0; i < 12; i++ {
		y := 200 + float32(i)*7
		add(BrushPencil, 2, line(80, y, 220, y-30, 60, flat(0.5), 0, nil))
	}
	// Sparse, fast samples on a zigzag (corners), and a circle sampled
	// coarsely.
	var zz []Point
	for i := 0; i < 9; i++ {
		y := float32(160)
		if i%2 == 1 {
			y = 280
		}
		zz = append(zz, Point{280 + float32(i)*25, y, 0.6})
	}
	add(BrushPencil, 3, zz)
	var circ []Point
	for i := 0; i <= 12; i++ {
		a := float64(i) / 12 * 2 * math.Pi
		circ = append(circ, Point{620 + 70*float32(math.Cos(a)), 220 + 70*float32(math.Sin(a)), 0.7})
	}
	add(BrushInk, 2, circ)
	// Slow, dense, jittery input (a hand drawing slowly at 240 Hz): drawn
	// through the input's filter, as the pen would.
	hand := func(tool Tool, size float64, pts []Point) {
		a.tool.Set(int(tool))
		a.size.Set(size)
		for i, p := range pts {
			a.sampleT = 100 + float64(i)/240
			pt := ui.Point{X: p.X, Y: p.Y}
			switch i {
			case 0:
				a.begin(pt, p.Pressure)
			case len(pts) - 1:
				a.end(pt, false)
			default:
				a.move(pt, p.Pressure)
			}
		}
		a.sampleT = 0
	}
	hand(ToolPencil, 3, line(30, 340, 380, 340, 700, flat(0.6), 0.6, rng))
	hand(ToolInk, 2, line(30, 370, 380, 370, 700, flat(0.6), 0.6, rng))
	// The same ink, unfiltered, to compare.
	add(BrushInk, 2, line(30, 390, 380, 390, 700, flat(0.6), 0.6, rng))
	// Taps (dots) of each brush and pressure.
	for i := 0; i < 6; i++ {
		p := 0.1 + float32(i)*0.18
		add(BrushPencil, 4, []Point{{430 + float32(i)*25, 340, p}})
		add(BrushInk, 4, []Point{{430 + float32(i)*25, 375, p}})
	}
	// Very thin and very light lines.
	for i := 0; i < 5; i++ {
		add(BrushPencil, 0.5, line(30, 420+float32(i)*12, 380, 440+float32(i)*12, 200, flat(0.05+float32(i)*0.2), 0, nil))
		add(BrushInk, 0.5, line(420, 420+float32(i)*12, 770, 440+float32(i)*12, 200, flat(0.05+float32(i)*0.2), 0, nil))
	}

	shot := func(name string, zoom, cx, cy float32) {
		a.view = View{Zoom: 1}
		a.zoomAt(cx, cy, zoom)
		a.canvas.Repaint()
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, tt.Image())
		f.Close()
	}
	shot("100", 1, 400, 300)
	shot("400-ramps", 4, 60, 70)
	shot("400-hatch", 4, 150, 220)
	shot("400-zigzag", 3, 330, 220)
	shot("400-jitter", 4, 200, 355)
	shot("400-dots", 4, 490, 357)
	shot("1600-pencil", 16, 300, 100)
	shot("25", 0.25, 400, 300)
}
