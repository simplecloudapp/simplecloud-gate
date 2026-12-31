package config

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-logr/logr"
)

const (
	folderVariable   = "SIMPLECLOUD_GATE_CONFIG_DIR"
	connectionFolder = "simplecloud-connection"
	watchInterval    = 2 * time.Second
)

// Folder is a plugin's folder with config files.
type Folder struct {
	Path string

	defaults fs.FS
	log      logr.Logger
}

// NewFolder returns the plugin's folder with the name. Defaults holds the files that a new folder starts with.
//
// SIMPLECLOUD_GATE_CONFIG_DIR is the folder of the connection plugin. The folders of the other plugins are next to it.
func NewFolder(name string, defaults fs.FS, log logr.Logger) *Folder {
	path := name
	if connection := os.Getenv(folderVariable); connection != "" {
		path = connection
		if name != connectionFolder {
			path = filepath.Join(filepath.Dir(filepath.Clean(connection)), name)
		}
	}
	return &Folder{Path: path, defaults: defaults, log: log}
}

// Install writes the default files that don't exist yet. In a folder that can't be written to, such as a read-only
// mount, the defaults are used without a file.
func (f *Folder) Install() {
	err := fs.WalkDir(f.defaults, ".", func(name string, file fs.DirEntry, err error) error {
		if err != nil || file.IsDir() {
			return err
		}
		return f.install(name)
	})
	if err != nil {
		f.log.Error(err, "could not write the default configs", "folder", f.Path)
	}
}

func (f *Folder) install(name string) error {
	path := filepath.Join(f.Path, filepath.FromSlash(name))
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	contents, err := fs.ReadFile(f.defaults, name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, contents, 0o644)
}

// Load reads the file into the struct that target points to. If the file is missing, it reads the default file.
func (f *Folder) Load(name string, target any) error {
	path := filepath.Join(f.Path, name)
	contents, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		contents, err = fs.ReadFile(f.defaults, name)
	}
	if err != nil {
		return err
	}
	if err := Decode(contents, target); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// Files returns the files of a folder inside of this one. If it doesn't exist, they are the default files.
func (f *Folder) Files(name string) (fs.FS, error) {
	path := filepath.Join(f.Path, filepath.FromSlash(name))
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return os.DirFS(path), nil
	}
	return fs.Sub(f.defaults, name)
}

type fileState struct {
	modified time.Time
	size     int64
}

// Watch calls reload after a YAML file in the folder changed, until the context is done.
//
// It polls, because file events don't arrive on every kind of mount.
func (f *Folder) Watch(ctx context.Context, reload func()) {
	loaded := f.snapshot()
	go f.watch(ctx, loaded, reload)
}

func (f *Folder) watch(ctx context.Context, loaded map[string]fileState, reload func()) {
	ticker := time.NewTicker(watchInterval)
	defer ticker.Stop()
	last := loaded
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		current := f.snapshot()
		if current == nil {
			continue
		}
		stillChanging := !maps.Equal(current, last)
		last = current
		if stillChanging || maps.Equal(current, loaded) {
			continue
		}
		f.log.Info("reloading the configs because a file changed", "folder", f.Path)
		reload()
		loaded = current
	}
}

// snapshot returns nil if the folder couldn't be read.
func (f *Folder) snapshot() map[string]fileState {
	files := map[string]fileState{}
	err := filepath.WalkDir(f.Path, func(path string, entry fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil || entry.IsDir() || !isYAML(path) {
			return err
		}
		// Mounted files are often links, so this has to look at the file behind it.
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		files[path] = fileState{modified: info.ModTime(), size: info.Size()}
		return nil
	})
	if err != nil {
		return nil
	}
	return files
}

func isYAML(path string) bool {
	return strings.HasSuffix(path, ".yml") || strings.HasSuffix(path, ".yaml")
}
