// Package command adds /cloud, with which players manage groups, servers and players.
package command

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"sync/atomic"

	"github.com/go-logr/logr"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/cloud"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/config"
	"go.minekube.com/gate/pkg/edition/java/proxy"
)

const (
	configVersion = 1
	messagesFile  = "messages.yml"
)

var Plugin = proxy.Plugin{
	Name: "SimpleCloud Command",
	Init: initialize,
}

//go:embed defaults
var embedded embed.FS

type application struct {
	cloud    *cloud.Connection
	log      logr.Logger
	folder   *config.Folder
	messages atomic.Pointer[MessageConfig]
}

func initialize(ctx context.Context, gate *proxy.Proxy) error {
	log := logr.FromContextOrDiscard(ctx).WithName("simplecloud-command")
	defaults, err := fs.Sub(embedded, "defaults")
	if err != nil {
		return err
	}
	app := &application{log: log, folder: config.NewFolder("simplecloud-command", defaults, log)}
	app.folder.Install()
	if err := app.load(); err != nil {
		return err
	}
	if app.cloud, err = cloud.Connect(ctx, gate); err != nil {
		return err
	}
	gate.Command().RegisterWithAliases(app.rootCommand(), "sc", "simplecloud")
	app.folder.Watch(ctx, func() {
		if err := app.load(); err != nil {
			log.Error(err, "could not reload the messages, the old ones stay in use")
		}
	})
	log.Info("SimpleCloud Command is ready")
	return nil
}

func (a *application) load() error {
	messages := &MessageConfig{}
	if err := a.folder.Load(messagesFile, messages); err != nil {
		return err
	}
	if messages.Version != configVersion {
		return fmt.Errorf("%s has version %d, but only version %d is supported", messagesFile, messages.Version, configVersion)
	}
	a.messages.Store(messages)
	return nil
}
