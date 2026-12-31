package cloud

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"

	controllerv2 "buf.build/gen/go/simplecloud/controller/protocolbuffers/go"
	"github.com/nats-io/nats.go"
	cloudapi "github.com/simplecloudapp/cloud-api/go"
)

// Types of servers.
const (
	TypeServer = "SERVER"
	TypeProxy  = "PROXY"
)

// States of servers.
const (
	StateAvailable = "AVAILABLE"
	StateIngame    = "INGAME"
	StateStopping  = "STOPPING"
	StateCleanup   = "CLEANUP"
	StateStopped   = "STOPPED"
)

// Server is a server of a group or a persistent server.
type Server struct {
	ID    string
	Type  string
	State string

	GroupID              string
	GroupName            string
	PersistentServerID   string
	PersistentServerName string
	NumericalID          int32

	IP                    string
	Port                  int32
	MinMemory, MaxMemory  int32
	PlayerCount           int32
	MaxPlayers            int32
	Properties            map[string]any
	BaseProperties        map[string]any
	BlueprintConfigurator string
}

// Name returns the name in SimpleCloud, such as lobby-1, or the name of the persistent server.
func (s Server) Name() string {
	switch {
	case s.PersistentServerName != "":
		return s.PersistentServerName
	case s.GroupName != "":
		return fmt.Sprintf("%s-%d", s.GroupName, s.NumericalID)
	default:
		return ""
	}
}

// BaseName returns the name of the group or the persistent server.
func (s Server) BaseName() string {
	if s.GroupName != "" {
		return s.GroupName
	}
	return s.PersistentServerName
}

// Stopping reports whether the server is stopping or already stopped.
func (s Server) Stopping() bool {
	return s.State == StateStopping || s.State == StateCleanup || s.State == StateStopped
}

// Online reports whether the server is ready for players.
func (s Server) Online() bool { return s.State == StateAvailable || s.State == StateIngame }

// Property returns the text of a property that was set on the server itself, or "".
func (s Server) Property(name string) string { return PropertyText(s.Properties[name]) }

// AllProperties returns the properties of the group or persistent server, overridden by those of the server itself.
func (s Server) AllProperties() map[string]any {
	properties := map[string]any{}
	maps.Copy(properties, s.BaseProperties)
	maps.Copy(properties, s.Properties)
	return properties
}

// PropertyText returns the text of a property's value, or "" if there is none.
func PropertyText(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

// ListServers returns the servers that the query finds. It returns all servers without a query.
func (c *Connection) ListServers(ctx context.Context, query *cloudapi.ServerQuery) ([]Server, error) {
	summaries, err := Result(c.Servers.List(ctx, query))
	if err != nil {
		return nil, err
	}
	servers := make([]Server, len(summaries))
	for i := range summaries {
		servers[i] = serverFromSummary(&summaries[i])
	}
	return servers, nil
}

// ListRunningServers returns the servers that aren't stopped, of one group or of all with "".
func (c *Connection) ListRunningServers(ctx context.Context, group string) ([]Server, error) {
	var query *cloudapi.ServerQuery
	if group != "" {
		query = &cloudapi.ServerQuery{Names: []string{group}}
	}
	servers, err := c.ListServers(ctx, query)
	if err != nil {
		return nil, err
	}
	var running []Server
	for _, server := range servers {
		if server.State != StateStopped {
			running = append(running, server)
		}
	}
	return running, nil
}

// FindServer returns the server of a group with the number.
func (c *Connection) FindServer(ctx context.Context, group string, number int32) (Server, error) {
	summary, err := Result(c.Servers.GetByNumericalID(ctx, group, number))
	if err != nil {
		return Server{}, err
	}
	return serverFromSummary(summary), nil
}

func serverFromSummary(summary *cloudapi.Server) Server {
	group, persistent := summary.GetServerGroup(), summary.GetPersistentServer()
	source := group.GetSource()
	blueprint := source.GetBlueprint()
	server := Server{
		ID:                    summary.GetServerId(),
		Type:                  strings.ToUpper(group.GetType()),
		State:                 stateName(summary.GetState()),
		GroupID:               summary.GetServerGroupId(),
		GroupName:             group.GetName(),
		PersistentServerID:    summary.GetPersistentServerId(),
		PersistentServerName:  persistent.GetName(),
		NumericalID:           summary.GetNumericalId(),
		IP:                    summary.GetIp(),
		Port:                  summary.GetPort(),
		MinMemory:             summary.GetMinMemory(),
		MaxMemory:             summary.GetMaxMemory(),
		PlayerCount:           summary.GetPlayerCount(),
		MaxPlayers:            summary.GetMaxPlayers(),
		Properties:            Properties(summary.Properties),
		BaseProperties:        Properties(group.Properties),
		BlueprintConfigurator: blueprint.GetConfigurator(),
	}
	if summary.ServerGroup == nil {
		server.Type = strings.ToUpper(persistent.GetType())
		server.BaseProperties = Properties(persistent.Properties)
	}
	return server
}

// Properties turns the properties of a group or server into plain values.
func Properties(properties map[string]*any) map[string]any {
	plain := make(map[string]any, len(properties))
	for name, value := range properties {
		if value != nil {
			plain[name] = *value
		}
	}
	return plain
}

// ServerEvent says that a server changed.
type ServerEvent struct {
	Server Server
	// OldState is the state before the event, or "" if the state didn't change.
	OldState string
	// Gone is true if the server stopped or was deleted.
	Gone bool
}

// serverEvent is what the events about servers have in common.
type serverEvent interface {
	GetServerId() string
	GetServerGroupId() string
	GetPersistentServerId() string
	GetConfig() *controllerv2.BaseServerConfig
	GetRuntimeInfo() *controllerv2.ServerRuntimeInfo
	GetGroupConfig() *controllerv2.ServerGroupConfig
	GetPersistentServerConfig() *controllerv2.PersistentServerConfig
}

// OnServerEvent calls the handler for each change of a server. It may be called at the same time for different events.
func (c *Connection) OnServerEvent(handler func(ServerEvent)) error {
	changed := func(event serverEvent, state controllerv2.ServerState) {
		handler(ServerEvent{Server: serverFromEvent(event, stateName(state.String()))})
	}
	gone := func(event serverEvent) {
		handler(ServerEvent{Server: serverFromEvent(event, StateStopped), Gone: true})
	}
	return errors.Join(
		Subscribed(c.Events.OnServerStarted(func(event *cloudapi.ServerStartedEvent) { changed(event, event.GetState()) })),
		Subscribed(c.Events.OnServerUpdated(func(event *cloudapi.ServerUpdatedEvent) {
			changed(event, event.GetRuntimeInfo().GetState())
		})),
		Subscribed(c.Events.OnServerStateChanged(func(event *cloudapi.ServerStateChangedEvent) {
			handler(ServerEvent{
				Server:   serverFromEvent(event, stateName(event.GetNewState().String())),
				OldState: stateName(event.GetOldState().String()),
			})
		})),
		Subscribed(c.Events.OnServerStopped(func(event *cloudapi.ServerStoppedEvent) { gone(event) })),
		Subscribed(c.Events.OnServerDeleted(func(event *cloudapi.ServerDeletedEvent) { gone(event) })),
	)
}

// Subscribed returns only the error of a subscription. All subscriptions last until the connection is closed.
func Subscribed(_ *nats.Subscription, err error) error { return err }

func serverFromEvent(event serverEvent, state string) Server {
	config, runtime := event.GetConfig(), event.GetRuntimeInfo()
	group := event.GetGroupConfig().GetBaseConfig()
	persistent := event.GetPersistentServerConfig().GetBaseConfig()
	base := group
	if base == nil {
		base = persistent
	}
	server := Server{
		ID:                    event.GetServerId(),
		Type:                  strings.TrimPrefix(base.GetType().String(), "SERVER_TYPE_"),
		State:                 state,
		GroupID:               event.GetServerGroupId(),
		GroupName:             group.GetName(),
		PersistentServerID:    event.GetPersistentServerId(),
		PersistentServerName:  persistent.GetName(),
		NumericalID:           runtime.GetNumericalId(),
		IP:                    runtime.GetIp(),
		Port:                  runtime.GetPort(),
		MinMemory:             config.GetMinMemory(),
		MaxMemory:             config.GetMaxMemory(),
		PlayerCount:           runtime.GetPlayerCount(),
		MaxPlayers:            runtime.GetMaxPlayers(),
		Properties:            textProperties(config.GetProperties()),
		BaseProperties:        textProperties(base.GetProperties()),
		BlueprintConfigurator: base.GetSourceConfig().GetBlueprint().GetConfigurator(),
	}
	if server.MaxPlayers == 0 {
		server.MaxPlayers = config.GetMaxPlayers()
	}
	return server
}

func stateName(state string) string {
	return strings.TrimPrefix(strings.ToUpper(state), "SERVER_STATE_")
}

func textProperties(properties map[string]string) map[string]any {
	plain := make(map[string]any, len(properties))
	for name, value := range properties {
		plain[name] = value
	}
	return plain
}
