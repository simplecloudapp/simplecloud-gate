package proxyessentials

import (
	"os"
	"path/filepath"

	"github.com/go-logr/logr"
)

// legacyFolders are the names that the folder had in the first versions for other proxies.
var legacyFolders = []string{"proxy-essentials-velocity", "proxy-essentials-bungeecord"}

// migrateLegacyFolder moves the folder of an old version to the current name, unless there already are files.
func migrateLegacyFolder(folder string, log logr.Logger) {
	legacy := legacyFolder(filepath.Dir(folder))
	if legacy == "" {
		return
	}
	log = log.WithValues("old", legacy, "new", folder)
	if files, err := os.ReadDir(folder); err == nil && len(files) > 0 {
		log.Info("the old folder isn't used anymore, move your configs to the new one and remove it from your template")
		return
	}
	if err := moveFolder(legacy, folder); err != nil {
		log.Error(err, "could not move the old folder, so the default configs are used")
		return
	}
	log.Info("moved the configs from the old folder to the new one, rename the folder in your template as well")
}

// legacyFolder returns "" if there is none.
func legacyFolder(parent string) string {
	for _, name := range legacyFolders {
		path := filepath.Join(parent, name)
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			return path
		}
	}
	return ""
}

func moveFolder(from, to string) error {
	// Remove only deletes empty folders.
	if err := os.Remove(to); err != nil && !os.IsNotExist(err) {
		return err
	}
	if os.Rename(from, to) == nil {
		return nil
	}
	// It can't be renamed if it is a mount.
	if err := os.CopyFS(to, os.DirFS(from)); err != nil {
		return err
	}
	// If this fails, the next start tells the owner about the old folder.
	_ = os.RemoveAll(from)
	return nil
}
