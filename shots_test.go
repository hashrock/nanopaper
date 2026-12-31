package main

// Screenshots for the website.

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func shot(t *testing.T, tt *ui.Tester, name string) {
	tt.Frame()
	tt.Frame()
	f, err := os.Create(filepath.Join(os.Getenv("SHOTS"), name))
	if err != nil {
		t.Fatal(err)
	}
	png.Encode(f, tt.Image())
	f.Close()
}

// TestShots draws the screenshots of the website (website/assets), a
// storyboard of three pages, into the folder SHOTS names:
//
//	SHOTS=website/assets go test -run TestShots .
func TestShots(t *testing.T) {
	if os.Getenv("SHOTS") == "" {
		t.Skip("SHOTS is not set")
	}
	// Three pages of a storyboard.
	a := newApp()
	tt := ui.NewTester(a.layout, 1280, 860)
	sb := storyboard()
	for _, st := range sb.Strokes {
		a.doc.Add(st)
	}
	a.doc.SetBoards(sb.Boards)
	a.afterChange()
	a.view = View{TX: 110, TY: 60, Zoom: 1}
	a.showZoom()

	// Pages being edited, the middle one selected.
	a.startBoards()
	a.boardSel.Set(1)
	shot(t, tt, "pages.png")
	a.stopBoards()

}

// TestUIShots draws the app with colors, fills and layers, and with the
// color and the layers' popovers open, into the folder UISHOTS names, to
// look the controls over.
func TestUIShots(t *testing.T) {
	dir := os.Getenv("UISHOTS")
	if dir == "" {
		t.Skip("UISHOTS is not set")
	}
	t.Setenv("SHOTS", dir)
	a := newApp()
	tt := ui.NewTester(a.layout, 1180, 820)
	tt.SetScale(2)
	sb := storyboard()
	a.addLayer() // 1: the drawing, over 0: the colors
	for _, st := range sb.Strokes {
		st.Layer = 1
		a.doc.Add(st)
	}
	// Colors under the pages' panels.
	for i, b := range sb.Boards {
		m := b.W * 0.08
		c := standard[[]int{14, 13, 7}[i]]
		f := square(b.X+m, b.Y+m, b.W-2*m, c, 0)
		f.Flow = 0.55
		f.Pts[2].Y, f.Pts[3].Y = b.Y+b.H*0.38, b.Y+b.H*0.38
		a.doc.Add(f)
	}
	a.doc.Add(&Stroke{Size: 3, Flow: 1.1, Color: strokeColor(colRed, BrushPencil), Layer: 1,
		Pts: []Point{{120, 640, 0.6}, {220, 610, 0.8}, {320, 650, 0.7}, {420, 600, 0.6}}})
	a.addLayer()
	a.layer.Set(1)
	a.afterChange()
	a.color.Set(colRed)
	a.view = View{TX: 60, TY: 40, Zoom: 1}
	a.showZoom()
	shot(t, tt, "ui-main.png")
	a.sizeOpen.Set(true)
	shot(t, tt, "ui-color.png")
	for _, c := range [][3]uint8{{225, 29, 72}, {20, 184, 166}, {250, 204, 21}, {129, 90, 213}, {64, 160, 255}, {255, 150, 190}, {90, 60, 40}, {180, 220, 90}, {20, 60, 90}} {
		a.pickColor(c)
		a.addColor()
	}
	a.mixOpen.Set(true)
	for range 40 {
		tt.Frame()
	}
	shot(t, tt, "ui-mixer.png")
	a.mixOpen.Set(false)
	a.startPicking()
	tt.Frame()
	a.begin(ui.Point{X: 220, Y: 200}, 1)
	shot(t, tt, "ui-pick.png")
	a.end(ui.Point{}, true)
	a.stopPicking()
	a.sizeOpen.Set(false)
	a.layersOpen.Set(true)
	shot(t, tt, "ui-layers.png")
	a.layersOpen.Set(false)
	a.tool.Set(int(ToolFill))
	a.begin(ui.Point{X: 700, Y: 600}, 1)
	for i := 1; i <= 40; i++ {
		th := float64(i) / 40 * 2 * math.Pi
		a.move(ui.Point{X: 760 - 60*float32(math.Cos(th)), Y: 600 + 45*float32(math.Sin(th))}, 1)
	}
	shot(t, tt, "ui-filling.png")
}
