package main

import (
	"encoding/json"
	"io"
	"nanopaper/locales"
	"os"
	"path/filepath"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Settings are kept in settings.json beside the drawing.

const settingsName = "settings.json"

type settings struct {
	// ToolsRight puts the tools at the right edge and the actions at the
	// left, for the left-handed.
	ToolsRight bool `json:"toolsRight"`
	// ExportSize is the longest side of an exported page, in pixels.
	ExportSize int `json:"exportSize,omitempty"`
	// ExportBack is what exports have behind the strokes.
	ExportBack Backdrop `json:"exportBack,omitempty"`
	// PageFlow is where a page added puts the next: of pageFlows.
	PageFlow int `json:"pageFlow"`
	// NoPagePreview hides the next page's preview, which shows with no
	// setting.
	NoPagePreview bool `json:"noPagePreview,omitempty"`
	// MoveArt moves the drawing in a page with it.
	MoveArt bool `json:"moveArt,omitempty"`
	// PencilSmooth draws the pencil without the paper's grain.
	PencilSmooth bool `json:"pencilSmooth,omitempty"`
	// EraseParts has the eraser take only the parts of lines it touches.
	EraseParts bool `json:"eraseParts,omitempty"`
	// PencilOnly has fingers pan on a touchscreen, the pencil alone drawing;
	// PencilSeen says a pencil was used, which sets it once.
	PencilOnly bool `json:"pencilOnly,omitempty"`
	PencilSeen bool `json:"pencilSeen,omitempty"`
	// Finger is how a finger's lines come out (finger.go), none for the
	// standard.
	Finger *fingerFeel `json:"finger,omitempty"`
	// Ink is the color drawn with, and Palette those to choose from, nil for
	// the standard (color.go). Color was the first, one of the standard ones,
	// before there were others.
	Ink     *[3]uint8  `json:"ink,omitempty"`
	Palette [][3]uint8 `json:"palette"`
	Color   int        `json:"color,omitempty"`
	// Fade is what the opacity drawn with takes away (opacity.go).
	Fade float32 `json:"fade,omitempty"`
	// PenCurve shapes the pen's pressure (pencurve.go), none for the standard.
	PenCurve *penCurve `json:"penCurve,omitempty"`
	// Sync keeps the drawings in iCloud too (sync.go), off until turned on.
	Sync bool `json:"sync,omitempty"`
	// Current is the drawing open (library.go).
	Current string `json:"current,omitempty"`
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
	var curve *penCurve
	if c := a.penCurve.Peek(); c != curveStandard {
		curve = &c
	}
	ink := a.color.Peek()
	var feel *fingerFeel
	if f := a.feelNow(); f != feelStandard {
		feel = &f
	}
	return settings{
		ToolsRight: a.toolSide.Peek() == 1,
		ExportSize: exportSizes[a.exportSize.Peek()],
		ExportBack: Backdrop(a.exportBack.Peek()),
		PageFlow:   a.pageFlow.Peek(),

		NoPagePreview: !a.pagePreview.Peek(),
		MoveArt:       a.moveArt.Peek(),

		PencilSmooth: a.pencilSmooth.Peek() == 1,
		EraseParts:   a.eraseParts.Peek() == 1,
		Current:      a.current,
		PencilOnly:   a.pencilOnly.Peek() == 1,
		PencilSeen:   a.pencilSeen,
		Finger:       feel,
		Ink:          &ink,
		Palette:      a.palette.Peek(),
		Fade:         fadeOf(a.opacity.Peek()),
		PenCurve:     curve,
		Sync:         a.syncOn.Peek(),
	}
}

// applySettings shows st.
func (a *app) applySettings(st settings) {
	side := 0
	if st.ToolsRight {
		side = 1
	}
	a.toolSide.Set(side)
	if i := slices.Index(exportSizes, st.ExportSize); i >= 0 {
		a.exportSize.Set(i)
	}
	if st.ExportBack >= 0 && st.ExportBack < backdropCount {
		a.exportBack.Set(int(st.ExportBack))
	}
	if st.PageFlow >= 0 && st.PageFlow < pageFlowCount {
		a.pageFlow.Set(st.PageFlow)
	}
	a.pagePreview.Set(!st.NoPagePreview)
	a.moveArt.Set(st.MoveArt)
	a.syncOn.Set(st.Sync)
	smooth := 0
	if st.PencilSmooth {
		smooth = 1
	}
	a.pencilSmooth.Set(smooth)
	parts := 0
	if st.EraseParts {
		parts = 1
	}
	a.eraseParts.Set(parts)
	only := 0
	if st.PencilOnly {
		only = 1
	}
	a.pencilOnly.Set(only)
	a.pencilSeen = st.PencilSeen
	feel := feelStandard
	if st.Finger != nil && st.Finger.valid() {
		feel = *st.Finger
		feel.Steady = min(feel.Steady, steadyMost)
	}
	a.setFeel(feel)
	curve := curveStandard
	if st.PenCurve != nil && st.PenCurve.valid() {
		curve = *st.PenCurve
	}
	a.penCurve.Set(curve)
	switch {
	case st.Ink != nil:
		a.color.Set(*st.Ink)
	case st.Color >= 0 && st.Color < len(standard):
		a.color.Set(standard[st.Color])
	}
	if st.Palette != nil {
		a.palette.Set(st.Palette[:min(len(st.Palette), paletteMost)])
	}
	if p := percentOf(st.Fade); p >= opacityLeast && p <= 100 {
		a.opacity.Set(p)
	}
}

var settingRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.GapX(24), s.GapY(8), s.Wrap(true))

// settingsDialog is the settings, in a dialog while settingsOpen.
func (a *app) settingsDialog() {
	a.dialog(a.settingsOpen, func(panel ui.Element) {
		panel.Label(locales.Settings()).Style(s.Width(s.Percent(92)), s.MaxWidth(460), s.MaxHeight(s.Percent(94)), s.Padding(20), s.Gap(16), s.Radius(14))
		ui.Text(locales.Settings()).Style(s.FontWeight(s.Bold), s.FontSize(15), s.TextColor(ink))
		if a.touchscreen {
			ui.Tabs(a.settingsTab, locales.General(), locales.Fingers())
		}
		// Scrolls where the window is lower than it, as an iPhone is.
		ui.ScrollView().Style(s.Shrink(1)).Children(func() {
			if a.touchscreen {
				ui.TabPanels(a.settingsTab, a.generalSettings, a.fingerSettings)
			} else {
				a.generalSettings()
			}
		})
		ui.Row().Style(s.Justify(s.End)).Children(func() {
			ui.Button(locales.Close()).OnClick(func() { a.settingsOpen.Set(false) })
		})
	})

	// The paper is the drawing's own.
	ui.Effect(func() { a.setPaper(Paper(a.paper.Get())) })

	ui.Watch(a.syncOn.Get, func(on, _ bool) {
		if on {
			a.startSync()
		} else {
			a.stopSync()
		}
	})

	// Saved as they change, once the app has a folder to keep them in.
	ui.Effect(func() {
		a.toolSide.Get()
		a.exportSize.Get()
		a.exportBack.Get()
		a.pageFlow.Get()
		a.pagePreview.Get()
		a.moveArt.Get()
		a.pencilSmooth.Get()
		a.eraseParts.Get()
		a.pencilOnly.Get()
		a.syncOn.Get()
		if a.dataDir != "" {
			saveSettings(a.dataDir, a.settingsNow())
		}
	})
}

// generalSettings is the settings but those with a tab of their own.
func (a *app) generalSettings() {
	ui.Column().Style(s.Gap(16)).Children(func() {
		ui.Box().Style(settingRow).Children(func() {
			ui.Text(locales.ToolbarSide()).Style(s.TextColor(ink))
			ui.Segmented(a.toolSide, locales.Left(), locales.Right()).Label(locales.ToolbarSide())
		})
		ui.Box().Style(settingRow).Children(func() {
			ui.Text(locales.ExportSize()).Style(s.TextColor(ink))
			ui.Segmented(a.exportSize, "1024", "2048", "4096").Label(locales.ExportSizeLabel())
		})
		ui.Box().Style(settingRow).Children(func() {
			ui.Text(locales.ExportBack()).Style(s.TextColor(ink))
			ui.Segmented(a.exportBack, backdropNames()...).Label(locales.ExportBack())
		})
		ui.Box().Style(settingRow).Children(func() {
			ui.Text(locales.NextPage()).Style(s.TextColor(ink))
			ui.Segmented(a.pageFlow, pageFlows()...).Label(locales.NextPageLabel())
		})
		ui.Box().Style(settingRow).Children(func() {
			ui.Text(locales.PagePreview()).Style(s.TextColor(ink))
			ui.Switch(a.pagePreview, "").Label(locales.PagePreview())
		})
		ui.Box().Style(settingRow).Children(func() {
			ui.Text(locales.Paper()).Style(s.TextColor(ink))
			ui.Segmented(a.paper, paperNames()...).Label(locales.PaperLabel())
		})
		if !a.phone || a.pencilSeen {
			ui.Box().Style(settingRow).Children(func() {
				ui.Text(locales.PenCurve()).Style(s.TextColor(ink))
				ui.Button(locales.AdjustMenu()).Label(locales.AdjustPenCurve()).OnClick(a.openCurve)
			})
		}
		if a.penControls() {
			ui.Box().Style(settingRow).Children(func() {
				ui.Text(locales.DrawWith()).Style(s.TextColor(ink))
				ui.Segmented(a.pencilOnly, locales.FingersAndPen(), locales.PencilOnly()).Label(locales.DrawWith())
			})
		}
		if a.newFolder != nil {
			ui.Column().Style(s.Gap(4)).Children(func() {
				ui.Box().Style(settingRow).Children(func() {
					ui.Text(locales.ICloudSync()).Style(s.TextColor(ink))
					ui.Switch(a.syncOn, "").Label(locales.ICloudSync())
				})
				ui.Dynamic(func() {
					note := locales.ICloudNote()
					if a.syncOn.Get() {
						note = a.syncText.Get()
					}
					ui.Text(note).Style(s.FontSize(11), s.TextColor(inkSoft))
				})
			})
		}
	})
}
