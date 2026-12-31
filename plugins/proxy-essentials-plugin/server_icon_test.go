package proxyessentials

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"testing/fstest"
	"time"

	"github.com/go-logr/logr"
)

func imageFile(t *testing.T, icon image.Image, modified time.Time) *fstest.MapFile {
	t.Helper()
	var contents bytes.Buffer
	if err := png.Encode(&contents, icon); err != nil {
		t.Fatal(err)
	}
	return &fstest.MapFile{Data: contents.Bytes(), ModTime: modified}
}

func TestServerIcons(t *testing.T) {
	size := func(width, height int) image.Image { return image.NewNRGBA(image.Rect(0, 0, width, height)) }
	files := fstest.MapFS{
		"icon.png":   imageFile(t, size(64, 64), time.Unix(1, 0)),
		"broken.png": {Data: []byte("text")},
	}
	icons := newServerIcons(files, logr.Discard())
	first := icons.get("./icon.png")
	if first == "" {
		t.Fatal("got no icon")
	}
	for _, name := range []string{"broken.png", "missing.png", "../icon.png", "/icon.png", ""} {
		if icons.get(name) != "" {
			t.Errorf("%q has an icon", name)
		}
	}
	changed := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	changed.Set(0, 0, color.White)
	files["icon.png"] = imageFile(t, changed, time.Unix(2, 0))
	if icons.get("icon.png") == first {
		t.Error("a changed file still has the old icon")
	}
}

func TestIconsAreScaledAndCentered(t *testing.T) {
	icon := image.NewNRGBA(image.Rect(0, 0, 256, 128))
	for i := range icon.Pix {
		icon.Pix[i] = 0xff
	}
	scaled := scaleIcon(icon)
	if scaled.Bounds() != image.Rect(0, 0, 64, 64) {
		t.Fatalf("got the size %v", scaled.Bounds())
	}
	for y, visible := range map[int]bool{0: false, 15: false, 16: true, 47: true, 48: false, 63: false} {
		if _, _, _, alpha := scaled.At(32, y).RGBA(); alpha > 0 != visible {
			t.Errorf("row %d: got the alpha %d", y, alpha)
		}
	}
}
