package proxyessentials

import (
	"net"
	"net/netip"
	"strings"

	"github.com/robinbraemer/event"
	"go.minekube.com/gate/pkg/edition/java/lite"
	"go.minekube.com/gate/pkg/edition/java/ping"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/edition/java/proxy"
	"go.minekube.com/gate/pkg/util/netutil"
	"go.minekube.com/gate/pkg/util/uuid"
)

const (
	// loginPriority rejects players before other plugins do something with them.
	loginPriority = 100
	// switchPriority checks the server that other plugins chose.
	switchPriority = -100
)

func (a *application) registerListeners() {
	event.Subscribe(a.gate.Event(), loginPriority, a.onLogin)
	event.Subscribe(a.gate.Event(), switchPriority, a.onServerSwitch)
	event.Subscribe(a.gate.Event(), 0, func(e *proxy.ServerPostConnectEvent) { a.updateTabList(e.Player()) })
	event.Subscribe(a.gate.Event(), 0, a.onPing)
}

func (a *application) onLogin(e *proxy.LoginEvent) {
	if kick, allowed := a.checkJoin(e.Player()); !allowed {
		e.Deny(a.playerText(kick, unknownServer, e.Player()))
	}
}

func (a *application) onServerSwitch(e *proxy.ServerPreConnectEvent) {
	if !e.Allowed() || e.Server() == nil {
		return
	}
	player, server := e.Player(), e.Server().ServerInfo().Name()
	kick, allowed := a.checkSwitch(player, server)
	if allowed {
		return
	}
	text := a.playerText(kick, server, player)
	e.Deny()
	if player.CurrentServer() == nil {
		player.Disconnect(text)
		return
	}
	// It only fails if the player has just left.
	_ = player.SendMessage(text)
}

func (a *application) onPing(e *proxy.PingEvent) {
	settings, answer := a.settings.Load(), e.Ping()
	domain := ""
	if host := e.Connection().VirtualHost(); host != nil {
		domain = lite.ClearVirtualHost(netutil.Host(host))
	}
	name := a.layouts.name(domain)
	layout := settings.layout(name)
	if entry := a.layouts.motd(name, layout.Motd); entry != nil {
		answer.Description = a.motdText(entry)
	}
	if layout.ServerIcon.Enabled {
		if icon := settings.icons.get(layout.ServerIcon.File); icon != "" {
			answer.Favicon = icon
		}
	}
	if layout.Version.Name.Enabled {
		// Clients only show the name if they have another version. It must be close to theirs, because Gate chooses the
		// colors of the description by it.
		answer.Version = ping.Version{Protocol: e.Connection().Protocol() - 1, Name: legacyText(a.text(layout.Version.Name.Text))}
	}
	if !mayBeFromSimpleCloud(e.Connection()) {
		a.showPlayers(layout, answer)
	}
}

func (a *application) showPlayers(layout *Layout, answer *ping.ServerPing) {
	if answer.Players == nil {
		answer.Players = &ping.Players{}
	}
	online := a.playerCount.online()
	answer.Players.Online = online
	if maxPlayers, ok := layout.Version.Slots.maxPlayers(online, a.playerCount.maxPlayers()); ok {
		answer.Players.Max = maxPlayers
	}
	if !layout.PlayerList.Enabled || len(layout.PlayerList.PlayerList) == 0 {
		return
	}
	answer.Players.Sample = nil
	for _, line := range layout.PlayerList.PlayerList {
		answer.Players.Sample = append(answer.Players.Sample, ping.SamplePlayer{
			Name: legacyText(a.text(line)), ID: uuid.New(),
		})
	}
}

// mayBeFromSimpleCloud reports whether SimpleCloud could have sent the ping to ask for the players of this proxy. It must
// not get those of the other proxies too: it would store them as players of this proxy, and the others would count them
// again.
//
// SimpleCloud's start wrapper pings from the same machine. If the proxy runs in a container, the ping can come from the
// container network or the IP of the machine. The wrapper always sends the protocol of Minecraft 1.7.2 and an IP as the
// host. Old clients and some website tools send the same. If their connection comes from such an address too, they only
// get the players of this proxy.
func mayBeFromSimpleCloud(connection proxy.Inbound) bool {
	if isLocal(connection.RemoteAddr()) {
		return true
	}
	if connection.Protocol() != version.Minecraft_1_7_2.Protocol || connection.VirtualHost() == nil {
		return false
	}
	// Gate writes the host and the port without brackets around an IPv6 address.
	target := connection.VirtualHost().String()
	portStart := strings.LastIndexByte(target, ':')
	if portStart < 0 {
		return false
	}
	host, err := netip.ParseAddr(target[:portStart])
	if err != nil {
		return false
	}
	source, err := netip.ParseAddr(netutil.Host(connection.RemoteAddr()))
	if err != nil {
		return false
	}
	return source.IsPrivate() || source == host
}

// isLocal reports whether the address belongs to this machine.
func isLocal(address net.Addr) bool {
	parsed, err := netip.ParseAddr(netutil.Host(address))
	if err != nil {
		return false
	}
	parsed = parsed.Unmap()
	if parsed.IsLoopback() {
		return true
	}
	interfaces, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, own := range interfaces {
		if prefix, err := netip.ParsePrefix(own.String()); err == nil && prefix.Addr().Unmap() == parsed.WithZone("") {
			return true
		}
	}
	return false
}
