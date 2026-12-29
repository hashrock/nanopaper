package main

import (
	"fmt"
	"image"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"nanopaper/locales"
	"nanopaper/modules/pencil"
)

// nextApp edits n square pages of 100, each at the left of the one before,
// the first at (600, 200).
func nextApp(t *testing.T, n int) (*app, *ui.Tester) {
	t.Helper()
	a := newApp()
	tt := ui.NewTester(a.layout, 900, 600)
	a.frameRatio.Set(2)
	var b []Board
	for i := range n {
		b = append(b, Board{600 - float32(i)*106, 200, 100, 100})
	}
	if n > 0 {
		a.doc.SetBoards(b)
		a.afterChange()
	}
	a.startBoards()
	tt.Frame()
	return a, tt
}

// tapAt taps the middle of b, as the canvas shows it.
func tapAt(a *app, tt *ui.Tester, b Board) {
	x0, y0, x1, y1 := a.boardScreen(b)
	drag(tt, a.turn((x0+x1)/2, (y0+y1)/2))
}

// TestNextBoardTap adds pages by taps on the next one's preview: each lands
// where the preview was, as the bar's button puts it, and the preview goes
// on to the next place; undo takes them back.
func TestNextBoardTap(t *testing.T) {
	for flow := range pageFlowCount {
		a, tt := nextApp(t, 1)
		a.pageFlow.Set(flow)
		tt.Frame()
		for n := 2; n <= 3; n++ {
			want, beside := a.nextBoard()
			if !beside {
				t.Fatal("the next page is not beside the last")
			}
			tapAt(a, tt, want)
			tt.Frame()
			if len(a.doc.Boards) != n || a.doc.Boards[n-1] != want || a.boardSel.Peek() != n-1 {
				t.Fatalf("flow %d: pages %v, selected %d, want one added at %v", flow, a.doc.Boards, a.boardSel.Peek(), want)
			}
			if next, _ := a.nextBoard(); next != a.besideBoard(want) {
				t.Errorf("flow %d: the preview is at %v after %v", flow, next, want)
			}
		}
		added := a.doc.Boards[2]
		a.undo()
		if len(a.doc.Boards) != 2 {
			t.Fatalf("undo leaves %d pages", len(a.doc.Boards))
		}
		if next, _ := a.nextBoard(); next != added {
			t.Errorf("flow %d: the preview is at %v after undo, want %v", flow, next, added)
		}
		// The bar's button adds the same.
		a.boardSel.Set(-1)
		tt.Frame()
		tt.Click(locales.AddPage())
		if a.doc.Boards[2] != added {
			t.Errorf("flow %d: the button adds %v, the tap %v", flow, a.doc.Boards[2], added)
		}
	}
}

// TestNextBoardFirst: without pages, the preview is of the first, as the
// bar's button adds it; a tap anywhere on it adds that, and then the next
// one's is beside it. Undone, it is back.
func TestNextBoardFirst(t *testing.T) {
	for _, angle := range []float32{0, 0.4} {
		a, tt := nextApp(t, 0)
		a.placeWorld(0, 0, 100, 100, 0.8, angle)
		a.canvas.Repaint()
		tt.Frame()
		want, _ := a.nextBoard()
		x0, y0, _, _ := a.boardScreen(want)
		drag(tt, a.turn(x0+20, y0+20))
		if len(a.doc.Boards) != 1 || a.doc.Boards[0] != want || a.boardSel.Peek() != 0 {
			t.Fatalf("angle %v: pages %v, want one at %v", angle, a.doc.Boards, want)
		}
		if next, beside := a.nextBoard(); !beside || next != a.besideBoard(want) {
			t.Errorf("angle %v: the next is at %v", angle, next)
		}
		a.undo()
		tt.Frame()
		if err := tt.Click(locales.AddPage()); err != nil || len(a.doc.Boards) != 1 || a.doc.Boards[0] != want {
			t.Errorf("angle %v: the button adds %v (%v), the tap %v", angle, a.doc.Boards, err, want)
		}
	}
}

// TestNextBoardNot is where the preview is not: out of the mode, where a
// page lies, and for a drag, which makes a page of its own.
func TestNextBoardNot(t *testing.T) {
	a, tt := nextApp(t, 1)
	b, _ := a.nextBoard()
	a.stopBoards()
	if a.onNextBoard(ui.Point{X: b.X + 50, Y: b.Y + 50}) {
		t.Error("the preview is there after the pages are done")
	}

	// The pages' order turned about: the next is over the first of them.
	a, tt = nextApp(t, 2)
	a.movePage(0, 1)
	tapAt(a, tt, a.doc.Boards[0])
	if len(a.doc.Boards) != 2 || a.boardSel.Peek() != 0 {
		t.Errorf("a tap on a page under the preview: %d pages, selected %d", len(a.doc.Boards), a.boardSel.Peek())
	}

	// Dragged out from the preview.
	a, tt = nextApp(t, 1)
	drag(tt, ui.Point{X: 500, Y: 210}, ui.Point{X: 520, Y: 230}, ui.Point{X: 560, Y: 270})
	if len(a.doc.Boards) != 2 || a.doc.Boards[1] != (Board{500, 210, 60, 60}) {
		t.Errorf("a drag from the preview: pages %v", a.doc.Boards)
	}
}

// TestNextBoardMiddle: a page of other proportions than the last goes in
// the middle of the canvas, on a turned view too, and so does its preview,
// also as it paints. There a tap off its plus selects none, as ever.
func TestNextBoardMiddle(t *testing.T) {
	for _, angle := range []float32{0, 0.4} {
		a, tt := nextApp(t, 1)
		a.placeWorld(600, 200, 100, 100, 0.8, angle)
		a.frameRatio.Set(0)
		tt.Frame()
		want, beside := a.nextBoard()
		if beside {
			t.Fatal("beside a page of other proportions")
		}
		c := a.canvas.Bounds()
		if x, y := a.toWorld(c.W/2, c.H/2-10); !near(x/100, (want.X+want.W/2)/100) || !near(y/100, (want.Y+want.H/2)/100) {
			t.Errorf("angle %v: in the middle is (%v, %v), the next page %v", angle, x, y, want)
		}
		a.boardSel.Set(0)
		m := ui.Point{X: c.W / 2, Y: c.H/2 - 10}
		drag(tt, ui.Point{X: m.X + 40, Y: m.Y})
		if len(a.doc.Boards) != 1 || a.boardSel.Peek() != -1 {
			t.Fatalf("angle %v: a tap off the plus: %d pages, selected %d", angle, len(a.doc.Boards), a.boardSel.Peek())
		}
		drag(tt, m)
		if len(a.doc.Boards) != 2 || a.doc.Boards[1] != want {
			t.Errorf("angle %v: a tap on the plus: pages %v, want %v", angle, a.doc.Boards, want)
		}
	}
}

// TestNextBoardFinger: a finger's tap on the preview adds the page; a pan
// from it does not, even back to where it began, nor does a tap of two
// fingers, which undoes.
func TestNextBoardFinger(t *testing.T) {
	a, tt := nextApp(t, 1)
	ev := func(k ui.PointerEventKind, x, y float32) {
		a.pointer(ui.PointerEvent{Kind: k, X: x, Y: y, Pointer: ui.PointerTouch})
	}
	one := []pencil.Finger{{ID: 1, X: 540, Y: 250}}
	a.fingers(one)
	ev(ui.PointerPress, 540, 250)
	ev(ui.PointerMove, 500, 250)
	ev(ui.PointerMove, 540, 250)
	a.fingers(nil)
	ev(ui.PointerRelease, 540, 250)
	if len(a.doc.Boards) != 1 {
		t.Fatal("a pan and back adds a page")
	}

	for _, first := range []bool{true, false} { // which is told first of the fingers up
		a.fingers(one)
		ev(ui.PointerPress, 540, 250)
		a.fingers(append(one, pencil.Finger{ID: 2, X: 480, Y: 250}))
		a.fingers(one)
		if first {
			a.fingers(nil)
		}
		ev(ui.PointerRelease, 540, 250)
		if !first {
			a.fingers(nil)
		}
		if len(a.doc.Boards) != 1 {
			t.Fatal("two fingers tapping add a page")
		}
	}

	want, _ := a.nextBoard()
	a.fingers(one)
	ev(ui.PointerPress, 540, 250)
	ev(ui.PointerMove, 541, 251)
	a.fingers(nil)
	ev(ui.PointerRelease, 541, 251)
	tt.Frame()
	if len(a.doc.Boards) != 2 || a.doc.Boards[1] != want {
		t.Fatalf("a finger's tap: pages %v, want one at %v", a.doc.Boards, want)
	}
}

// TestNextBoardPencil taps the plus with the Apple Pencil, slipping as a tap
// does, with the hand holding it off the screen, or down before it or after,
// lifted or taken by the system: the page is added, whether it is the first,
// beside the last or in the middle, and nothing is drawn.
func TestNextBoardPencil(t *testing.T) {
	palm := func(a *app, tt *ui.Tester, down bool) {
		p := ui.Point{X: 640, Y: 250} // on the first page
		if down {
			a.fingers([]pencil.Finger{{ID: 1, X: float64(p.X), Y: float64(p.Y)}})
			tt.FingerDown(p)
			tt.FingerMove(ui.Point{X: p.X + 5, Y: p.Y + 9})
			return
		}
		a.fingers(nil)
		tt.FingerUp(ui.Point{X: p.X + 5, Y: p.Y + 9})
	}
	for _, hand := range []string{"off", "before", "after", "taken"} {
		for _, slip := range []ui.Point{{}, {X: 3, Y: 3}, {X: -9, Y: 6}} {
			for name, ratio := range map[string]int{"first": 0, "beside": 2, "middle": 0} {
				a, tt := padApp(t)
				a.frameRatio.Set(ratio)
				n := 0
				if name != "first" {
					a.doc.SetBoards([]Board{{600, 200, 100, 100}})
					a.afterChange()
					n = 1
				}
				a.startBoards()
				if name == "middle" {
					// The page out of the way of the plus.
					a.panBy(150, 0)
				}
				tt.Frame()
				first := slices.Clone(a.doc.Boards)
				if hand == "before" {
					palm(a, tt, true)
				}
				// Where the hand left the view, the page it took put back.
				held := a.doc.Boards
				a.doc.Boards = first
				want, _ := a.nextBoard()
				a.doc.Boards = held
				x0, y0, x1, y1 := a.boardScreen(want)
				p := ui.Point{X: (x0 + x1) / 2, Y: (y0 + y1) / 2}
				penWith(a, tt, p, ui.Point{X: p.X + slip.X, Y: p.Y + slip.Y}, func() {
					switch hand {
					case "before":
						palm(a, tt, false)
					case "after":
						palm(a, tt, true)
					case "taken":
						palm(a, tt, true)
						a.fingers(nil)
						tt.FingerCancel()
					}
				})
				if hand == "after" {
					palm(a, tt, false)
				}
				what := fmt.Sprintf("%s, hand %s, slipping %v", name, hand, slip)
				if len(a.doc.Boards) != n+1 {
					t.Errorf("%s: %d pages", what, len(a.doc.Boards))
					continue
				}
				if got := a.doc.Boards[n]; abs32(got.X-want.X) > 0.01 || abs32(got.Y-want.Y) > 0.01 || got.W != want.W {
					t.Errorf("%s: a page at %v, want %v", what, got, want)
				}
				if n > 0 && a.doc.Boards[0] != first[0] {
					t.Errorf("%s: the page there goes to %v", what, a.doc.Boards[0])
				}
				if len(a.doc.Strokes) != 0 {
					t.Errorf("%s: %d strokes", what, len(a.doc.Strokes))
				}
			}
		}
	}

	// A real drag from it makes a page of its own.
	a, tt := padApp(t)
	a.frameRatio.Set(2)
	a.startBoards()
	tt.Frame()
	pen(a, tt, ui.Point{X: 400, Y: 200}, ui.Point{X: 480, Y: 260})
	if len(a.doc.Boards) != 1 || a.doc.Boards[0] != (Board{400, 200, 80, 80}) {
		t.Errorf("a drag: pages %v", a.doc.Boards)
	}
}

// TestPencilWithHand: a stroke goes on whatever the hand holding the pencil
// does, starts where the pencil did, and after it the fingers work.
func TestPencilWithHand(t *testing.T) {
	a, tt := padApp(t)
	hand := ui.Point{X: 600, Y: 400}
	v := a.view
	penWith(a, tt, ui.Point{X: 300, Y: 200}, ui.Point{X: 400, Y: 240}, func() {
		a.fingers([]pencil.Finger{{ID: 1, X: 600, Y: 400}})
		tt.FingerDown(hand)
		tt.FingerMove(ui.Point{X: 630, Y: 440})
		a.fingers(nil)
		tt.FingerCancel()
	})
	if len(a.doc.Strokes) != 1 || a.view != v {
		t.Fatalf("%d strokes, the view %v from %v", len(a.doc.Strokes), a.view, v)
	}
	st := a.doc.Strokes[0]
	if p := st.Pts[0]; p.X != 300 || p.Y != 200 {
		t.Errorf("the stroke starts at (%v, %v)", p.X, p.Y)
	}
	if p := st.Pts[len(st.Pts)-1]; p.X != 400 || p.Y != 240 {
		t.Errorf("the stroke ends at (%v, %v)", p.X, p.Y)
	}
	tt.FingerDown(hand)
	tt.FingerMove(ui.Point{X: 640, Y: 400})
	tt.FingerMove(ui.Point{X: 660, Y: 400})
	tt.FingerUp(ui.Point{X: 660, Y: 400})
	if a.view == v {
		t.Error("a finger pans no more")
	}
}

// TestNextBoardPainted: the preview shows where the next page goes, upright
// and turned, scaled or not, off the pages, and goes with the mode.
func TestNextBoardPainted(t *testing.T) {
	for _, v := range []struct{ zoom, angle float32 }{{1, 0}, {1.7, 0}, {1, 0.3}, {0.6, -1.2}} {
		for _, ratio := range []int{2, 0} {
			a, tt := nextApp(t, 2)
			tt.Frame()
			a.boardSel.Set(-1)
			a.frameRatio.Set(ratio)
			a.placeWorld(550, 250, 450, 300, v.zoom, v.angle)
			a.canvas.Repaint()
			tt.Frame()
			b, _ := a.nextBoard()
			c := a.canvas.Bounds()
			// blue is how much bluer than red the picture is at a world point.
			blue := func(wx, wy float32) int {
				q := a.turn(wx*a.view.Zoom+a.view.TX, wy*a.view.Zoom+a.view.TY)
				px := tt.Image().RGBAAt(int(c.X+q.X), int(c.Y+q.Y))
				return int(px.B) - int(px.R)
			}
			in, out := blue(b.X+b.W*0.06, b.Y+b.H*0.12), blue(b.X+b.W*0.06, b.Y-14/a.view.Zoom)
			if in < out+8 {
				t.Errorf("%v, ratio %d: in the preview %d bluer than red, out of it %d", v, ratio, in, out)
			}
			if d := blue(650, 250) - blue(600+3/a.view.Zoom, 250); ratio == 2 && (d > 2 || d < -2) {
				t.Errorf("%v: the preview shows on a page", v)
			}
			a.stopBoards()
			tt.Frame()
			if now := blue(b.X+b.W*0.06, b.Y+b.H*0.12); now > 0 {
				t.Errorf("%v, ratio %d: the preview shows after the pages are done (%d)", v, ratio, now)
			}
		}
	}
}

// TestDashBox: the preview of a huge page zoomed all the way into takes no
// dashes but those the canvas shows, and the frame ends.
func TestDashBox(t *testing.T) {
	a, tt := nextApp(t, 1)
	a.doc.Boards[0] = Board{4e6, 4e6, 4e6, 4e6}
	a.placeWorld(5e6, 5e6, 450, 300, 64, 0)
	a.canvas.Repaint()
	tt.Frame()
}

// TestAddBoardKeepsView: a page added, by the bar or its preview, leaves the
// view as it is, though part of the page is out of it; one all out of it is
// moved to, at the zoom and the angle there are. The list of pages still
// fits the one chosen to the canvas.
func TestAddBoardKeepsView(t *testing.T) {
	for _, angle := range []float32{0, 0.5} {
		for _, bar := range []bool{true, false} {
			a, tt := nextApp(t, 1)
			// The next page half out at the left.
			a.placeWorld(550, 250, 20, 300, 1.5, angle)
			a.canvas.Repaint()
			tt.Frame()
			v := a.view
			next, _ := a.nextBoard()
			if bar {
				if err := tt.Click(locales.AddPage()); err != nil {
					t.Fatal(err)
				}
			} else {
				x, y := (next.X+next.W-5)*v.Zoom+v.TX, (next.Y+next.H/2)*v.Zoom+v.TY
				drag(tt, a.turn(x, y))
			}
			tt.Frame()
			if len(a.doc.Boards) != 2 || a.view != v || a.angle != angle {
				t.Errorf("angle %v, bar %v: %d pages, the view %v at %v from %v", angle, bar, len(a.doc.Boards), a.view, a.angle, v)
			}
		}

		// All out of it.
		a, tt := nextApp(t, 1)
		a.placeWorld(700, 250, 20, 300, 1.5, angle)
		a.canvas.Repaint()
		tt.Frame()
		v := a.view
		tt.Click(locales.AddPage())
		tt.Frame()
		if a.view.Zoom != v.Zoom || a.angle != angle || a.view == v {
			t.Errorf("angle %v: the view %v at %v from %v", angle, a.view, a.angle, v)
		}
		c := a.canvas.Bounds()
		b := a.doc.Boards[1]
		for _, w := range [][2]float32{{b.X, b.Y}, {b.X + b.W, b.Y}, {b.X, b.Y + b.H}, {b.X + b.W, b.Y + b.H}} {
			p := a.turn(w[0]*a.view.Zoom+a.view.TX, w[1]*a.view.Zoom+a.view.TY)
			if p.X < 69 || p.Y < 74 || p.X > c.W-69 || p.Y > c.H-94 {
				t.Errorf("angle %v: a corner of the page added is at %v", angle, p)
			}
		}
		a.showPage(0)
		if a.view.Zoom == v.Zoom {
			t.Errorf("angle %v: a page chosen is not fitted", angle)
		}
	}
}

// TestNextPlusMiddle: the plus is in the middle of the next page's preview
// however the canvas cuts it, also under the tools, and out of the canvas with
// it.
func TestNextPlusMiddle(t *testing.T) {
	for _, n := range []int{0, 1} {
		a, tt := nextApp(t, n)
		c := a.canvas.Bounds()
		var img *image.RGBA
		blue := func(x, y float32) bool {
			px := img.RGBAAt(int(c.X+x), int(c.Y+y))
			return int(px.B)-int(px.R) > 150
		}
		for _, at := range []ui.Point{{X: 450, Y: 300}, {X: 110, Y: 300}, {X: 880, Y: 300}, {X: 450, Y: 20}} {
			b, _ := a.nextBoard()
			if n == 0 {
				at = ui.Point{X: 450, Y: 290} // the first is in the middle of the canvas
			} else {
				a.placeWorld(b.X+b.W/2, b.Y+b.H/2, at.X, at.Y, 3, 0)
			}
			a.canvas.Repaint()
			tt.Frame()
			img = tt.Image()
			// Beside the cross, on the disc.
			if !blue(at.X+7, at.Y+7) || !blue(at.X-7, at.Y-7) {
				t.Errorf("%d pages: no plus in the middle, at %v", n, at)
			}
		}
		if n == 0 {
			continue
		}
		// Its middle off the canvas: no plus on what shows of it.
		b, _ := a.nextBoard()
		a.placeWorld(b.X+b.W/2, b.Y+b.H/2, -60, 300, 3, 0)
		a.canvas.Repaint()
		tt.Frame()
		img = tt.Image()
		for x := float32(1); x < 88; x += 5 {
			for y := float32(160); y < 450; y += 5 {
				if x > 70 && blue(x, y) {
					t.Fatalf("a plus at (%v, %v), its page's middle off the canvas", x, y)
				}
			}
		}
	}
}
