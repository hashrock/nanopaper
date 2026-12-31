package main

// Screenshots for the website.

import (
	"image/png"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

type sk struct {
	d   *Document
	rng *rand.Rand
}

func (k *sk) add(b Brush, size float32, pts []Point) {
	st := &Stroke{Brush: b, Size: size, Color: [3]float32{0.13, 0.13, 0.15}, Flow: 1.1, Pts: pts}
	if b == BrushInk {
		st.Color, st.Flow = [3]float32{0.05, 0.05, 0.08}, 8
	}
	st.build()
	k.d.Strokes = append(k.d.Strokes, st)
}

// line from a to b, a hand's wobble and pressure rising and falling.
func (k *sk) line(b Brush, size float32, x0, y0, x1, y1 float32, pr float32) {
	n := int(math.Hypot(float64(x1-x0), float64(y1-y0))/3) + 2
	j := float32(0.6)
	if b == BrushInk {
		j, n = 0.05, n/4+2
	}
	var pts []Point
	for i := 0; i <= n; i++ {
		t := float32(i) / float32(n)
		w := float32(math.Sin(float64(t) * math.Pi))
		pts = append(pts, Point{x0 + (x1-x0)*t + (k.rng.Float32()-0.5)*j, y0 + (y1-y0)*t + (k.rng.Float32()-0.5)*j, pr * (0.4 + 0.6*w)})
	}
	k.add(b, size, pts)
}

func (k *sk) ellipse(b Brush, size float32, cx, cy, rx, ry float32, pr float32) {
	var pts []Point
	a0 := k.rng.Float64() * 6
	for i := 0; i <= 72; i++ {
		a := a0 + float64(i)/68*2*math.Pi
		pts = append(pts, Point{cx + rx*float32(math.Cos(a)) + (k.rng.Float32()-0.5)*0.8, cy + ry*float32(math.Sin(a)) + (k.rng.Float32()-0.5)*0.8, pr})
	}
	k.add(b, size, pts)
}

func (k *sk) hatch(x0, y0, x1, y1 float32, gap float32, pr float32) {
	for x := x0; x < x1+(y1-y0); x += gap {
		ax, ay := x, y0
		bx, by := x-(y1-y0), y1
		if ax > x1 {
			ay += ax - x1
			ax = x1
		}
		if bx < x0 {
			by -= x0 - bx
			bx = x0
		}
		if ay < by {
			k.line(BrushPencil, 1.4, ax, ay, bx, by, pr)
		}
	}
}

// person: a head, a body and arms, in pencil, at (x, y) the head's middle.
func (k *sk) person(x, y, s float32) {
	k.ellipse(BrushPencil, 2, x, y, 14*s, 16*s, 0.6)
	k.line(BrushPencil, 2, x, y+16*s, x+2*s, y+70*s, 0.6)
	k.line(BrushPencil, 2, x+1*s, y+30*s, x-22*s, y+52*s, 0.5)
	k.line(BrushPencil, 2, x+1*s, y+30*s, x+26*s, y+44*s, 0.5)
	k.line(BrushPencil, 2, x+2*s, y+70*s, x-12*s, y+110*s, 0.5)
	k.line(BrushPencil, 2, x+2*s, y+70*s, x+16*s, y+110*s, 0.5)
	k.line(BrushPencil, 1.6, x-6*s, y-2*s, x-4*s, y+2*s, 0.7)
	k.line(BrushPencil, 1.6, x+5*s, y-2*s, x+7*s, y+2*s, 0.7)
}

// page: an A4 storyboard page with panels at (px, py), w wide.
func (k *sk) page(px, py, w float32, v int) {
	h := w * float32(math.Sqrt2)
	m := w * 0.08
	ix0, iy0, ix1, iy1 := px+m, py+m, px+w-m, py+h-m
	rows := []float32{0, 0.3, 0.62, 1}
	g := float32(6)
	for r := 0; r < 3; r++ {
		y0 := iy0 + (iy1-iy0)*rows[r] + g/2
		y1 := iy0 + (iy1-iy0)*rows[r+1] - g/2
		split := []float32{0.55, 0.4, 0.62}[(r+v)%3]
		cells := [][2]float32{{ix0, ix1}}
		if (r+v)%2 == 0 {
			sx := ix0 + (ix1-ix0)*split
			cells = [][2]float32{{sx + g/2, ix1}, {ix0, sx - g/2}}
		}
		for ci, c := range cells {
			x0, x1 := c[0], c[1]
			k.line(BrushInk, 2.2, x0, y0, x1, y0, 0.8)
			k.line(BrushInk, 2.2, x1, y0, x1, y1, 0.8)
			k.line(BrushInk, 2.2, x1, y1, x0, y1, 0.8)
			k.line(BrushInk, 2.2, x0, y1, x0, y0, 0.8)
			cx, cy := (x0+x1)/2, (y0+y1)/2
			switch (r*2 + ci + v) % 4 {
			case 0:
				k.person(cx-20, cy-30, 0.8)
				k.ellipse(BrushPencil, 1.6, x1-36, y0+30, 26, 18, 0.5)
				k.line(BrushPencil, 1.4, x1-44, y0+26, x1-26, y0+26, 0.5)
				k.line(BrushPencil, 1.4, x1-44, y0+34, x1-30, y0+34, 0.5)
			case 1:
				k.line(BrushPencil, 1.8, x0+8, cy+20, x1-8, cy+14, 0.6)
				k.hatch(x0+4, cy+24, x1-4, y1-4, 7, 0.4)
				k.ellipse(BrushPencil, 2, x0+(x1-x0)*0.7, y0+28, 14, 14, 0.5)
			case 2:
				k.person(cx-30, cy-26, 0.7)
				k.person(cx+30, cy-20, 0.7)
				k.ellipse(BrushPencil, 1.6, cx, y0+24, 30, 14, 0.5)
			case 3:
				k.ellipse(BrushPencil, 2.4, cx, cy, 34, 40, 0.7)
				k.line(BrushPencil, 1.8, cx-12, cy-6, cx-6, cy-6, 0.8)
				k.line(BrushPencil, 1.8, cx+8, cy-6, cx+14, cy-6, 0.8)
				k.line(BrushPencil, 1.8, cx-6, cy+16, cx+8, cy+18, 0.6)
				k.hatch(x0+4, y0+4, cx-40, y1-4, 6, 0.35)
			}
		}
	}
}

func storyboard() *Document {
	k := &sk{d: &Document{}, rng: rand.New(rand.NewSource(3))}
	w := float32(300)
	gap := w * 0.06
	for i := 0; i < 3; i++ {
		x := float32(700) - float32(i)*(w+gap)
		k.page(x, 120, w, i)
		k.d.Boards = append(k.d.Boards, Board{x, 120, w, w * float32(math.Sqrt2)})
	}
	return k.d
}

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
