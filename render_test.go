package main

import (
	"image/png"
	"math"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestRender draws strokes as a pen would and writes the frame to
// $HASHPAPER_PNG when set, to look at.
func TestRender(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 640, 400)
	tt.SetScale(2)
	pen := func(y float32, p0, p1 float32) {
		tt.UsePointer(ui.PointerPen, p0)
		tt.PressButton(ui.Point{X: 80, Y: y}, 0, 1)
		for i := 1; i <= 40; i++ {
			f := float32(i) / 40
			tt.UsePointer(ui.PointerPen, p0+(p1-p0)*f)
			tt.MoveTo(ui.Point{X: 80 + 520*f, Y: y + 25*float32(math.Sin(float64(f)*6))})
		}
		tt.ReleaseButton(ui.Point{X: 600, Y: y}, 0)
	}
	a.size.Set(6)
	pen(110, 0.05, 1)
	pen(130, 1, 0.05)
	a.size.Set(3)
	for k := 0; k < 3; k++ {
		pen(200+float32(k)*4, 0.4, 0.4)
	}
	a.tool.Set(int(ToolInk))
	pen(300, 0.1, 1)
	if n := len(a.doc.Strokes); n != 6 {
		t.Fatalf("%d strokes", n)
	}
	// Erase the ink stroke.
	a.tool.Set(int(ToolEraser))
	tt.Drag(ui.Point{X: 320, Y: 260}, ui.Point{X: 320, Y: 340})
	if !a.doc.Strokes[5].deleted || a.doc.Strokes[0].deleted {
		t.Errorf("eraser: %v %v", a.doc.Strokes[5].deleted, a.doc.Strokes[0].deleted)
	}
	if out := os.Getenv("HASHPAPER_PNG"); out != "" {
		a.undo() // bring the ink back to look at
		tt.Frame()
		if os.Getenv("HASHPAPER_ZOOM") != "" {
			a.zoomAt(320, 120, 4)
			tt.Frame()
		}
		f, _ := os.Create(out)
		png.Encode(f, tt.Image())
		f.Close()
	}
}
