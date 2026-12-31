// Package connection registers the servers of SimpleCloud on the proxy and decides which one players are sent to.
package connection

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/go-logr/logr"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/cloud"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/config"
	"go.minekube.com/gate/pkg/edition/java/proxy"
)

var Plugin = proxy.Plugin{
	Name: "SimpleCloud Connection",
	Init: initialize,
}

// ServerName returns the name that a server of SimpleCloud has on this proxy, or false if it isn't registered.
func ServerName(gate *proxy.Proxy, serverID string) (name string, ok bool) {
	return cloud.ServerName(gate, serverID)
}

type application struct {
	gate    *proxy.Proxy
	log     logr.Logger
	folder  *config.Folder
	configs atomic.Pointer[configs]
	kicks   kickedServers
	// registerer is nil if registration was disabled at the start.
	registerer *registerer

	reloading         sync.Mutex
	additionalServers []AdditionalServer
}

func initialize(ctx context.Context, gate *proxy.Proxy) error {
	log := logr.FromContextOrDiscard(ctx).WithName("simplecloud-connection")
	app := &application{gate: gate, log: log, folder: config.NewFolder("simplecloud-connection", defaultFiles(), log)}
	app.folder.Install()
	loaded, err := loadConfigs(app.folder)
	if err != nil {
		return err
	}
	app.use(loaded)

	connection, err := cloud.Connect(ctx, gate)
	if err != nil {
		return err
	}
	if loaded.connection.Registration.Enabled {
		for _, server := range gate.Servers() {
			gate.Unregister(server.ServerInfo())
		}
		app.registerer = newRegisterer(connection, gate, app.registration, log)
		app.replaceAdditionalServers(loaded.connection.Registration.AdditionalServers)
		if err := app.registerer.start(ctx); err != nil {
			return err
		}
	}
	app.registerListeners()
	app.registerCommands()
	app.folder.Watch(ctx, func() {
		if err := app.reload(); err != nil {
			log.Error(err, "could not reload the configs, the old ones stay in use")
		}
	})
	log.Info("SimpleCloud Connection is ready")
	return nil
}

func (a *application) registration() RegistrationConfig {
	return a.configs.Load().connection.Registration
}

// use makes the configs the current ones.
func (a *application) use(loaded *configs) {
	for _, name := range loaded.undefinedConnections() {
		a.log.Info("a connection is used, but not defined in config.yml", "connection", name)
	}
	a.configs.Store(loaded)
}

func (a *application) reload() error {
	a.reloading.Lock()
	defer a.reloading.Unlock()
	loaded, err := loadConfigs(a.folder)
	if err != nil {
		return err
	}
	a.use(loaded)
	if loaded.connection.Registration.Enabled != (a.registerer != nil) {
		a.log.Info("a change of registration.enabled needs a restart")
	}
	if a.registerer != nil {
		a.replaceAdditionalServers(loaded.connection.Registration.AdditionalServers)
		a.registerer.reload()
	}
	return nil
}

func (a *application) replaceAdditionalServers(servers []AdditionalServer) {
	registry := gateRegistry{a.gate, a.log}
	for _, server := range a.additionalServers {
		if !hasServer(servers, server) {
			registry.unregister(server.Name)
		}
	}
	for _, server := range servers {
		registry.register(server.Name, server.Address, server.Port)
	}
	a.additionalServers = servers
}

func hasServer(servers []AdditionalServer, wanted AdditionalServer) bool {
	for _, server := range servers {
		if server == wanted {
			return true
		}
	}
	return false
}
