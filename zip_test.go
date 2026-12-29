package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"nanopaper/locales"
)

// zipApp has n square pages, each with a stroke of its own length.
func zipApp(t *testing.T, n int) (*app, *ui.Tester) {
	t.Helper()
	a := newApp()
	tt := ui.NewTester(a.layout, 900, 600)
	a.exportSize.Set(0)
	var b []Board
	for i := range n {
		x := 600 - float32(i)*106
		b = append(b, Board{x, 200, 100, 100})
		a.doc.Add(&Stroke{Brush: BrushInk, Size: 6, Flow: 8, Pts: []Point{{x + 10, 250, 1}, {x + 20 + float32(i)*20, 250, 1}}})
	}
	a.doc.SetBoards(b)
	a.afterChange()
	tt.Frame()
	return a, tt
}

// readZip is the names of the zip at path, in its order, and their bytes.
func readZip(t *testing.T, path string) ([]string, [][]byte) {
	t.Helper()
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	var names []string
	var data [][]byte
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r) // checks the CRC too
		r.Close()
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		names, data = append(names, f.Name), append(data, b)
	}
	return names, data
}

// TestZipSameAsFiles holds the zip against the files the pages are exported
// to apart: the same names in the same order, the same pictures.
func TestZipSameAsFiles(t *testing.T) {
	a, _ := zipApp(t, 3)
	jobs := a.pageJobs()
	path := filepath.Join(t.TempDir(), "p.zip")
	var steps []int
	if err := writeZip(jobs, path, func(i int) { steps = append(steps, i) }); err != nil {
		t.Fatal(err)
	}
	names, data := readZip(t, path)
	if want := []string{"page-001.png", "page-002.png", "page-003.png"}; !slices.Equal(names, want) {
		t.Fatalf("the zip has %v, want %v", names, want)
	}
	if !slices.Equal(steps, []int{1, 2, 3}) {
		t.Errorf("progress went %v", steps)
	}
	for i, j := range jobs {
		one := filepath.Join(t.TempDir(), j.name+".png")
		if err := writeJob(j, one); err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(one)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data[i], want) {
			t.Errorf("%s is not as the file exported apart", names[i])
		}
		img, err := png.Decode(bytes.NewReader(data[i]))
		if err != nil {
			t.Fatalf("%s: %v", names[i], err)
		}
		if img.Bounds() != image.Rect(0, 0, 1024, 1024) {
			t.Errorf("%s is %v", names[i], img.Bounds())
		}
		if i > 0 && bytes.Equal(data[i], data[i-1]) {
			t.Errorf("%s shows the page before", names[i])
		}
	}
}

// TestZipJapaneseNames zips a page named in Japanese: it reads back so, and
// is marked UTF-8 for the tools that would guess.
func TestZipJapaneseNames(t *testing.T) {
	a, _ := zipApp(t, 1)
	jobs := a.pageJobs()
	jobs[0].name = "ネーム 1ページ目"
	path := filepath.Join(t.TempDir(), "漫画.zip")
	if err := writeZip(jobs, path, func(int) {}); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if f := z.File[0]; f.Name != "ネーム 1ページ目.png" || f.NonUTF8 || f.Flags&0x800 == 0 {
		t.Errorf("read back %q, flags %#x", f.Name, f.Flags)
	}
}

func TestZipName(t *testing.T) {
	stamped := regexp.MustCompile(`^(.*)-\d{8}-\d{6}\.zip$`)
	for in, want := range map[string]string{
		"スケッチ":     "スケッチ",
		"第1話/ネーム":  "第1話-ネーム",
		`a:b\c?`:   "a-b-c-",
		"":         "nanopaper",
		" .. ":     "nanopaper",
		"..隠し":     "隠し",
		"改行\nあり":   "改行-あり",
		"v1.2 下書き": "v1.2 下書き",
	} {
		m := stamped.FindStringSubmatch(zipName(in))
		if m == nil || m[1] != want {
			t.Errorf("%q becomes %q, want %q and the time", in, zipName(in), want)
		}
	}
	if long := zipName(strings.Repeat("あ", 200)); len(long) > 255 || !utf8.ValidString(long) || !stamped.MatchString(long) {
		t.Errorf("a long name becomes %q, %d bytes", long, len(long))
	}
}

// TestZipFails leaves no half a zip behind.
func TestZipFails(t *testing.T) {
	a, _ := zipApp(t, 2)
	jobs := a.pageJobs()
	jobs[1].area = Rect{}
	path := filepath.Join(t.TempDir(), "p.zip")
	if err := writeZip(jobs, path, func(int) {}); err == nil {
		t.Fatal("a page with no size is zipped")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the zip is left: %v", err)
	}
}

// TestZipChosen exports from the list of pages and from the menu, as the
// user does, in both languages.
func TestZipChosen(t *testing.T) {
	real := exportZip
	defer func() { exportZip = real }()
	type sent struct {
		drawing string
		pages   []string
	}
	got := make(chan sent, 1)
	exportZip = func(drawing string, jobs []exportJob, progress func(int)) error {
		var pages []string
		for i, j := range jobs {
			progress(i + 1)
			pages = append(pages, j.name)
		}
		got <- sent{drawing, pages}
		return nil
	}
	for _, lang := range []string{"ja", "en"} {
		msgs := locales.In(lang)
		for _, from := range []string{"list", "menu"} {
			a, tt := zipApp(t, 2)
			a.docName.Set("スケッチ")
			tt.SetLocale(lang)
			tt.Frame()
			var err error
			if from == "list" {
				tt.Click(msgs.Pages())
				tt.Frame()
				if _, ok := tt.Find(msgs.ExportAll(2)); !ok {
					t.Errorf("%s: the export to files is gone", lang)
				}
				err = tt.Click(msgs.ExportZip())
			} else {
				tt.Click(msgs.ExportPNG())
				tt.Frame()
				if !slices.Contains(tt.Menu(), msgs.ExportAllPages(2)) {
					t.Errorf("%s: the export to files is gone from %v", lang, tt.Menu())
				}
				err = tt.ChooseMenuItem(msgs.ExportPagesZip())
			}
			if err != nil {
				t.Fatalf("%s, %s: %v", lang, from, err)
			}
			select {
			case s := <-got:
				if s.drawing != "スケッチ" || !slices.Equal(s.pages, []string{"page-001", "page-002"}) {
					t.Errorf("%s, %s: exported %q with %v", lang, from, s.drawing, s.pages)
				}
			case <-time.After(20 * time.Second):
				t.Fatalf("%s, %s: nothing is exported", lang, from)
			}
			for i := 0; a.exporting.Peek() != "" && i < 100; i++ {
				time.Sleep(10 * time.Millisecond)
				tt.Frame()
			}
			if a.exporting.Peek() != "" {
				t.Errorf("%s, %s: still exporting", lang, from)
			}
			tt.SetLocale("")
		}
	}
}
