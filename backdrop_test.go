package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"nanopaper/locales"

	"github.com/egoist/mygo/ui"
)

// TestExportBackdrop writes a page on each paper with each backdrop: the
// paper's pattern, its color alone, or nothing behind the stroke.
func TestExportBackdrop(t *testing.T) {
	for _, paper := range []Paper{PaperSketch, PaperFlyer} {
		for back := range Backdrop(backdropCount) {
			a := newApp()
			a.doc.Paper = paper
			a.doc.Add(&Stroke{Brush: BrushInk, Size: 12, Flow: 8, Pts: []Point{{20, 20, 0.8}, {180, 20, 0.8}}})
			a.exportSize.Set(0)
			a.exportBack.Set(int(back))
			j := a.boardJob(Board{0, 0, 400, 400}, "page-001")
			path := filepath.Join(t.TempDir(), "p.png")
			if err := writeJob(j, path); err != nil {
				t.Fatal(err)
			}
			f, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(f)
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
			// Below the stroke there is only what is behind it.
			colors := map[[4]uint32]bool{}
			clear := true
			for y := 200; y < 1024; y++ {
				for x := range 1024 {
					r, g, b, al := img.At(x, y).RGBA()
					colors[[4]uint32{r, g, b, al}] = true
					clear = clear && al == 0
				}
			}
			if patterned := len(colors) > 1; patterned != (back == BackPaper) || clear != (back == BackClear) {
				t.Errorf("paper %d, backdrop %d: %d colors, clear %v", paper, back, len(colors), clear)
			}
			if r, _, _, al := img.At(256, 51).RGBA(); al < 0xf000 || r > 0x4000 {
				t.Errorf("paper %d, backdrop %d: the stroke is %x, alpha %x", paper, back, r, al)
			}
		}
	}
}

// TestExportBackdropKept picks a backdrop in the settings, which keep it
// and hand it to every export.
func TestExportBackdropKept(t *testing.T) {
	dir := t.TempDir()
	a := newApp()
	a.dataDir = dir
	tt := ui.NewTester(a.layout, 900, 700)
	a.settingsOpen.Set(true)
	tt.Frame()
	tt.Click(locales.BackClear())
	tt.Frame()
	if st := loadSettings(dir); st.ExportBack != BackClear {
		t.Fatalf("backdrop %d is saved", st.ExportBack)
	}
	b := newApp()
	b.applySettings(loadSettings(dir))
	if j := b.jobFor(Rect{0, 0, 10, 10}, 1, "x"); j.back != BackClear {
		t.Errorf("an export has backdrop %d", j.back)
	}
	b.applySettings(settings{ExportBack: 9})
	if b.exportBack.Peek() != int(BackClear) {
		t.Error("a backdrop unknown is taken")
	}
}
