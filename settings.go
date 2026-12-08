package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Settings are kept in settings.json beside the drawing.

const settingsName = "settings.json"

type settings struct {
	// ToolsRight puts the tools at the right edge and the actions at the
	// left, for the left-handed.
	ToolsRight bool `json:"toolsRight"`
}

func loadSettings(dir string) settings {
	var st settings
	if b, err := os.ReadFile(filepath.Join(dir, settingsName)); err == nil {
		json.Unmarshal(b, &st)
	}
	return st
}

func saveSettings(dir string, st settings) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, settingsName), func(w io.Writer) error {
		_, err := w.Write(b)
		return err
	})
}

// settingsNow returns the settings the controls show.
func (a *app) settingsNow() settings {
	return settings{ToolsRight: a.toolSide.Peek() == 1}
}

// applySettings shows st.
func (a *app) applySettings(st settings) {
	side := 0
	if st.ToolsRight {
		side = 1
	}
	a.toolSide.Set(side)
}

var settingRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(24))

// settingsDialog is the settings, in a dialog while settingsOpen.
func (a *app) settingsDialog() {
	ui.Dialog(a.settingsOpen, func(panel ui.Element) {
		panel.Label("設定").Style(s.Width(340), s.Padding(20), s.Gap(16), s.Radius(14))
		ui.Text("設定").Style(s.FontWeight(s.Bold), s.FontSize(15), s.TextColor(ink))
		ui.Box().Style(settingRow).Children(func() {
			ui.Text("ツールバーの位置").Style(s.TextColor(ink))
			ui.Segmented(a.toolSide, "左", "右").Label("ツールバーの位置")
		})
		ui.Row().Style(s.Justify(s.End)).Children(func() {
			ui.Button("閉じる").OnClick(func() { a.settingsOpen.Set(false) })
		})
	})

	// Saved as they change, once the app has a folder to keep them in.
	ui.Effect(func() {
		a.toolSide.Get()
		if a.dataDir != "" {
			saveSettings(a.dataDir, a.settingsNow())
		}
	})
}
