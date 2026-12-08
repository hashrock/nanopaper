package main

import (
	"hashpaper/locales"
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
