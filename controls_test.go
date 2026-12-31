package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"nanopaper/locales"
	"nanopaper/modules/pencil"
)

// iPadTracker stands for the pencil module on an iPad.
type iPadTracker struct{ pencil.Tracker }

// padApp is the app as on an iPad with a pencil.
func padApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a := newApp()
	a.tracker, a.touchscreen = iPadTracker{}, true
	tt := ui.NewTester(a.layout, 900, 600)
	tt.UsePointer(ui.PointerPen, 0.3)
	tt.Frame()
	return a, tt
}

// pen presses with the pencil at p, moves it to to and lifts it, as an iPad
// tells it: the module first, wherever it is, a batch of samples at a time,
// with those it predicts, and the end twice; then MyGo, what it is on.
func pen(a *app, tt *ui.Tester, p, to ui.Point) {
	penWith(a, tt, p, to, nil)
}

// penWith is pen with what else happens while the pencil is down.
func penWith(a *app, tt *ui.Tester, p, to ui.Point, while func()) {
	at := func(f float32) ui.Point { return ui.Point{X: p.X + (to.X-p.X)*f, Y: p.Y + (to.Y-p.Y)*f} }
	sample := func(ph pencil.Phase, p ui.Point, predicted bool) pencil.Sample {
		return pencil.Sample{X: float64(p.X), Y: float64(p.Y), Pressure: 0.3, Phase: ph, Predicted: predicted}
	}
	a.pencilSamples([]pencil.Sample{sample(pencil.Began, p, false), sample(pencil.Moved, at(0.1), true)})
	tt.UsePointer(ui.PointerPen, 0.3)
	tt.Press(p, 0)
	tt.Frame()
	if while != nil {
		while()
	}
	for _, f := range []float32{0.25, 0.75} {
		a.pencilSamples([]pencil.Sample{sample(pencil.Moved, at(f), false), sample(pencil.Moved, at(f+0.25), false), sample(pencil.Moved, at(f+0.5), true)})
		tt.UsePointer(ui.PointerPen, 0.3)
		tt.MoveTo(at(f + 0.25))
		tt.Frame()
	}
	a.pencilSamples([]pencil.Sample{sample(pencil.Ended, to, false), sample(pencil.Ended, to, false)})
	tt.UsePointer(ui.PointerPen, 0)
	tt.Release(to)
	tt.Frame()
}

// penOn taps the control named name with the pencil.
func penOn(t *testing.T, a *app, tt *ui.Tester, name string) {
	t.Helper()
	r, ok := tt.Find(name)
	if !ok {
		t.Fatalf("no %q", name)
	}
	p := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	pen(a, tt, p, p)
}

// TestPencilOnBoardBar: the pencil presses the bar's buttons while the
// pages are edited, with a page under the bar, which it leaves as it is.
func TestPencilOnBoardBar(t *testing.T) {
	a, tt := padApp(t)
	under := Board{0, 300, 900, 400}
	a.doc.SetBoards([]Board{{300, 100, 100, 141}, under})
	a.afterChange()
	a.startBoards()
	a.frameRatio.Set(2)
	tt.Frame()

	penOn(t, a, tt, locales.AddPage())
	if len(a.doc.Boards) != 3 || a.doc.Boards[1] != under || a.boardSel.Peek() != 2 {
		t.Fatalf("add: pages %v, selected %d", a.doc.Boards, a.boardSel.Peek())
	}
	penOn(t, a, tt, locales.Duplicate())
	if len(a.doc.Boards) != 4 || a.boardSel.Peek() != 3 {
		t.Fatalf("duplicate: %d pages, selected %d", len(a.doc.Boards), a.boardSel.Peek())
	}
	penOn(t, a, tt, locales.DeleteKey())
	if len(a.doc.Boards) != 3 {
		t.Fatalf("delete: %d pages", len(a.doc.Boards))
	}

	// Between the buttons, and dragged off the bar: nothing.
	a.boardSel.Set(0)
	tt.Frame()
	want := append([]Board(nil), a.doc.Boards...)
	r, _ := tt.Find(locales.Done())
	pen(a, tt, ui.Point{X: r.X + r.W + 4, Y: r.Y + 3}, ui.Point{X: 450, Y: 350})
	for i, b := range a.doc.Boards {
		if b != want[i] {
			t.Errorf("a drag from the bar moves page %d to %v", i+1, b)
		}
	}
	if len(a.doc.Boards) != len(want) || a.boardSel.Peek() != 0 {
		t.Errorf("a drag from the bar: %d pages, selected %d", len(a.doc.Boards), a.boardSel.Peek())
	}

	penOn(t, a, tt, locales.Done())
	if a.boardMode.Peek() || len(a.doc.Strokes) != 0 {
		t.Errorf("done: still editing %v, %d strokes", a.boardMode.Peek(), len(a.doc.Strokes))
	}
}

// TestPencilOnControls: the pencil on the tools, their popovers and the
// dialogs draws nothing under them, and off them, from the canvas over them
// and where a popover was, it draws.
func TestPencilOnControls(t *testing.T) {
	a, tt := padApp(t)
	strokes := func(what string, want int) {
		t.Helper()
		if n := len(a.doc.Strokes); n != want {
			t.Fatalf("%s: %d strokes, want %d", what, n, want)
		}
	}
	penOn(t, a, tt, locales.ToolPen())
	if Tool(a.tool.Peek()) != ToolInk {
		t.Error("the pencil does not choose the pen")
	}
	strokes("a tool", 0)

	penOn(t, a, tt, locales.Size())
	tt.Frame()
	if !a.sizeOpen.Peek() {
		t.Fatal("the size's popover is closed")
	}
	r, ok := tt.Find(locales.PencilSmooth())
	if !ok {
		t.Fatal("no pencil's texture in the popover")
	}
	in := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	pen(a, tt, in, in)
	if a.pencilSmooth.Peek() != 1 {
		t.Error("the pencil does not choose the texture")
	}
	strokes("the size's popover", 0)

	// Off the popover it closes and the pencil draws, there and where the
	// popover was.
	pen(a, tt, ui.Point{X: 700, Y: 450}, ui.Point{X: 750, Y: 500})
	if a.sizeOpen.Peek() {
		t.Error("the popover is still open")
	}
	strokes("off the popover", 1)
	for range 60 {
		tt.Frame()
	}
	pen(a, tt, in, ui.Point{X: in.X + 40, Y: in.Y})
	strokes("where the popover was", 2)

	// From the canvas over the tools: one stroke.
	r, _ = tt.Find(locales.ToolPen())
	pen(a, tt, ui.Point{X: 300, Y: 300}, ui.Point{X: r.X + 5, Y: r.Y + 5})
	strokes("over the tools", 3)

	for _, open := range []*ui.Signal[bool]{a.settingsOpen, a.galleryOpen, a.renameOpen, a.deleteOpen} {
		open.Set(true)
		tt.Frame()
		pen(a, tt, ui.Point{X: 450, Y: 300}, ui.Point{X: 460, Y: 310})
		strokes("a dialog", 3)
		open.Set(false)
		tt.Frame()
	}

	for _, name := range []string{locales.Pages(), locales.Layers()} {
		n := len(a.floats)
		penOn(t, a, tt, name)
		tt.Frame()
		if len(a.floats) <= n-1 || !a.floats[len(a.floats)-1].Valid() {
			t.Fatalf("%s: no popover", name)
		}
		b := a.floats[len(a.floats)-1].Bounds()
		p := ui.Point{X: b.X + b.W - 3, Y: b.Y + b.H - 3}
		pen(a, tt, p, p)
		strokes(name, 3)
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
	}
}

// controlStates are the app's states whose controls TestControls presses, in
// each with nothing open and with each of the popovers and dialogs there are.
var controlStates = []struct {
	name string
	set  func(a *app)
}{
	{"drawing", func(a *app) {
		a.tool.Set(int(ToolSelect))
	}},
	{"no pages", func(a *app) {
		a.doc.SetBoards(nil)
		a.afterChange()
		a.startBoards()
	}},
	{"pages", func(a *app) { a.startBoards() }},
	{"a page selected, the tools at the right", func(a *app) {
		a.toolSide.Set(1)
		a.startBoards()
		a.boardSel.Set(1)
	}},
}

// controlApp is an app as on an iPad, with something for each control to do:
// drawings, strokes, layers and pages, something to undo and to redo, a view
// zoomed and turned. A page lies under the bar.
func controlApp(t *testing.T, state int) (*app, *ui.Tester) {
	t.Helper()
	dir := t.TempDir()
	a := newApp()
	a.tracker, a.touchscreen = iPadTracker{}, true
	a.pencilSeen = true
	a.pencilOnly.Set(1)
	a.picturesHeld = true
	tt := ui.NewTester(a.layout, 900, 700)
	a.dataDir, a.lib = dir, library{dir: dir}
	if err := a.lib.migrate(); err != nil {
		t.Fatal(err)
	}
	a.loadDrawing(a.startDrawing(""))
	t.Cleanup(func() {
		if a.saver != nil {
			a.saver.Close()
		}
	})
	for i := range 3 {
		a.addLayer()
		a.doc.Add(&Stroke{Size: 3, Flow: 1.1, Layer: i, Pts: []Point{{0, float32(i) * 20, 0.5}, {90, 40, 0.5}}})
	}
	a.layer.Set(a.doc.layerList()[1].ID)
	a.doc.SetBoards([]Board{{-300, 100, 900, 500}, {-300, -200, 150, 150 * 1.41421}, {-120, -200, 150, 150 * 1.41421}})
	a.afterChange()
	a.doc.Add(&Stroke{Size: 3, Flow: 1.1, Pts: []Point{{5, 5, 0.5}, {9, 40, 0.5}}})
	a.undo()
	a.placeWorld(0, 0, 450, 300, 0.9, 0.2)
	a.turnTo = 0.2
	a.showZoom()
	tt.Frame()
	controlStates[state].set(a)
	tt.Frame()
	if state == 0 {
		a.selectAll()
	}
	tt.Frame()
	return a, tt
}

// openOverlay opens the overlay i of a, -1 for none, and lets it settle.
func openOverlay(a *app, tt *ui.Tester, i int) {
	if i < 0 {
		return
	}
	a.overlays[i].open.Set(true)
	for range 40 {
		tt.Frame()
	}
}

// pressable reports whether el is a control: all that takes the keyboard but
// the canvas, whatever its role, and all of a role that is pressed.
func pressable(a *app, el ui.AccessInfo) bool {
	switch el.Role {
	case ui.RoleButton, ui.RoleToggleButton, ui.RoleMenuButton, ui.RolePopUpButton, ui.RoleLink, ui.RoleSwitch, ui.RoleCheckBox,
		ui.RoleRadio, ui.RoleTab, ui.RoleSlider, ui.RoleTextField, ui.RoleComboBox, ui.RoleMenuItem, ui.RoleDisclosure:
	default:
		if !el.Focusable || el.Bounds == a.canvas.Bounds() {
			return false
		}
	}
	return !el.Disabled && el.Bounds.W > 0 && el.Bounds.H > 0
}

func controlsOf(a *app, tt *ui.Tester) []ui.AccessInfo {
	return slices.DeleteFunc(tt.AccessAll(), func(el ui.AccessInfo) bool { return !pressable(a, el) })
}

// told is all the app shows and holds, to tell what a press did.
func told(a *app, tt *ui.Tester) string {
	var b strings.Builder
	fmt.Fprintln(&b, canvasTold(a), "tool", a.tool.Peek(), "size", a.size.Peek(), "color", a.color.Peek(), len(a.palette.Peek()), "picking", a.pickOn.Peek(), "layer", a.layer.Peek(), a.doc.layerList(),
		"undo", len(a.doc.undo), len(a.doc.redo), "mode", a.boardMode.Peek(), "exporting", a.exporting.Peek() != "", "menu", tt.Menu())
	for _, el := range tt.AccessAll() {
		if el.Role != ui.RoleTooltip {
			fmt.Fprintln(&b, el.Role, el.Name, el.Value, el.Checked, el.Selected, el.Expanded, el.Disabled, el.Focused && el.Role == ui.RoleTextField)
		}
	}
	// Not the time the gallery shows, which goes on between two presses.
	return clock.ReplaceAllString(b.String(), "")
}

var clock = regexp.MustCompile(`\b\d{4}/\d{2}/\d{2} \d{2}:\d{2}\b`)

// canvasTold is what a press on the canvas could change.
func canvasTold(a *app) string {
	n := 0
	for _, st := range a.doc.Strokes {
		if !st.deleted {
			n++
		}
	}
	return fmt.Sprintf("strokes %d of %d, pages %v selected %d, view %v at %v, selected %v",
		n, len(a.doc.Strokes), a.doc.Boards, a.boardSel.Peek(), a.view, a.angle, a.sel.idx)
}

// pressers press from p to to.
var pressers = []struct {
	name  string
	press func(a *app, tt *ui.Tester, p, to ui.Point)
}{
	{"mouse", func(a *app, tt *ui.Tester, p, to ui.Point) {
		a.tracker = nil // on a Mac
		drag(tt, p, to)
	}},
	{"finger", func(a *app, tt *ui.Tester, p, to ui.Point) {
		a.fingers([]pencil.Finger{{ID: 1, X: float64(p.X), Y: float64(p.Y)}})
		tt.FingerDown(p)
		if to != p {
			tt.FingerMove(ui.Point{X: (p.X + to.X) / 2, Y: (p.Y + to.Y) / 2})
			tt.FingerMove(to)
		}
		a.fingers(nil)
		tt.FingerUp(to)
	}},
	{"pencil", pen},
}

// TestControls presses each control there is, in each state and with each
// popover and dialog open, with the mouse, a finger and the pencil. Each does
// something, the same for all three, and nothing to the canvas under it, nor
// as it is dragged off onto the canvas. And wherever MyGo has something over
// the canvas, the canvas knows (canvasTakes). It finds them by itself: a new
// button, or a new popover, needs nothing here.
func TestControls(t *testing.T) {
	if testing.Short() {
		t.Skip("20 seconds")
	}
	pressed := 0
	for state, st := range controlStates {
		a, _ := controlApp(t, state)
		overlays := len(a.overlays)
		if overlays < 7 {
			t.Fatalf("%d popovers and dialogs", overlays)
		}
		for over := -1; over < overlays; over++ {
			if over >= 0 && state != 0 && (state != 3 || a.overlays[over].modal) {
				continue // the same as in another
			}
			// Where MyGo shows the canvas's cursor, it has nothing over it.
			a, tt := controlApp(t, state)
			a.tool.Set(int(ToolPencil))
			openOverlay(a, tt, over)
			where := fmt.Sprintf("%s, overlay %d", st.name, over)
			for y := float32(2); y < 700; y += 7 {
				for x := float32(2); x < 900; x += 7 {
					tt.MoveTo(ui.Point{X: x, Y: y})
					if tt.Cursor() != s.CursorCrosshair && a.canvasTakes(x, y) {
						t.Fatalf("%s: (%v, %v) is on a control, and the canvas takes it: make it with a.panel, a.popover or a.dialog", where, x, y)
					}
				}
			}

			a, tt = controlApp(t, state)
			openOverlay(a, tt, over)
			before := told(a, tt)
			for i, el := range controlsOf(a, tt) {
				p := ui.Point{X: el.Bounds.X + el.Bounds.W/2, Y: el.Bounds.Y + el.Bounds.H/2}
				what := fmt.Sprintf("%s: %q (%v, at %v)", where, el.Name, el.Role, p)
				if a.canvasTakes(p.X, p.Y) {
					t.Errorf("%s: the canvas takes what goes down on it", what)
				}
				var did [3]string
				for k, by := range pressers {
					a, tt := controlApp(t, state)
					openOverlay(a, tt, over)
					if now := controlsOf(a, tt); i >= len(now) || now[i].Name != el.Name {
						t.Fatalf("%s: not there another time", what)
					}
					by.press(a, tt, p, p)
					did[k] = told(a, tt)
					pressed++

					a, tt = controlApp(t, state)
					openOverlay(a, tt, over)
					was := canvasTold(a)
					by.press(a, tt, p, ui.Point{X: 450, Y: 420})
					if now := canvasTold(a); now != was && el.Role != ui.RoleSlider {
						t.Errorf("%s: dragged off it, the %s goes to the canvas:\n%s\nfrom\n%s", what, by.name, now, was)
					}
				}
				if did[0] == before && !el.Checked && !el.Selected && !el.Focused {
					t.Errorf("%s: the mouse does nothing", what)
				}
				for k := 1; k < 3; k++ {
					if did[k] != did[0] {
						t.Errorf("%s: the %s does\n%s\nthe mouse\n%s", what, pressers[k].name, diffLines(did[k], did[0]), diffLines(did[0], did[k]))
					}
				}
			}
		}
	}
	t.Logf("%d presses", pressed)
}

// diffLines are the lines of a not in b.
func diffLines(a, b string) string {
	in := strings.Split(b, "\n")
	return strings.Join(slices.DeleteFunc(strings.Split(a, "\n"), func(l string) bool { return slices.Contains(in, l) }), "\n")
}

// TestControlsMade: what shows over the canvas is made by controls.go, which
// has the canvas leave it what goes down on it, and TestControls open it.
func TestControlsMade(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	direct := regexp.MustCompile(`ui\.(Popover\w*|Dialog\w*|AlertDialog\w*|Overlay\w*|Sheet\w*|Drawer\w*)\(|\b(panelLook|popoverLook)\b[^=]*$`)
	for _, f := range files {
		if f == "controls.go" || strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, l := range strings.Split(string(b), "\n") {
			if direct.MatchString(l) {
				t.Errorf("%s:%d: %s\n\tmake it with a.panel, a.popover, a.dialog or a.alert (controls.go)", f, i+1, strings.TrimSpace(l))
			}
		}
	}
}

// TestPanelTakesPress: a mouse or a finger between a panel's buttons does
// nothing to the canvas under it.
func TestPanelTakesPress(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 900, 600)
	tt.Frame()
	r, _ := tt.Find(locales.ToolPen())
	from, to := ui.Point{X: r.X - 2, Y: r.Y + 5}, ui.Point{X: r.X + 120, Y: r.Y + 60}
	drag(tt, from, to)
	v := a.view
	a.pencilOnly.Set(1)
	tt.FingerDown(from)
	tt.FingerMove(to)
	tt.FingerUp(to)
	tt.Frame()
	if len(a.doc.Strokes) != 0 || a.view != v {
		t.Errorf("%d strokes, the view %v from %v", len(a.doc.Strokes), a.view, v)
	}
}
