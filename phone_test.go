package main

import (
	"os"
	"slices"
	"testing"

	"nanopaper/locales"

	"github.com/egoist/mygo/ui"
)

// phoneApp is the app as on an iPhone held upright, w by h inside the safe
// area, with a drawing whose strokes are selected.
func phoneApp(t *testing.T, w, h float32) (*app, *ui.Tester) {
	t.Helper()
	a, _ := controlApp(t, 0)
	a.phone, a.pencilSeen = true, false
	a.pencilOnly.Set(0)
	tt := ui.NewTester(a.layout, w, h)
	tt.Frame()
	a.tool.Set(int(ToolSelect))
	tt.Frame()
	a.selectAll()
	tt.Frame()
	return a, tt
}

var phones = []ui.Rect{{W: 375, H: 647}, {W: 402, H: 778}, {W: 440, H: 860}, {W: 466, H: 640}}

// TestPhoneControls holds every control inside an iPhone's screen, none over
// another, with strokes selected.
func TestPhoneControls(t *testing.T) {
	for _, sz := range phones {
		a, tt := phoneApp(t, sz.W, sz.H)
		els := controlsOf(a, tt)
		if len(els) < 12 {
			t.Fatalf("%v: only %d controls", sz, len(els))
		}
		for i, x := range els {
			b := x.Bounds
			if b.X < 0 || b.Y < 0 || b.X+b.W > sz.W || b.Y+b.H > sz.H {
				t.Errorf("%v: %q is off the screen: %v", sz, x.Name, b)
			}
			for _, y := range els[i+1:] {
				c := y.Bounds
				if b.X < c.X+c.W && c.X < b.X+b.W && b.Y < c.Y+c.H && c.Y < b.Y+b.H {
					t.Errorf("%v: %q lies over %q", sz, y.Name, x.Name)
				}
			}
		}
		for _, name := range []string{locales.DrawWithFingers(), locales.Artboards(), locales.Pages()} {
			if _, ok := tt.Find(name); ok {
				t.Errorf("%v: %q shows", sz, name)
			}
		}
		if _, ok := tt.Find(locales.DeleteSelection()); !ok {
			t.Errorf("%v: no button to delete the selection", sz)
		}
	}
}

// TestPhonePages edits and lists the pages from the menu.
func TestPhonePages(t *testing.T) {
	a, tt := phoneApp(t, 393, 759)
	tt.Click(locales.More())
	tt.Frame()
	if !slices.Contains(tt.Menu(), locales.EditArtboardsMenu()) {
		t.Fatalf("no artboards in %v", tt.Menu())
	}
	if err := tt.ChooseMenuItem(locales.Pages()); err != nil {
		t.Fatal(err)
	}
	for range 40 {
		tt.Frame()
	}
	el, ok := tt.Find(locales.PageN(1))
	if !ok || el.X < 0 || el.X+el.W > 393 {
		t.Fatalf("the list of pages: %v %v", el, ok)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Click(locales.More())
	tt.Frame()
	if err := tt.ChooseMenuItem(locales.EditArtboardsMenu()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.boardMode.Peek() {
		t.Fatal("not editing the pages")
	}
	tt.Click(locales.Done())
	tt.Frame()
	if a.boardMode.Peek() {
		t.Fatal("still editing the pages")
	}
}

// TestSettingsFit keeps the settings and their button to close inside low
// windows, and without the pencil's on an iPhone.
func TestSettingsFit(t *testing.T) {
	for _, sz := range append(phones, ui.Rect{W: 734, H: 372}) {
		a, tt := phoneApp(t, sz.W, sz.H)
		for tab := range 2 {
			a.settingsTab.Set(tab)
			a.settingsOpen.Set(true)
			for range 40 {
				tt.Frame()
			}
			b, ok := tt.Find(locales.Close())
			if !ok || b.Y+b.H > sz.H {
				t.Errorf("%v tab %d: the button to close: %v %v", sz, tab, b, ok)
			}
			for _, name := range []string{locales.AdjustPenCurve(), locales.DrawWith()} {
				if _, ok := tt.Find(name); ok {
					t.Errorf("%v: %q shows", sz, name)
				}
			}
			a.settingsOpen.Set(false)
			tt.Frame()
		}
	}
}

// TestFingerPadScroll draws down the pad of the finger's settings where the
// settings scroll: the pad gets all of the line.
func TestFingerPadScroll(t *testing.T) {
	a, tt := phoneApp(t, 375, 420)
	a.settingsTab.Set(1)
	a.settingsOpen.Set(true)
	for range 40 {
		tt.Frame()
	}
	b := a.fingerPad.el.Bounds()
	p := ui.Point{X: b.X + 100, Y: b.Y + 20}
	tt.FingerDown(p)
	for range 12 {
		p.Y += 10
		tt.FingerMove(p)
		tt.Frame()
	}
	tt.FingerUp(p)
	tt.Frame()
	if now := a.fingerPad.el.Bounds(); now != b {
		t.Errorf("the settings scrolled under the line: %v, was %v", now, b)
	}
	if n := len(a.fingerPad.tried); n != 1 || len(a.fingerPad.tried[0].at) < 10 || a.fingerPad.tried[0].up == 0 {
		t.Errorf("%d lines tried: %+v", n, a.fingerPad.tried)
	}
}

// TestPhoneShots draws the app on an iPhone into the folder PHONESHOTS names.
func TestPhoneShots(t *testing.T) {
	dir := os.Getenv("PHONESHOTS")
	if dir == "" {
		t.Skip("PHONESHOTS is not set")
	}
	t.Setenv("SHOTS", dir)
	a, tt := phoneApp(t, 393, 759)
	tt.SetScale(2)
	tt.SetLocale("ja")
	shot(t, tt, "phone-main.png")
	for i, open := range []*ui.Signal[bool]{a.settingsOpen, a.sizeOpen, a.galleryOpen} {
		open.Set(true)
		for range 40 {
			tt.Frame()
		}
		shot(t, tt, []string{"phone-settings.png", "phone-color.png", "phone-gallery.png"}[i])
		open.Set(false)
		tt.Frame()
	}
	a.startBoards()
	shot(t, tt, "phone-pages.png")
}
