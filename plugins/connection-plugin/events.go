package connection

import (
	"slices"
	"strings"
	"sync"

	"github.com/robinbraemer/event"
	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/gate/pkg/edition/java/lite"
	"go.minekube.com/gate/pkg/edition/java/proxy"
	"go.minekube.com/gate/pkg/util/netutil"
	"go.minekube.com/gate/pkg/util/uuid"
)

// kickPriority lets this plugin decide before the others where a kicked player goes.
const kickPriority = 1000

func (a *application) registerListeners() {
	events := a.gate.Event()
	event.Subscribe(events, 0, a.onChooseInitialServer)
	event.Subscribe(events, kickPriority, a.onKickedFromServer)
	event.Subscribe(events, 0, func(e *proxy.ServerPostConnectEvent) { a.kicks.clear(e.Player().ID()) })
	event.Subscribe(events, 0, func(e *proxy.DisconnectEvent) { a.kicks.clear(e.Player().ID()) })
}

func (a *application) onChooseInitialServer(e *proxy.PlayerChooseInitialServerEvent) {
	configs := a.configs.Load()
	if target := a.resolver(configs).joinTarget(travelerOf(e.Player())); target != nil {
		e.SetInitialServer(a.gate.Server(target.name))
		return
	}
	if !configs.connection.NetworkJoinTargets.Enabled {
		return
	}
	e.SetInitialServer(nil)
	e.Player().Disconnect(configs.messages.Text(configs.messages.Kick.NoTargetConnection))
}

func (a *application) onKickedFromServer(e *proxy.KickedFromServerEvent) {
	configs := a.configs.Load()
	onServer := e.Player().CurrentServer() != nil
	if !configs.connection.Fallback.Enabled || (e.KickedDuringServerConnect() && onServer) {
		return
	}
	player := travelerOf(e.Player())
	player.from = e.Server().ServerInfo().Name()
	refused := a.kicks.record(e.Player().ID(), player.from)
	if target := a.resolver(configs).fallbackTarget(player, refused); target != nil {
		if server := a.gate.Server(target.name); server != nil {
			e.SetResult(&proxy.RedirectPlayerKickResult{Server: server})
			return
		}
	}
	e.SetResult(&proxy.DisconnectPlayerKickResult{Reason: disconnectReason(e, configs, onServer)})
}

// disconnectReason returns the reason of the last server to players who never got onto the network.
func disconnectReason(e *proxy.KickedFromServerEvent, configs *configs, onServer bool) component.Component {
	if reason := e.OriginalReason(); reason != nil && !onServer {
		return reason
	}
	return configs.messages.Text(configs.messages.Kick.NoFallbackServers)
}

// resolver returns a resolver for the servers that are on the proxy right now.
func (a *application) resolver(configs *configs) resolver {
	var stopping map[string]bool
	if a.registerer != nil {
		stopping = a.registerer.stoppingNames()
	}
	var servers []server
	for _, registered := range a.gate.Servers() {
		name := registered.ServerInfo().Name()
		servers = append(servers, server{name: name, players: registered.Players().Len(), stopping: stopping[name]})
	}
	// Gate has no order, so without one the choice between equally full servers would be random.
	slices.SortFunc(servers, func(a, b server) int { return strings.Compare(a.name, b.name) })
	return resolver{config: configs.connection, servers: servers}
}

func travelerOf(player proxy.Player) traveler {
	traveler := traveler{hasPermission: player.HasPermission}
	if host := player.VirtualHost(); host != nil {
		traveler.host = lite.ClearVirtualHost(netutil.Host(host))
	}
	if current := player.CurrentServer(); current != nil {
		traveler.from = current.Server().ServerInfo().Name()
	}
	return traveler
}

// kickedServers remembers which servers players were kicked from since they were last on one, so that they aren't sent
// there again.
type kickedServers struct {
	mu       sync.Mutex
	byPlayer map[uuid.UUID][]string
}

// record returns all servers that the player was kicked from.
func (k *kickedServers) record(player uuid.UUID, server string) []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.byPlayer == nil {
		k.byPlayer = map[uuid.UUID][]string{}
	}
	k.byPlayer[player] = append(k.byPlayer[player], server)
	return k.byPlayer[player]
}

func (k *kickedServers) clear(player uuid.UUID) {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.byPlayer, player)
}
