// Package proxyessentials decides who can join, and shows the server list and the tab list.
package proxyessentials

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"sync/atomic"
	"time"

	"github.com/go-logr/logr"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/cloud"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/config"
	"go.minekube.com/gate/pkg/edition/java/proxy"
)

const (
	folderName    = "simplecloud-proxy-essentials"
	configVersion = 2
	// tick is the unit of the times in the configs.
	tick = 50 * time.Millisecond
	// retryInterval is the time until something is loaded again that couldn't be loaded.
	retryInterval = 5 * time.Second
)

var Plugin = proxy.Plugin{
	Name: "SimpleCloud Proxy Essentials",
	Init: initialize,
}

//go:embed defaults
var embedded embed.FS

type application struct {
	gate     *proxy.Proxy
	cloud    *cloud.Connection
	log      logr.Logger
	folder   *config.Folder
	settings *atomic.Pointer[settings]

	network     *network
	joinStates  *joinStates
	layouts     *layouts
	playerCount *playerCount
}

// settings are the loaded files.
type settings struct {
	config   *Config
	messages *MessageConfig
	layouts  map[string]*Layout
	icons    *serverIcons
}

func initialize(ctx context.Context, gate *proxy.Proxy) error {
	log := logr.FromContextOrDiscard(ctx).WithName(folderName)
	defaults, err := fs.Sub(embedded, "defaults")
	if err != nil {
		return err
	}
	folder := config.NewFolder(folderName, defaults, log)
	migrateLegacyFolder(folder.Path, log)
	folder.Install()

	app := &application{gate: gate, log: log, folder: folder, settings: &atomic.Pointer[settings]{}}
	if err := app.load(); err != nil {
		return err
	}
	if app.cloud, err = cloud.Connect(ctx, gate); err != nil {
		return err
	}
	app.network = &network{cloud: app.cloud, log: log}
	app.joinStates = &joinStates{cloud: app.cloud, network: app.network, settings: app.settings, log: log}
	app.layouts = &layouts{cloud: app.cloud, joinStates: app.joinStates, settings: app.settings, log: log}
	app.playerCount = &playerCount{gate: gate, cloud: app.cloud, network: app.network, settings: app.settings, log: log}

	app.registerListeners()
	gate.Command().Register(app.rootCommand())
	folder.Watch(ctx, func() {
		if err := app.load(); err != nil {
			log.Error(err, "could not reload the configs, the old ones stay in use")
		}
	})
	go app.updateTabLists(ctx)
	if cloud.ServerID() != "" {
		if err := app.follow(ctx); err != nil {
			return err
		}
	}
	log.Info("SimpleCloud Proxy Essentials is ready")
	return nil
}

func (a *application) load() error {
	loaded := &settings{config: &Config{}, messages: &MessageConfig{}}
	if err := a.folder.Load("config.yml", loaded.config); err != nil {
		return err
	}
	if err := a.folder.Load("messages.yml", loaded.messages); err != nil {
		return err
	}
	for file, version := range map[string]int{"config.yml": loaded.config.Version, "messages.yml": loaded.messages.Version} {
		if version != configVersion {
			return fmt.Errorf("%s has version %d, but only version %d is supported", file, version, configVersion)
		}
	}
	files, err := a.folder.Files("layout")
	if err != nil {
		return err
	}
	loaded.layouts = loadLayouts(files, a.log)
	icons, err := a.folder.Files("layout/server-icons")
	if err != nil {
		return err
	}
	loaded.icons = newServerIcons(icons, a.log)
	a.settings.Store(loaded)
	return nil
}

// follow keeps what this proxy knows about SimpleCloud up to date.
func (a *application) follow(ctx context.Context) error {
	if err := a.network.start(ctx, func(group *groupInfo) { a.joinStates.followGroup(ctx, group) }); err != nil {
		return err
	}
	if err := a.cloud.OnServerEvent(func(event cloud.ServerEvent) {
		if event.Server.ID == cloud.ServerID() && event.Server.State != cloud.StateStopped {
			a.joinStates.update(ctx, event.Server)
			a.layouts.update(event.Server)
		}
	}); err != nil {
		return err
	}
	go a.playerCount.run(ctx)
	go a.followOwnServer(ctx)
	return nil
}

// followOwnServer loads the join state and the layout of this proxy, and again after each new connection to
// SimpleCloud, because events could have been missed.
func (a *application) followOwnServer(ctx context.Context) {
	ticker := time.NewTicker(retryInterval)
	defer ticker.Stop()
	loaded := false
	var session uint64
	for {
		if current := a.cloud.Session(); !loaded || current != 0 && current != session {
			err := a.loadOwnServer(ctx)
			if err != nil {
				a.log.Error(err, "could not load the join state and the layout of this proxy, using the last known ones and trying again")
			}
			loaded, session = err == nil, current
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a *application) loadOwnServer(ctx context.Context) error {
	if err := a.joinStates.load(ctx); err != nil {
		return err
	}
	return a.layouts.load(ctx)
}
