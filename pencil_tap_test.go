package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"nanopaper/modules/pencil"
)

// TestPencilTap: a double tap set to switch to the eraser goes to it and
// back to the tool before; set to the previous tool, between the two.
func TestPencilTap(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.layout, 900, 600)
	a.tool.Set(int(ToolInk))
	tt.Frame()
	a.pencilTap(pencil.ActionSwitchEraser)
	tt.Frame()
	if Tool(a.tool.Peek()) != ToolEraser {
		t.Fatalf("tool %d after a tap, not the eraser", a.tool.Peek())
	}
	a.pencilTap(pencil.ActionSwitchEraser)
	tt.Frame()
	if Tool(a.tool.Peek()) != ToolInk {
		t.Fatalf("tool %d after a second tap, not the pen", a.tool.Peek())
	}
	a.tool.Set(int(ToolSelect))
	tt.Frame()
	a.pencilTap(pencil.ActionSwitchPrev)
	tt.Frame()
	if Tool(a.tool.Peek()) != ToolInk {
		t.Errorf("tool %d, not back to the pen", a.tool.Peek())
	}
	a.pencilTap(pencil.ActionIgnore)
	if Tool(a.tool.Peek()) != ToolInk {
		t.Error("an ignored tap changes the tool")
	}
}
