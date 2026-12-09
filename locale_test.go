package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"nanopaper/locales"
)

// TestLocale shows the tools in English and in Japanese, as the language
// the system prefers picks.
func TestLocale(t *testing.T) {
	for _, lang := range []string{"en", "ja"} {
		a := newApp()
		tt := ui.NewTester(a.layout, 900, 600)
		tt.SetLocale(lang)
		tt.Frame()
		for _, s := range []string{locales.In(lang).ToolPencil(), locales.In(lang).More()} {
			if _, ok := tt.Find(s); !ok {
				t.Errorf("%s: %q is not shown", lang, s)
			}
		}
		tt.SetLocale("")
	}
	if locales.In("ja").AddPage() == locales.In("en").AddPage() {
		t.Error("Japanese says the English")
	}
	if got := locales.In("de").AddPage(); got != locales.In("en").AddPage() {
		t.Errorf("German falls back to %q, not English", got)
	}
}
