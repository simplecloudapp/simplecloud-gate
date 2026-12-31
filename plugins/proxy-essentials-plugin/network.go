package proxyessentials

import (
	"context"
	"errors"
	"maps"
	"sync"
	"time"

	"github.com/go-logr/logr"
	cloudapi "github.com/simplecloudapp/cloud-api/go"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/cloud"
)

const networkReloadInterval = 30 * time.Second

// network is the last known state of all servers and groups. It answers without a request to the controller.
type network struct {
	cloud *cloud.Connection
	log   logr.Logger

	mu     sync.RWMutex
	loaded bool
	// All are stored by their ID.
	servers           map[string]cloud.Server
	groups            map[string]*groupInfo
	persistentServers map[string]*groupInfo
}

// groupInfo is a group or a persistent server.
type groupInfo struct {
	id         string
	name       string
	maxPlayers int
	properties map[string]any
}

func infoOfGroup(group *cloudapi.Group) *groupInfo {
	return &groupInfo{
		id: group.GetServerGroupId(), name: group.GetName(),
		maxPlayers: int(group.GetMaxPlayers()), properties: cloud.Properties(group.Properties),
	}
}

func infoOfPersistentServer(server *cloudapi.PersistentServer) *groupInfo {
	return &groupInfo{
		id: server.GetPersistentServerId(), name: server.GetName(),
		maxPlayers: int(server.GetMaxPlayers()), properties: cloud.Properties(server.Properties),
	}
}

// start loads everything in the background and keeps it up to date. It calls groupUpdated after a group changed.
func (n *network) start(ctx context.Context, groupUpdated func(*groupInfo)) error {
	refreshGroup := func(id string) *groupInfo {
		group, err := cloud.Result(n.cloud.Groups.GetByID(ctx, id))
		if err != nil {
			n.log.Error(err, "could not load a changed group", "id", id)
			return nil
		}
		info := infoOfGroup(group)
		n.change(func() { n.groups[id] = info })
		return info
	}
	refreshPersistentServer := func(id string) {
		server, err := cloud.Result(n.cloud.PersistentServers.GetByID(ctx, id))
		if err != nil {
			n.log.Error(err, "could not load a changed persistent server", "id", id)
			return
		}
		n.change(func() { n.persistentServers[id] = infoOfPersistentServer(server) })
	}
	events := n.cloud.Events
	if err := errors.Join(
		n.cloud.OnServerEvent(n.onServerEvent),
		cloud.Subscribed(events.OnGroupCreated(func(event *cloudapi.ServerGroupCreatedEvent) {
			refreshGroup(event.GetServerGroupId())
		})),
		cloud.Subscribed(events.OnGroupUpdated(func(event *cloudapi.ServerGroupUpdatedEvent) {
			if group := refreshGroup(event.GetServerGroupId()); group != nil {
				groupUpdated(group)
			}
		})),
		cloud.Subscribed(events.OnGroupDeleted(func(event *cloudapi.ServerGroupDeletedEvent) {
			n.change(func() { delete(n.groups, event.GetServerGroupId()) })
		})),
		cloud.Subscribed(events.OnPersistentServerCreated(func(event *cloudapi.PersistentServerCreatedEvent) {
			refreshPersistentServer(event.GetPersistentServerId())
		})),
		cloud.Subscribed(events.OnPersistentServerUpdated(func(event *cloudapi.PersistentServerUpdatedEvent) {
			refreshPersistentServer(event.GetPersistentServerId())
		})),
		cloud.Subscribed(events.OnPersistentServerDeleted(func(event *cloudapi.PersistentServerDeletedEvent) {
			n.change(func() { delete(n.persistentServers, event.GetPersistentServerId()) })
		})),
	); err != nil {
		return err
	}
	go n.run(ctx)
	return nil
}

func (n *network) run(ctx context.Context) {
	for {
		if err := n.load(ctx); err != nil {
			n.log.Error(err, "could not load the servers and groups, using the last known ones")
		}
		interval := retryInterval
		if n.isLoaded() {
			interval = networkReloadInterval
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

func (n *network) load(ctx context.Context) error {
	groups, err := cloud.Result(n.cloud.Groups.List(ctx, nil))
	if err != nil {
		return err
	}
	persistentServers, err := cloud.Result(n.cloud.PersistentServers.List(ctx, nil))
	if err != nil {
		return err
	}
	servers, err := n.cloud.ListRunningServers(ctx, "")
	if err != nil {
		return err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.reset()
	for i := range groups {
		info := infoOfGroup(&groups[i])
		n.groups[info.id] = info
	}
	for i := range persistentServers {
		info := infoOfPersistentServer(&persistentServers[i])
		n.persistentServers[info.id] = info
	}
	for _, server := range servers {
		n.servers[server.ID] = server
	}
	n.loaded = true
	return nil
}

func (n *network) reset() {
	n.servers = map[string]cloud.Server{}
	n.groups = map[string]*groupInfo{}
	n.persistentServers = map[string]*groupInfo{}
}

// change changes the maps.
func (n *network) change(change func()) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.servers == nil {
		n.reset()
	}
	change()
}

func (n *network) onServerEvent(event cloud.ServerEvent) {
	n.change(func() {
		if event.Gone || event.Server.State == cloud.StateStopped {
			delete(n.servers, event.Server.ID)
		} else {
			n.servers[event.Server.ID] = event.Server
		}
	})
}

func (n *network) isLoaded() bool {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.loaded
}

func (n *network) server(id string) (server cloud.Server, ok bool) {
	n.mu.RLock()
	defer n.mu.RUnlock()
	server, ok = n.servers[id]
	return server, ok
}

func (n *network) allServers() []cloud.Server {
	n.mu.RLock()
	defer n.mu.RUnlock()
	servers := make([]cloud.Server, 0, len(n.servers))
	for server := range maps.Values(n.servers) {
		servers = append(servers, server)
	}
	return servers
}

func (n *network) serversOfGroup(name string) []cloud.Server {
	var servers []cloud.Server
	for _, server := range n.allServers() {
		if server.GroupName == name {
			servers = append(servers, server)
		}
	}
	return servers
}

// group returns nil if there is no group with the name.
func (n *network) group(name string) *groupInfo {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return findByName(n.groups, name)
}

// persistentServer returns nil if there is no persistent server with the name.
func (n *network) persistentServer(name string) *groupInfo {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return findByName(n.persistentServers, name)
}

func findByName(infos map[string]*groupInfo, name string) *groupInfo {
	for _, info := range infos {
		if info.name == name {
			return info
		}
	}
	return nil
}
