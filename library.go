package main

import (
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"math"
	"nanopaper/locales"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// The library: every drawing in a folder of its own under drawings/, with
// its log and view (save.go), meta.json for its name, and thumb.png, a
// small picture of it for the gallery. A drawing deleted moves to trash/.
//
//	<data>/drawings/<id>/drawing.hpl, view, meta.json, thumb.png
//	<data>/settings.json   the one open (Current), among the settings

const (
	libName   = "drawings"
	trashName = "trash"
	metaName  = "meta.json"
	thumbName = "thumb.png"
	// thumbSize is a thumbnail's longest side, in pixels.
	thumbSize = 360
)

type drawingMeta struct {
	Name    string    `json:"name"`
	Created time.Time `json:"created"`
	Paper   Paper     `json:"paper,omitempty"`
}

// drawingInfo is a drawing as the gallery lists it.
type drawingInfo struct {
	ID       string
	Name     string
	Modified time.Time
	// Thumb is the path of its thumbnail, "" for none; ThumbAt when it was
	// written, so the gallery shows it anew.
	Thumb   string
	ThumbAt time.Time
}

// library is the drawings under dir.
type library struct{ dir string }

func (l library) path(id string) string { return filepath.Join(l.dir, libName, id) }

// migrate moves a drawing kept as the only one, in the data folder itself
// (as before the library), into the library.
func (l library) migrate() error {
	if _, err := os.Stat(filepath.Join(l.dir, libName)); err == nil {
		return nil
	}
	var old []string
	for _, n := range []string{logName, viewName, oldGobName, oldGobName + ".bak"} {
		if _, err := os.Stat(filepath.Join(l.dir, n)); err == nil {
			old = append(old, n)
		}
	}
	if len(old) == 0 {
		return os.MkdirAll(filepath.Join(l.dir, libName), 0o755)
	}
	id, err := l.create(locales.Sketch())
	if err != nil {
		return err
	}
	for _, n := range old {
		if err := os.Rename(filepath.Join(l.dir, n), filepath.Join(l.path(id), n)); err != nil {
			return err
		}
	}
	return nil
}

// newID is an id no drawing has.
func (l library) newID() string {
	base := time.Now().Format("20060102-150405")
	id := base
	for i := 2; ; i++ {
		if _, err := os.Stat(l.path(id)); os.IsNotExist(err) {
			return id
		}
		id = fmt.Sprintf("%s-%d", base, i)
	}
}

// create makes an empty drawing called name, returning its id.
func (l library) create(name string) (string, error) {
	id := l.newID()
	if err := os.MkdirAll(l.path(id), 0o755); err != nil {
		return "", err
	}
	return id, l.writeMeta(id, drawingMeta{Name: name, Created: time.Now()})
}

func (l library) meta(id string) drawingMeta {
	var m drawingMeta
	if b, err := os.ReadFile(filepath.Join(l.path(id), metaName)); err == nil {
		json.Unmarshal(b, &m)
	}
	if m.Name == "" {
		m.Name = locales.Untitled()
	}
	return m
}

func (l library) writeMeta(id string, m drawingMeta) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(l.path(id), metaName), func(w io.Writer) error {
		_, err := w.Write(b)
		return err
	})
}

// list returns the drawings, the last changed first.
func (l library) list() []drawingInfo {
	ents, _ := os.ReadDir(filepath.Join(l.dir, libName))
	var out []drawingInfo
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		id := e.Name()
		d := drawingInfo{ID: id, Name: l.meta(id).Name}
		for _, n := range []string{logName, metaName} {
			if st, err := os.Stat(filepath.Join(l.path(id), n)); err == nil && st.ModTime().After(d.Modified) {
				d.Modified = st.ModTime()
			}
		}
		if st, err := os.Stat(filepath.Join(l.path(id), thumbName)); err == nil {
			d.Thumb, d.ThumbAt = filepath.Join(l.path(id), thumbName), st.ModTime()
		}
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b drawingInfo) int {
		if c := b.Modified.Compare(a.Modified); c != 0 {
			return c
		}
		return strings.Compare(b.ID, a.ID)
	})
	return out
}

// rename names the drawing id name.
func (l library) rename(id, name string) error {
	m := l.meta(id)
	m.Name = name
	return l.writeMeta(id, m)
}

// duplicate copies the drawing id, as "… のコピー", returning the copy's id.
func (l library) duplicate(id string) (string, error) {
	cp, err := l.create(locales.CopyName(l.meta(id).Name))
	if err != nil {
		return "", err
	}
	if k := l.meta(id).Paper; k != PaperSketch {
		m := l.meta(cp)
		m.Paper = k
		if err := l.writeMeta(cp, m); err != nil {
			return "", err
		}
	}
	for _, n := range []string{logName, viewName, thumbName} {
		b, err := os.ReadFile(filepath.Join(l.path(id), n))
		if err != nil {
			continue
		}
		if err := os.WriteFile(filepath.Join(l.path(cp), n), b, 0o644); err != nil {
			return "", err
		}
	}
	return cp, nil
}

// trash moves the drawing id out of the library, into trash/.
func (l library) trash(id string) error {
	t := filepath.Join(l.dir, trashName)
	if err := os.MkdirAll(t, 0o755); err != nil {
		return err
	}
	dst := filepath.Join(t, id)
	for i := 2; ; i++ {
		if _, err := os.Stat(dst); os.IsNotExist(err) {
			break
		}
		dst = filepath.Join(t, fmt.Sprintf("%s-%d", id, i))
	}
	return os.Rename(l.path(id), dst)
}

// writeThumb writes the thumbnail of a drawing of strokes (copies, for
// another goroutine) into dir, or removes it for none.
func writeThumb(dir string, strokes []*Stroke, paper Paper, layers ...Layer) error {
	path := filepath.Join(dir, thumbName)
	if len(strokes) == 0 {
		err := os.Remove(path)
		if os.IsNotExist(err) {
			err = nil
		}
		return err
	}
	area, _ := exportArea(strokes)
	long := max(area.X1-area.X0, area.Y1-area.Y0)
	if long <= 0 || math.IsInf(float64(long), 0) {
		return nil
	}
	img, err := renderArea(strokes, area, thumbSize/long, paper, layers...)
	if err != nil {
		return err
	}
	return writeFileAtomic(path, func(w io.Writer) error { return png.Encode(w, img) })
}
