package config

import (
	"io/fs"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/go-logr/logr"
)

var defaultFiles = fstest.MapFS{
	"config.yml":     {Data: []byte("version: 1")},
	"icons/icon.png": {Data: []byte("png")},
}

func TestFolderNextToTheConnectionFolder(t *testing.T) {
	for _, test := range []struct{ variable, name, want string }{
		{"", "simplecloud-connection", "simplecloud-connection"},
		{"", "simplecloud-command", "simplecloud-command"},
		{"/configs/connection/", "simplecloud-connection", "/configs/connection/"},
		{"/configs/connection/", "simplecloud-command", "/configs/simplecloud-command"},
	} {
		t.Setenv(folderVariable, test.variable)
		if got := NewFolder(test.name, defaultFiles, logr.Discard()).Path; got != test.want {
			t.Errorf("%+v: got %s", test, got)
		}
	}
}

func TestInstallKeepsExistingFiles(t *testing.T) {
	folder := &Folder{Path: filepath.Join(t.TempDir(), "nested"), defaults: defaultFiles, log: logr.Discard()}
	var got struct{ Version int }
	if err := folder.Load("config.yml", &got); err != nil || got.Version != 1 {
		t.Fatalf("a missing file must use the default: %+v %v", got, err)
	}
	folder.Install()
	if _, err := os.Stat(filepath.Join(folder.Path, "icons", "icon.png")); err != nil {
		t.Fatal(err)
	}
	write(t, folder, "version: 5")
	folder.Install()
	if err := folder.Load("config.yml", &got); err != nil || got.Version != 5 {
		t.Fatalf("got %+v %v", got, err)
	}
}

func TestFilesOfTheFolderOrTheDefaults(t *testing.T) {
	folder := &Folder{Path: t.TempDir(), defaults: defaultFiles, log: logr.Discard()}
	has := func(name string) bool {
		files, err := folder.Files("icons")
		if err != nil {
			t.Fatal(err)
		}
		_, err = fs.Stat(files, name)
		return err == nil
	}
	if !has("icon.png") {
		t.Error("a missing folder must use the default one")
	}
	if err := os.Mkdir(filepath.Join(folder.Path, "icons"), 0o755); err != nil {
		t.Fatal(err)
	}
	if has("icon.png") {
		t.Error("an existing folder must not use the default files")
	}
}

func TestWatchReloadsOnceAFileIsWritten(t *testing.T) {
	folder := &Folder{Path: t.TempDir(), defaults: defaultFiles, log: logr.Discard()}
	folder.Install()
	synctest.Test(t, func(t *testing.T) {
		var reloads atomic.Int32
		folder.Watch(t.Context(), func() { reloads.Add(1) })
		expect := func(after time.Duration, want int32) {
			t.Helper()
			time.Sleep(after)
			synctest.Wait()
			if got := reloads.Load(); got != want {
				t.Fatalf("got %d reloads, want %d", got, want)
			}
		}
		expect(10*time.Second, 0)
		if err := os.WriteFile(filepath.Join(folder.Path, "notes.txt"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		expect(10*time.Second, 0)
		write(t, folder, "version: 10")
		expect(3*time.Second, 0)
		write(t, folder, "version: 100")
		expect(2*time.Second, 0)
		expect(2*time.Second, 1)
		expect(10*time.Second, 1)
		if err := os.Remove(filepath.Join(folder.Path, "config.yml")); err != nil {
			t.Fatal(err)
		}
		expect(5*time.Second, 2)
	})
}

func write(t *testing.T, folder *Folder, contents string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(folder.Path, "config.yml"), []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}
