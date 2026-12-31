package proxyessentials

import (
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"math"
	"path"
	"sync"
	"time"

	"github.com/go-logr/logr"
	"go.minekube.com/gate/pkg/util/favicon"
	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
)

const iconSize = 64

// serverIcons loads the icons of the layouts and keeps them until their files change.
type serverIcons struct {
	files fs.FS
	log   logr.Logger

	mu    sync.Mutex
	icons map[string]serverIcon
}

type serverIcon struct {
	modified time.Time
	// favicon is empty if the file is missing or broken.
	favicon favicon.Favicon
}

func newServerIcons(files fs.FS, log logr.Logger) *serverIcons {
	return &serverIcons{files: files, log: log, icons: map[string]serverIcon{}}
}

// get returns "" if the icon can't be used. It only logs that once for each version of the file.
func (s *serverIcons) get(file string) favicon.Favicon {
	s.mu.Lock()
	defer s.mu.Unlock()
	var modified time.Time
	name := path.Clean(file)
	// Stat doesn't accept names outside of the folder.
	info, err := fs.Stat(s.files, name)
	if err == nil {
		modified = info.ModTime()
	}
	if icon, known := s.icons[name]; known && icon.modified.Equal(modified) {
		return icon.favicon
	}
	icon := serverIcon{modified: modified}
	if err == nil {
		icon.favicon, err = loadIcon(s.files, name)
	}
	if err != nil {
		s.log.Error(err, "could not load a server icon", "file", file)
	}
	s.icons[name] = icon
	return icon.favicon
}

func loadIcon(files fs.FS, name string) (favicon.Favicon, error) {
	file, err := files.Open(name)
	if err != nil {
		return "", err
	}
	defer file.Close()
	icon, _, err := image.Decode(file)
	if err != nil {
		return "", err
	}
	return favicon.FromImage(scaleIcon(icon))
}

// scaleIcon fits the image into the size that clients expect and centers it.
func scaleIcon(icon image.Image) image.Image {
	width, height := icon.Bounds().Dx(), icon.Bounds().Dy()
	if width == iconSize && height == iconSize {
		return icon
	}
	scale := min(iconSize/float64(width), iconSize/float64(height))
	scaled := func(size int) int { return max(1, int(math.Round(float64(size)*scale))) }
	width, height = scaled(width), scaled(height)
	left, top := (iconSize-width)/2, (iconSize-height)/2
	result := image.NewNRGBA(image.Rect(0, 0, iconSize, iconSize))
	draw.CatmullRom.Scale(result, image.Rect(left, top, left+width, top+height), icon, icon.Bounds(), draw.Over, nil)
	return result
}
