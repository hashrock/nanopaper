package main

import (
	"testing"

	"nanopaper/locales"

	"github.com/egoist/mygo/ui"
)

func colorApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 760)
	a.dataDir = t.TempDir()
	tt.Frame()
	return a, tt
}

func openColors(a *app, tt *ui.Tester) {
	a.sizeOpen.Set(true)
	for range 40 {
		tt.Frame()
	}
}

func click(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if err := tt.Click(name); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
}

func TestHSV(t *testing.T) {
	for r := 0; r < 256; r += 5 {
		for g := 0; g < 256; g += 5 {
			for b := 0; b < 256; b += 5 {
				c := [3]uint8{uint8(r), uint8(g), uint8(b)}
				if got := hsvOf(c).rgb(); got != c {
					t.Fatalf("%v comes back %v", c, got)
				}
				if got, ok := parseCode(codeOf(c)); !ok || got != c {
					t.Fatalf("%v is written %s", c, codeOf(c))
				}
			}
		}
	}
	for _, bad := range []string{"", "#", "#fff", "#12345g", "#1234567", "+12345"} {
		if c, ok := parseCode(bad); ok {
			t.Errorf("%q reads as %v", bad, c)
		}
	}
}

// TestMixer: a color made by its square, its hue and its code is drawn with,
// colors the selection in one change a drag, and is there the next time.
func TestMixer(t *testing.T) {
	a, tt := colorApp(t)
	a.doc.Add(square(500, 100, 50, colRed, 0))
	a.afterChange()
	a.tool.Set(int(ToolSelect))
	tt.Frame()
	a.selectAll()
	openColors(a, tt)
	click(t, tt, locales.MixColor())
	for range 40 {
		tt.Frame()
	}
	hue, ok := tt.Find(locales.ColorHue())
	sq, ok2 := tt.Find(locales.ColorShade())
	if !ok || !ok2 {
		t.Fatal("no mixer")
	}
	undo := len(a.doc.undo)
	tt.Drag(ui.Point{X: hue.X + 5, Y: hue.Y + 14}, ui.Point{X: hue.X + hue.W/3, Y: hue.Y + 14}) // green
	tt.Drag(ui.Point{X: sq.X + 9, Y: sq.Y + 90}, ui.Point{X: sq.X + sq.W + 40, Y: sq.Y - 40})   // off its corner: full
	tt.Frame()
	if c := a.color.Peek(); c[1] != 255 || c[0] > 4 || c[2] > 4 {
		t.Fatalf("made %v; want green", c)
	}
	if n := len(a.doc.undo) - undo; n != 2 {
		t.Errorf("two drags are %d changes", n)
	}
	if c := a.doc.Strokes[a.sel.idx[0]].Color; c != strokeColor(a.color.Peek(), BrushFill) {
		t.Errorf("the selection is %v", c)
	}

	// Gray keeps the hue.
	tt.Drag(ui.Point{X: sq.X + 50, Y: sq.Y + 60}, ui.Point{X: sq.X - 20, Y: sq.Y + 60})
	tt.Drag(ui.Point{X: sq.X + 50, Y: sq.Y + 60}, ui.Point{X: sq.X + sq.W + 20, Y: sq.Y - 20})
	if c := a.color.Peek(); c[1] != 255 || c[0] > 4 {
		t.Errorf("through gray the green is %v", c)
	}

	click(t, tt, locales.ColorCode())
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("e11d48")
	tt.Frame()
	want := [3]uint8{0xe1, 0x1d, 0x48}
	if a.color.Peek() != want || Tool(a.tool.Peek()) != ToolSelect || a.pickOn.Peek() {
		t.Fatalf("typed, the color is %v, the tool %v", a.color.Peek(), a.tool.Peek())
	}
	b := newApp()
	b.applySettings(loadSettings(a.dataDir))
	if b.color.Peek() != want || b.colorFor(BrushInk) != strokeColor(want, BrushInk) {
		t.Errorf("the next time it is %v", b.color.Peek())
	}
}

// TestPalette: a color made is added to the palette once, chosen again from
// there, and taken out, as a standard one is; it is kept with the settings,
// emptied too.
func TestPalette(t *testing.T) {
	a, tt := colorApp(t)
	openColors(a, tt)
	tt.Click(locales.AddColor())
	n := len(standard)
	if len(a.palette.Peek()) != n {
		t.Fatal("the black is added again")
	}
	c1, c2 := [3]uint8{10, 200, 30}, [3]uint8{200, 10, 90}
	for _, c := range [][3]uint8{c1, c2} {
		a.pickColor(c)
		tt.Frame()
		click(t, tt, locales.AddColor())
		tt.Click(locales.AddColor()) // there already
		tt.Frame()
	}
	if got := loadSettings(a.dataDir).Palette; len(got) != n+2 || got[n] != c1 || got[n+1] != c2 {
		t.Fatalf("kept %v", got)
	}
	click(t, tt, locales.ColorN(5))
	if a.color.Peek() != colRed {
		t.Fatalf("chose %v", a.color.Peek())
	}
	click(t, tt, locales.RemoveColor())
	click(t, tt, locales.ColorN(n)) // c1, one place on
	if got := loadSettings(a.dataDir).Palette; len(got) != n+1 || got[4] != standard[5] || a.color.Peek() != c1 {
		t.Fatalf("the red taken out: %v, drawing with %v", got, a.color.Peek())
	}
	if standard[4] != colRed {
		t.Fatal("the standard palette changed")
	}
	for i := range paletteMost {
		a.pickColor([3]uint8{uint8(i), 1, 2})
		a.addColor()
	}
	next := func() [][3]uint8 {
		b := newApp()
		b.applySettings(loadSettings(a.dataDir))
		return b.palette.Peek()
	}
	if len(a.palette.Peek()) != paletteMost || len(next()) != paletteMost {
		t.Errorf("full it has %d, and %d the next time", len(a.palette.Peek()), len(next()))
	}
	for len(a.palette.Peek()) > 0 {
		a.pickColor(a.palette.Peek()[0])
		a.removeColor()
	}
	tt.Frame()
	if len(next()) != 0 {
		t.Errorf("emptied, it has %d the next time", len(next()))
	}
	if n := tt.Untracked(); len(n) != 0 {
		t.Errorf("read once: %v", n)
	}
}

// TestColorBefore: settings of a version with only the standard colors.
func TestColorBefore(t *testing.T) {
	a := newApp()
	a.applySettings(settings{Color: 9})
	if a.color.Peek() != colBlue || len(a.palette.Peek()) != len(standard) {
		t.Errorf("drawing with %v of %v", a.color.Peek(), len(a.palette.Peek()))
	}
}

// TestEyedropper: it takes the color the topmost stroke shown was drawn with,
// of any layer, for one press, draws nothing, and leaves the tool.
func TestEyedropper(t *testing.T) {
	a, tt := colorApp(t)
	mine := [3]uint8{12, 180, 160}
	low := square(200, 200, 200, colRed, 0)
	top := square(300, 200, 200, colBlue, 1)
	top.Color, top.Fade = strokeColor(mine, BrushFill), 0.6
	line := &Stroke{Brush: BrushPencilFaint, Size: 2, Flow: 1.1, Color: strokeColor(standard[0], BrushPencilFaint), Pts: []Point{{200, 600, 0.3}, {500, 600, 0.3}}}
	a.addLayer()
	a.doc.Add(low)
	a.doc.Add(top)
	a.doc.Add(line)
	a.layer.Set(0)
	a.tool.Set(int(ToolInk))
	a.afterChange()
	n := len(a.doc.Strokes)
	pickAt := func(x, y float32) {
		t.Helper()
		tt.Key(0, ui.KeyI)
		tt.Frame()
		if !a.pickOn.Peek() {
			t.Fatal("I does not take the eyedropper")
		}
		tt.Drag(ui.Point{X: x - 60, Y: y - 40}, ui.Point{X: x, Y: y})
		tt.Frame()
		if a.pickOn.Peek() || Tool(a.tool.Peek()) != ToolInk || len(a.doc.Strokes) != n {
			t.Fatalf("after a press: on %v, the tool %d, %d strokes", a.pickOn.Peek(), a.tool.Peek(), len(a.doc.Strokes))
		}
	}
	pickAt(350, 300)
	if a.color.Peek() != mine {
		t.Errorf("over both it takes %v", a.color.Peek())
	}
	pickAt(250, 300)
	if a.color.Peek() != colRed {
		t.Errorf("the red is %v", a.color.Peek())
	}
	pickAt(700, 700) // nothing
	if a.color.Peek() != colRed {
		t.Errorf("the paper is %v", a.color.Peek())
	}
	pickAt(350, 607) // by the thin line
	if a.color.Peek() != standard[0] {
		t.Errorf("the line is %v", a.color.Peek())
	}
	a.toggleLayer(1)
	pickAt(350, 300)
	if a.color.Peek() != colRed {
		t.Errorf("with the layer over it hidden it takes %v", a.color.Peek())
	}

	// Put away by Escape and by a tool.
	for _, k := range []ui.Key{ui.KeyEscape, ui.KeyP} {
		a.startPicking()
		tt.Frame()
		tt.Key(0, k)
		tt.Frame()
		if a.pickOn.Peek() {
			t.Errorf("still on after %v", k)
		}
	}
}

// TestEyedropperTouch: a finger takes a color where it otherwise pans, with
// pages edited too; a second finger moves the view and it waits; and the
// selection takes the color.
func TestEyedropperTouch(t *testing.T) {
	a, tt := padApp(t)
	a.pencilOnly.Set(1)
	a.doc.Add(square(300, 200, 200, colRed, 0))
	a.doc.Add(square(600, 200, 100, colBlue, 0))
	a.doc.SetBoards([]Board{{250, 150, 300, 300}})
	a.afterChange()
	a.tool.Set(int(ToolSelect))
	tt.Frame()
	a.setSelection([]int{1})
	v := a.view
	finger := func(x, y float32) {
		pressers[1].press(a, tt, ui.Point{X: x, Y: y}, ui.Point{X: x + 40, Y: y})
		tt.Frame()
	}

	a.startPicking()
	tt.Frame()
	a.begin(ui.Point{X: 350, Y: 300}, 0.5)
	a.end(ui.Point{}, true)
	if !a.pickOn.Peek() || a.color.Peek() != standard[0] {
		t.Fatal("canceled, it does not wait")
	}
	finger(350, 300)
	if a.color.Peek() != colRed || a.view != v || a.pickOn.Peek() {
		t.Fatalf("the finger takes %v, the view %v", a.color.Peek(), a.view)
	}
	if !a.sel.any() || a.doc.Strokes[a.sel.idx[0]].Color != strokeColor(colRed, BrushFill) {
		t.Error("the selection does not take the color")
	}
	a.clearSelection()

	a.startBoards()
	a.color.Set(standard[0])
	a.startPicking()
	tt.Frame()
	was := a.doc.Boards[0]
	finger(350, 300)
	if a.color.Peek() != colRed || a.doc.Boards[0] != was || !a.boardMode.Peek() {
		t.Errorf("over a page edited: %v, the page %v", a.color.Peek(), a.doc.Boards[0])
	}
	a.stopBoards()

	a.color.Set(standard[0])
	a.startPicking()
	tt.Frame()
	n := len(a.doc.Strokes)
	pen(a, tt, ui.Point{X: 340, Y: 300}, ui.Point{X: 350, Y: 310})
	if a.color.Peek() != colRed || len(a.doc.Strokes) != n {
		t.Errorf("the pencil takes %v, %d strokes", a.color.Peek(), len(a.doc.Strokes))
	}
}

// TestMixerTouch: a finger and the pencil drag up the square, which makes the
// color brighter and neither scrolls the popover nor draws, in a window too
// low for all of it.
func TestMixerTouch(t *testing.T) {
	for _, by := range pressers[1:] {
		a := newApp()
		a.tracker, a.touchscreen = iPadTracker{}, true
		tt := ui.NewTester(a.layout, 700, 430)
		a.pickColor([3]uint8{60, 20, 20})
		a.mixOpen.Set(true)
		openColors(a, tt)
		sq, ok := tt.Find(locales.ColorShade())
		if !ok {
			t.Fatal("no mixer")
		}
		x := sq.X + sq.W - 1
		by.press(a, tt, ui.Point{X: x, Y: sq.Y + 90}, ui.Point{X: x, Y: sq.Y + 1})
		tt.Frame()
		if v := hsvOf(a.color.Peek()); v.V < 0.98 || v.S < 0.98 {
			t.Errorf("%s: made %v", by.name, a.color.Peek())
		}
		if now, _ := tt.Find(locales.ColorShade()); now != sq || len(a.doc.Strokes) != 0 {
			t.Errorf("%s: the square went from %v to %v, %d strokes", by.name, sq, now, len(a.doc.Strokes))
		}
	}
}
