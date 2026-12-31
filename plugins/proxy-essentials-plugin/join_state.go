package proxyessentials

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/go-logr/logr"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/cloud"
)

// joinStateProperty has the join state of a group or server in SimpleCloud, so that all proxies know it.
const joinStateProperty = "joinstate"

// joinStates knows the join states of this proxy and of the other servers.
type joinStates struct {
	cloud    *cloud.Connection
	network  *network
	settings *atomic.Pointer[settings]
	log      logr.Logger

	// own is the join state of this proxy, or nil until it is loaded.
	own atomic.Pointer[string]

	mu      sync.Mutex
	groupID string
	// groupState is the last known join state of this proxy's group.
	groupState string
}

// textProperty returns "" if the property isn't set or blank.
func textProperty(properties map[string]any, name string) string {
	text := cloud.PropertyText(properties[name])
	if strings.TrimSpace(text) == "" {
		return ""
	}
	return text
}

func (j *joinStates) initial() string { return j.settings.Load().config.InitialState }

// of returns the join state in the properties of a group or server.
func (j *joinStates) of(properties map[string]any) string {
	if state := textProperty(properties, joinStateProperty); state != "" {
		return state
	}
	return j.initial()
}

// ofProxy returns the join state of this proxy.
func (j *joinStates) ofProxy() string {
	if own := j.own.Load(); own != nil {
		return *own
	}
	return j.initial()
}

// ofTarget returns the join state of a group or persistent server, or "" if there is none with the name.
func (j *joinStates) ofTarget(name string) string {
	if group := j.network.group(name); group != nil {
		return j.of(group.properties)
	}
	if server := j.network.persistentServer(name); server != nil {
		return j.of(server.properties)
	}
	return ""
}

// ofServer returns the join state of a server on this proxy, or "" if the servers aren't loaded yet.
func (j *joinStates) ofServer(name string) string {
	if cloud.ServerID() == "" {
		return j.initial()
	}
	if !j.network.isLoaded() {
		return ""
	}
	for _, server := range j.network.allServers() {
		if j.nameOf(server) != name {
			continue
		}
		if state := textProperty(server.Properties, joinStateProperty); state != "" {
			return state
		}
		base := j.network.persistentServer(server.PersistentServerName)
		if server.GroupName != "" {
			base = j.network.group(server.GroupName)
		}
		if base == nil {
			return j.initial()
		}
		return j.of(base.properties)
	}
	for external, state := range j.settings.Load().config.ExternalServerJoinstates {
		if strings.EqualFold(external, name) {
			return state
		}
	}
	return j.initial()
}

// nameOf returns the name that the server has on this proxy.
func (j *joinStates) nameOf(server cloud.Server) string {
	if name, ok := j.cloud.ServerName(server.ID); ok {
		return name
	}
	if name := server.Name(); name != "" {
		return name
	}
	return server.ID
}

// load asks the controller for the join state of this proxy.
func (j *joinStates) load(ctx context.Context) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	server, err := j.cloud.CurrentServer(ctx)
	if err != nil {
		return err
	}
	if err := j.set(ctx, server); err != nil {
		return err
	}
	if server.GroupName == "" {
		return nil
	}
	group, err := cloud.Result(j.cloud.Groups.GetByName(ctx, server.GroupName))
	if err != nil {
		return err
	}
	state := j.of(cloud.Properties(group.Properties))
	if j.groupID == "" {
		j.groupID, j.groupState = server.GroupID, state
		return nil
	}
	// The group may have changed while there was no connection.
	return j.changeGroupState(ctx, state)
}

// update follows a change of this proxy in SimpleCloud.
func (j *joinStates) update(ctx context.Context, server cloud.Server) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if err := j.set(ctx, server); err != nil {
		j.log.Error(err, "could not give this proxy its default join state")
	}
}

// set uses the join state of the server. A server without one gets that of its group or persistent server.
func (j *joinStates) set(ctx context.Context, server cloud.Server) error {
	state := textProperty(server.Properties, joinStateProperty)
	if state == "" {
		var err error
		if state, err = j.defaultState(ctx, server); err != nil {
			return err
		}
		if err := setServerProperty(ctx, j.cloud, server.ID, joinStateProperty, state); err != nil {
			return err
		}
	}
	if previous := j.own.Swap(&state); previous != nil && *previous != state {
		j.log.Info("the join state changed", "state", state)
	}
	return nil
}

func (j *joinStates) defaultState(ctx context.Context, server cloud.Server) (string, error) {
	switch {
	case server.GroupName != "":
		group, err := cloud.Result(j.cloud.Groups.GetByName(ctx, server.GroupName))
		if err != nil {
			return "", err
		}
		return j.of(cloud.Properties(group.Properties)), nil
	case server.PersistentServerName != "":
		persistent, err := cloud.Result(j.cloud.PersistentServers.GetByName(ctx, server.PersistentServerName))
		if err != nil {
			return "", err
		}
		return j.of(cloud.Properties(persistent.Properties)), nil
	default:
		return j.initial(), nil
	}
}

// followGroup follows a change of the group in SimpleCloud.
func (j *joinStates) followGroup(ctx context.Context, group *groupInfo) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if group.id != j.groupID {
		return
	}
	if err := j.changeGroupState(ctx, j.of(group.properties)); err != nil {
		j.log.Error(err, "could not follow the join state of the group", "group", group.name)
	}
}

// changeGroupState gives this proxy the new join state of its group, unless the proxy had another one than the group.
func (j *joinStates) changeGroupState(ctx context.Context, state string) error {
	if state != j.groupState && j.groupState == j.ofProxy() {
		if err := setServerProperty(ctx, j.cloud, cloud.ServerID(), joinStateProperty, state); err != nil {
			return err
		}
	}
	j.groupState = state
	return nil
}
