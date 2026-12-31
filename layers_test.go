package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// square is a fill of the color c, the square of side w at (x, y).
func square(x, y, w float32, c [3]uint8, layer int) *Stroke {
	return &Stroke{Brush: BrushFill, Color: strokeColor(c, BrushFill), Flow: 1, Layer: layer,
		Pts: []Point{{x, y, 1}, {x + w, y, 1}, {x + w, y + w, 1}, {x, y + w, 1}}}
}

var colRed, colBlue = standard[4], standard[9]

// pixel returns the color at (x, y) of the canvas, in DIPs.
func pixel(a *app, tt *ui.Tester, x, y float32) [3]uint8 {
	img := tt.Image()
	sc := float32(img.Bounds().Dx()) / 800
	b := a.canvas.Bounds()
	c := img.RGBAAt(int((x+b.X)*sc), int((y+b.Y)*sc))
	return [3]uint8{c.R, c.G, c.B}
}

func isColor(c [3]uint8, p [3]uint8) bool {
	for k := range 3 {
		if d := int(c[k]) - int(p[k]); d > 6 || d < -6 {
			return false
		}
	}
	return true
}

// TestLayersDraw: the layers draw bottom to top, whatever order their
// strokes were drawn in; moved, they draw in their new order; hidden,
// not at all.
func TestLayersDraw(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	tt.Frame()
	a.addLayer() // layer 1, over 0
	a.doc.Add(square(100, 100, 200, colRed, 1))
	a.doc.Add(square(200, 200, 200, colBlue, 0)) // drawn after, below
	a.afterChange()
	tt.Frame()
	if c := pixel(a, tt, 250, 250); !isColor(c, colRed) {
		t.Fatalf("where the squares overlap the canvas is %v, not the top layer's red", c)
	}
	if c := pixel(a, tt, 350, 350); !isColor(c, colBlue) {
		t.Fatalf("the bottom layer's square is %v, not blue", c)
	}
	a.moveLayer(-1) // 1 goes under 0
	tt.Frame()
	if c := pixel(a, tt, 250, 250); !isColor(c, colBlue) {
		t.Errorf("the layers swapped, the overlap is %v, not blue", c)
	}
	a.toggleLayer(0)
	tt.Frame()
	if c := pixel(a, tt, 350, 350); isColor(c, colBlue) {
		t.Error("a hidden layer's square shows")
	}
	if c := pixel(a, tt, 250, 250); !isColor(c, colRed) {
		t.Errorf("with the layer over it hidden, the red square is %v", c)
	}
	// Undo shows the layer again, and puts the order back.
	a.undo()
	a.undo()
	tt.Frame()
	if c := pixel(a, tt, 250, 250); !isColor(c, colRed) {
		t.Errorf("after undoing, the overlap is %v, not red", c)
	}
}

// TestLayersEdit: the pen draws on the layer chosen, and the eraser and
// the lasso take only its strokes; a layer deleted takes its strokes, and
// undo brings both back.
func TestLayersEdit(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	tt.Frame()
	tt.Drag(ui.Point{X: 100, Y: 300}, ui.Point{X: 700, Y: 300}) // on layer 0
	a.addLayer()
	tt.Drag(ui.Point{X: 100, Y: 320}, ui.Point{X: 700, Y: 320}) // on layer 1
	if n := len(a.doc.Strokes); n != 2 || a.doc.Strokes[0].Layer != 0 || a.doc.Strokes[1].Layer != 1 {
		t.Fatalf("strokes on layers %v", layersOf(a.doc))
	}
	a.tool.Set(int(ToolEraser))
	tt.Drag(ui.Point{X: 400, Y: 250}, ui.Point{X: 400, Y: 370})
	if a.doc.Strokes[0].deleted || !a.doc.Strokes[1].deleted {
		t.Errorf("the eraser on layer 1: erased %v, %v", a.doc.Strokes[0].deleted, a.doc.Strokes[1].deleted)
	}
	a.undo()
	a.layer.Set(0)
	if got := a.lassoPick([]ui.Point{{X: 50, Y: 250}, {X: 750, Y: 250}, {X: 750, Y: 380}, {X: 50, Y: 380}}); len(got) != 1 || got[0] != 0 {
		t.Errorf("the lasso on layer 0 picked %v", got)
	}

	a.layer.Set(1)
	a.deleteLayer()
	if len(a.doc.layerList()) != 1 || !a.doc.Strokes[1].deleted || a.layer.Peek() != 0 {
		t.Fatalf("after deleting layer 1: layers %v, its stroke erased %v, drawing on %d",
			a.doc.layerList(), a.doc.Strokes[1].deleted, a.layer.Peek())
	}
	a.undo()
	if len(a.doc.layerList()) != 2 || a.doc.Strokes[1].deleted {
		t.Errorf("undoing the delete: layers %v, its stroke erased %v", a.doc.layerList(), a.doc.Strokes[1].deleted)
	}
}

func layersOf(d *Document) []int {
	var out []int
	for _, s := range d.Strokes {
		out = append(out, s.Layer)
	}
	return out
}

// TestLayersSave: the layers, each stroke's layer and the fills are saved
// and loaded back, and compacting keeps them.
func TestLayersSave(t *testing.T) {
	dir := t.TempDir()
	a := newApp()
	a.saver = &saver{dir: dir}
	a.addLayer()
	a.addLayer()
	a.doc.Add(square(0, 0, 50, colRed, 2))
	a.doc.Add(&Stroke{Size: 2, Flow: 1.1, Layer: 1, Pts: []Point{{0, 0, 0.5}, {30, 40, 0.5}}})
	a.toggleLayer(1)
	a.moveLayer(-1)
	a.save()
	a.saver.flush()
	want := a.doc.layerList()

	check := func(what string, d *Document) {
		t.Helper()
		if got := d.layerList(); len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
			t.Fatalf("%s: layers %v, want %v", what, got, want)
		}
		if len(d.Strokes) != 2 || d.Strokes[0].Brush != BrushFill || d.Strokes[0].Layer != 2 || d.Strokes[1].Layer != 1 {
			t.Fatalf("%s: strokes %v on layers %v", what, len(d.Strokes), layersOf(d))
		}
		if d.Strokes[0].Color != strokeColor(colRed, BrushFill) {
			t.Errorf("%s: the fill's color %v", what, d.Strokes[0].Color)
		}
	}
	d, _, compact := load(dir)
	check("loaded", d)
	if !compact {
		t.Error("a log setting the layers more than once is not compacted")
	}
	sv := &saver{dir: dir}
	sv.Compact(d.Strokes, d.Boards, d.Layers)
	sv.flush()
	d, _, _ = load(dir)
	check("compacted", d)
}

// TestFill: the lasso fill fills the shape drawn in the color chosen, on
// the layer chosen; the eraser touching it inside erases it.
func TestFill(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	tt.Frame()
	a.color.Set(colBlue)
	a.tool.Set(int(ToolFill))
	pts := []ui.Point{{X: 200, Y: 150}, {X: 600, Y: 150}, {X: 600, Y: 450}, {X: 200, Y: 450}, {X: 200, Y: 160}}
	a.begin(pts[0], 1)
	for _, p := range pts[1:] {
		for k := 1; k <= 20; k++ { // the pen moves in steps
			q := a.fillLast
			a.move(ui.Point{X: q.X + (p.X-q.X)*float32(k)/20, Y: q.Y + (p.Y-q.Y)*float32(k)/20}, 1)
		}
	}
	a.end(pts[len(pts)-1], false)
	if len(a.doc.Strokes) != 1 || a.doc.Strokes[0].Brush != BrushFill {
		t.Fatalf("%d strokes after a fill", len(a.doc.Strokes))
	}
	tt.Frame()
	if c := pixel(a, tt, 400, 300); !isColor(c, colBlue) {
		t.Errorf("inside the shape the canvas is %v, not blue", c)
	}
	if c := pixel(a, tt, 650, 300); isColor(c, colBlue) {
		t.Error("outside the shape the canvas is blue")
	}
	// A tiny shape fills nothing.
	a.begin(ui.Point{X: 50, Y: 50}, 1)
	a.move(ui.Point{X: 52, Y: 50}, 1)
	a.move(ui.Point{X: 52, Y: 52}, 1)
	a.end(ui.Point{X: 52, Y: 52}, false)
	if len(a.doc.Strokes) != 1 {
		t.Error("a shape of a few DIPs filled")
	}
	a.tool.Set(int(ToolEraser))
	tt.Drag(ui.Point{X: 400, Y: 300}, ui.Point{X: 410, Y: 300})
	if !a.doc.Strokes[0].deleted {
		t.Error("the eraser inside the fill did not erase it")
	}
}

// TestColor: the pen draws in the color chosen; choosing one with strokes
// selected colors them, undoably.
func TestColor(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 600)
	tt.Frame()
	a.color.Set(colRed)
	tt.Drag(ui.Point{X: 100, Y: 300}, ui.Point{X: 700, Y: 300})
	if c := a.doc.Strokes[0].Color; c != strokeColor(colRed, BrushPencil) {
		t.Fatalf("the stroke's color %v", c)
	}
	a.selectAll()
	a.pickColor(colBlue)
	if !a.doc.Strokes[0].deleted || a.doc.Strokes[1].Color != strokeColor(colBlue, BrushPencil) {
		t.Fatal("picking a color did not color the selection")
	}
	a.undo()
	if a.doc.Strokes[0].deleted || !a.doc.Strokes[1].deleted {
		t.Error("undo did not put the color back")
	}
}
