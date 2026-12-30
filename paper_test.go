package main

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"nanopaper/locales"
)

// TestPaperKept picks a paper in the settings: the tiles draw anew, and the
// drawing keeps it, apart from the others, as does a copy.
func TestPaperKept(t *testing.T) {
	a := newApp()
	a.thumbsNow = true
	a.dataDir = t.TempDir()
	a.lib = library{dir: a.dataDir}
	first, err := a.lib.create("one")
	if err != nil {
		t.Fatal(err)
	}
	a.loadDrawing(first)
	a.doc.Add(&Stroke{Brush: BrushPencilFaint, Size: 4, Flow: 1.1, Pts: []Point{{100, 100, 0.5}, {300, 200, 0.5}}})
	tt := ui.NewTester(a.layout, 900, 700)
	tt.SetLocale("ja")
	defer tt.SetLocale("")
	tt.Frame()
	drawn := a.cache.tilesDrawn
	a.settingsOpen.Set(true)
	tt.Frame()
	tt.Click(locales.In("ja").PaperFlyer())
	tt.Frame()
	if a.doc.Paper != PaperFlyer {
		t.Fatalf("the paper is %d", a.doc.Paper)
	}
	a.settingsOpen.Set(false)
	tt.Frame()
	if a.cache.tilesDrawn == drawn {
		t.Error("the strokes are as on the paper before")
	}

	a.newDrawing()
	tt.Frame()
	if a.doc.Paper != PaperSketch || a.paper.Peek() != 0 {
		t.Error("a new drawing is not on drawing paper")
	}
	a.renameDrawing(first, "uno")
	cp, err := a.lib.duplicate(first)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{first, cp} {
		a.openDrawing(id)
		tt.Frame()
		if a.doc.Paper != PaperFlyer || a.paper.Peek() != 1 {
			t.Errorf("%s lost its paper", id)
		}
	}
	a.saver.Close()
}

// TestPaperTooth draws a pencil line on each paper: slick, it varies less.
func TestPaperTooth(t *testing.T) {
	sd := func(k Paper) float64 {
		st := &Stroke{Brush: BrushPencilFaint, Size: 6, Flow: 1.1, Pts: []Point{{0, 0, 0.5}, {80, 0, 0.5}}}
		st.build()
		img, err := renderArea([]*Stroke{st}, Rect{0, -8, 80, 8}, 8, k)
		if err != nil {
			t.Fatal(err)
		}
		var sum, sq float64
		for x := 160; x < 480; x++ {
			v := float64(img.RGBAAt(x, 64).G)
			sum += v / 320
			sq += v * v / 320
		}
		return math.Sqrt(sq - sum*sum)
	}
	if rough, slick := sd(PaperSketch), sd(PaperFlyer); slick < 1 || slick > rough/2 {
		t.Errorf("a line varies by %.1f on drawing paper, %.1f on a flyer", rough, slick)
	}
}

// TestPaperFlyer draws the flyer's print at several zooms: faint, but there.
// With $HASHPAPER_QUALITY, a folder, it leaves the pictures there.
func TestPaperFlyer(t *testing.T) {
	for name, zoom := range map[string]float32{"far": 0.1, "whole": 0.5, "near": 2} {
		tt := ui.NewTester(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
				PaperFlyer.fill(p, r, -20*zoom, -20*zoom, zoom)
				tg := target{zoom: zoom, unitPx: 1, clip: Rect{0, 0, r.W, r.H}, paper: PaperFlyer}
				st := &Stroke{Brush: BrushPencilFaint, Size: 3, Flow: 1.1, Pts: []Point{{60, 60, 0.3}, {200, 220, 0.8}, {380, 120, 0.5}}}
				st.build()
				var b batch
				b.addStroke(st, tg)
				b.flush(p, tg)
			})
		}, 480, 640)
		img := tt.Image()
		lo, hi := 255, 0
		for y := 500; y < 640; y++ {
			for x := range 480 {
				g := int(img.RGBAAt(x, y).G)
				lo, hi = min(lo, g), max(hi, g)
			}
		}
		if lo < 215 || (name != "far" && hi-lo < 5) {
			t.Errorf("%s: the paper is from %d to %d", name, lo, hi)
		}
		if dir := os.Getenv("HASHPAPER_QUALITY"); dir != "" {
			f, err := os.Create(filepath.Join(dir, "flyer-"+name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, img)
			f.Close()
		}
	}
}
