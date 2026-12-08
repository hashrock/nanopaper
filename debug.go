package main

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The debug pane, shown and hidden by a tap of four fingers: how the
// frames go, once a second, and the view and the gesture under way.

// debugPane is the pane, at the top of the window while debugOpen.
func (a *app) debugPane() {
	a.uictx = ui.Current()
	ui.Show(a.debugOpen, func() {
		ui.Text(func() string { return a.debugText.Get() }).Style(panel,
			s.Top(12), s.Left(s.Percent(50)), s.Translate(-180, 0), s.Width(360),
			s.Padding(8, 10), s.FontSize(11), s.Font("Menlo"), s.TextColor(ink))
	})
}

// debugLine is the pane's text for a second's frames.
func (a *app) debugLine(frames string) string {
	two := "—"
	if a.two.on {
		two = fmt.Sprintf("2本指 (開始時 %.0f%%)", a.two.zoom0*100)
	}
	return fmt.Sprintf("%s\nズーム %.1f%%  位置 (%.0f, %.0f)\n指 %d本  %s  タイル %d 枚 (保持 %v)",
		frames, a.view.Zoom*100, a.view.TX, a.view.TY, a.fingersDown, two, len(a.cache.tiles), a.cache.hold)
}

// showDebug shows the line of a second's frames, from a paint.
func (a *app) showDebug(frames string) {
	if a.uictx == nil || !a.debugOpen.Peek() {
		return
	}
	line := a.debugLine(frames)
	a.uictx.Post(func() { a.debugText.Set(line) })
}
