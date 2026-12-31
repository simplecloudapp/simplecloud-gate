package connection

import (
	"context"
	"fmt"
	"maps"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-logr/logr"
	cloudapi "github.com/simplecloudapp/cloud-api/go"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/cloud"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/minimessage"
	"go.minekube.com/gate/pkg/edition/java/proto/util"
	"go.minekube.com/gate/pkg/edition/java/proxy"
	"go.minekube.com/gate/pkg/util/netutil"
)

const (
	connectionCheckInterval = time.Second
	syncRetryInterval       = 10 * time.Second
	// standaloneConfigurator is the configurator of servers that players can't join.
	standaloneConfigurator = "standalone"
)

// registerer keeps the servers on this proxy the same as those in SimpleCloud.
type registerer struct {
	cloud  *cloud.Connection
	config func() RegistrationConfig
	log    logr.Logger
	// reloaded says that the config changed.
	reloaded chan struct{}

	mu            sync.Mutex
	registrations *registrations
	stopping      map[string]bool
	// changed has the servers that changed since the servers are being loaded, or is nil. What is loaded may be older.
	changed map[string]bool
}

func newRegisterer(connection *cloud.Connection, gate *proxy.Proxy, config func() RegistrationConfig, log logr.Logger) *registerer {
	return &registerer{
		cloud: connection, config: config, log: log, reloaded: make(chan struct{}, 1),
		registrations: newRegistrations(gateRegistry{gate, log}, log), stopping: map[string]bool{},
	}
}

func (r *registerer) start(ctx context.Context) error {
	r.cloud.SetServerNames(r.registrations.nameOf)
	if err := r.cloud.OnServerEvent(r.onEvent); err != nil {
		return err
	}
	go r.run(ctx)
	return nil
}

// run loads the servers whenever the connection to SimpleCloud is new, because events could have been missed.
func (r *registerer) run(ctx context.Context) {
	ticker := time.NewTicker(connectionCheckInterval)
	defer ticker.Stop()
	var loaded uint64
	var retry time.Time
	for {
		if session := r.cloud.Session(); session != 0 && session != loaded && !time.Now().Before(retry) {
			if err := r.sync(ctx); err != nil {
				r.log.Error(err, "could not load the servers, trying again")
				retry = time.Now().Add(syncRetryInterval)
			} else {
				loaded = session
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-r.reloaded:
			r.applyConfig()
			loaded, retry = 0, time.Time{}
		}
	}
}

// reload applies a changed config in the background.
func (r *registerer) reload() {
	select {
	case r.reloaded <- struct{}{}:
	default:
	}
}

func (r *registerer) applyConfig() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, registration := range slices.Collect(maps.Values(r.registrations.servers)) {
		r.register(registration.server)
	}
}

func (r *registerer) sync(ctx context.Context) error {
	r.mu.Lock()
	r.changed = map[string]bool{}
	r.mu.Unlock()
	servers, err := r.cloud.ListServers(ctx, &cloudapi.ServerQuery{
		States: []string{cloud.StateAvailable, cloud.StateIngame},
		Types:  []string{cloud.TypeServer},
	})
	r.mu.Lock()
	defer r.mu.Unlock()
	changed := r.changed
	r.changed = nil
	if err != nil {
		return err
	}
	r.replace(servers, changed)
	r.log.Info("loaded the servers", "count", len(servers))
	return nil
}

// replace makes the loaded servers the only ones. It leaves out those that changed while they were loaded.
func (r *registerer) replace(servers []cloud.Server, changed map[string]bool) {
	running := map[string]bool{}
	for _, server := range servers {
		running[server.ID] = true
	}
	for id := range maps.Clone(r.registrations.servers) {
		if !running[id] && !changed[id] {
			r.unregister(id)
		}
	}
	for _, server := range servers {
		if !changed[server.ID] {
			r.register(server)
		}
	}
}

func (r *registerer) onEvent(event cloud.ServerEvent) {
	r.mu.Lock()
	defer r.mu.Unlock()
	server := event.Server
	if server.State == cloud.StateStopped {
		r.markChanged(server.ID)
		r.unregister(server.ID)
		return
	}
	if event.OldState == "" {
		// Only the name of a server that is already here can change.
		known, ok := r.registrations.servers[server.ID]
		if ok && known.name != serverName(server, r.config()) {
			r.markChanged(server.ID)
			r.register(server)
		}
		return
	}
	if server.Type != cloud.TypeServer {
		return
	}
	if server.Stopping() {
		r.stopping[server.ID] = true
	}
	if server.State == cloud.StateAvailable && event.OldState != cloud.StateAvailable {
		delete(r.stopping, server.ID)
		r.markChanged(server.ID)
		r.register(server)
	}
}

func (r *registerer) markChanged(serverID string) {
	if r.changed != nil {
		r.changed[serverID] = true
	}
}

func (r *registerer) register(server cloud.Server) {
	config := r.config()
	if server.BlueprintConfigurator == standaloneConfigurator || config.ignores(server.BaseName()) {
		r.unregister(server.ID)
		return
	}
	if server.BaseName() == "" || server.IP == "" || server.Port == 0 {
		r.log.Info("skipping a server without a name, IP or port", "server", server.ID)
		return
	}
	r.registrations.register(registration{name: serverName(server, config), server: server})
}

func (r *registerer) unregister(serverID string) {
	delete(r.stopping, serverID)
	r.registrations.unregister(serverID)
}

// stoppingNames returns the names of the servers that are stopping.
func (r *registerer) stoppingNames() map[string]bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	names := map[string]bool{}
	for id := range r.stopping {
		if registration, ok := r.registrations.servers[id]; ok {
			names[registration.name] = true
		}
	}
	return names
}

var invalidPlaceholderCharacters = regexp.MustCompile(`[^a-z0-9_]`)

// serverName returns the name of the server on this proxy.
func serverName(server cloud.Server, config RegistrationConfig) string {
	pattern := config.ServerNamePattern
	if server.GroupName == "" {
		pattern = config.PersistentServerNamePattern
	}
	tags := []minimessage.Resolver{
		minimessage.Unparsed("group", server.BaseName()),
		minimessage.Unparsed("name", server.BaseName()),
		minimessage.Unparsed("numerical_id", strconv.Itoa(int(server.NumericalID))),
		minimessage.Unparsed("id", server.ID),
	}
	for key, value := range server.AllProperties() {
		name := invalidPlaceholderCharacters.ReplaceAllString(strings.ToLower(key), "_")
		tags = append(tags, minimessage.Unparsed(name, cloud.PropertyText(value)))
	}
	component, err := minimessage.Deserialize(pattern, tags...)
	if err != nil {
		return pattern
	}
	name, err := util.MarshalPlain(component)
	if err != nil {
		return pattern
	}
	return name
}

// gateRegistry changes the servers of the proxy.
type gateRegistry struct {
	gate *proxy.Proxy
	log  logr.Logger
}

func (g gateRegistry) register(name, address string, port int) {
	parsed, err := netutil.Parse(net.JoinHostPort(address, fmt.Sprint(port)), "tcp")
	if err != nil {
		g.log.Error(err, "could not add a server, because its address is invalid", "name", name)
		return
	}
	info := proxy.NewServerInfo(name, parsed)
	if existing := g.gate.Server(name); existing != nil {
		if proxy.ServerInfoEqual(existing.ServerInfo(), info) {
			// A new registration would forget which players are on the server.
			return
		}
		g.gate.Unregister(existing.ServerInfo())
	}
	if _, err := g.gate.Register(info); err != nil {
		g.log.Error(err, "could not add a server", "name", name)
	}
}

func (g gateRegistry) unregister(name string) {
	if existing := g.gate.Server(name); existing != nil {
		g.gate.Unregister(existing.ServerInfo())
	}
}
