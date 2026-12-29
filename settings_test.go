package main

import (
	"nanopaper/locales"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSettingsSaved(t *testing.T) {
	dir := t.TempDir()
	if st := loadSettings(dir); st.ToolsRight {
		t.Fatal("tools at the right with no settings")
	}
	a := newApp()
	a.dataDir = dir
	tt := ui.NewTester(a.layout, 800, 500)
	a.settingsOpen.Set(true)
	tt.Frame()
	tt.Click(locales.Right())
	tt.Frame()
	if a.toolSide.Peek() != 1 {
		t.Fatal("choosing 右 does not move the tools")
	}
	if st := loadSettings(dir); !st.ToolsRight {
		t.Error("the side is not saved")
	}
	b := newApp()
	b.applySettings(loadSettings(dir))
	if b.toolSide.Peek() != 1 {
		t.Error("the side is not loaded")
	}
}

// TestToolsRight checks that the tools still work from the right edge.
func TestToolsRight(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 800, 500)
	a.toolSide.Set(1)
	tt.Frame()
	tt.Click(locales.ToolEraser())
	tt.Frame()
	if Tool(a.tool.Peek()) != ToolEraser {
		t.Error("the eraser's button does nothing at the right")
	}
}

// TestPagePreviewSetting: the next page's preview shows with no setting,
// and off in the settings, which are saved, it neither shows nor takes a
// tap, without pages and with them; the bar still adds them.
func TestPagePreviewSetting(t *testing.T) {
	dir := t.TempDir()
	a := newApp()
	a.applySettings(loadSettings(dir))
	if !a.pagePreview.Peek() {
		t.Fatal("no preview with no settings")
	}
	a.dataDir = dir
	tt := ui.NewTester(a.layout, 900, 600)
	a.settingsOpen.Set(true)
	tt.Frame()
	if err := tt.Click(locales.PagePreview()); err != nil {
		t.Fatal(err)
	}
	a.settingsOpen.Set(false)
	tt.Frame()
	if !loadSettings(dir).NoPagePreview {
		t.Fatal("the preview off is not saved")
	}

	b := newApp()
	b.applySettings(loadSettings(dir))
	tt = ui.NewTester(b.layout, 900, 600)
	b.startBoards()
	tt.Frame()
	for n := range 2 {
		next, _ := b.nextBoard()
		x0, y0, x1, y1 := b.boardScreen(next)
		mid := ui.Point{X: (x0 + x1) / 2, Y: (y0 + y1) / 2}
		at := func() int {
			px := tt.Image().RGBAAt(int(x0+(x1-x0)/4), int(mid.Y)) // off the plus
			return int(px.B) - int(px.R)
		}
		if d := at(); d > 0 {
			t.Errorf("%d pages: the preview shows (%d)", n, d)
		}
		drag(tt, mid)
		if len(b.doc.Boards) != n {
			t.Fatalf("%d pages: a tap adds one", n)
		}
		b.pagePreview.Set(true)
		tt.Frame()
		if d := at(); d <= 0 {
			t.Errorf("%d pages: turned on, the preview does not show (%d)", n, d)
		}
		b.pagePreview.Set(false)
		b.boardSel.Set(-1)
		tt.Frame()
		tt.Click(locales.AddPage())
		if len(b.doc.Boards) != n+1 || b.doc.Boards[n] != next {
			t.Fatalf("the button adds %v, want %v", b.doc.Boards, next)
		}
		// Out from the edge, that the next is on the canvas.
		b.placeWorld(next.X, next.Y+next.H/2, 450, 280, 0.4, 0)
		b.canvas.Repaint()
		tt.Frame()
	}
}
