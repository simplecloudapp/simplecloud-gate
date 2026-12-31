package proxyessentials

import (
	"strings"

	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/cloud"
	"go.minekube.com/gate/pkg/edition/java/proxy"
)

// checkJoin decides whether the player can join the proxy. If they can't, kick is the text to show, which can be empty.
func (a *application) checkJoin(player proxy.Player) (kick string, allowed bool) {
	settings := a.settings.Load()
	if settings.config.Whitelist.contains(player.Username(), player.ID()) {
		return "", true
	}
	state := a.joinStates.ofProxy()
	if kick, allowed = a.checkJoinState(settings, player, state, "this proxy"); !allowed {
		return kick, false
	}
	if a.isFull() && !player.HasPermission(settings.config.joinState(state).Permission.Full) {
		return settings.messages.Kick.NetworkFull, false
	}
	return "", true
}

// checkSwitch decides whether the player can join the server. If they can't, kick is the text to show, which can be
// empty.
func (a *application) checkSwitch(player proxy.Player, server string) (kick string, allowed bool) {
	settings := a.settings.Load()
	if settings.config.Whitelist.contains(player.Username(), player.ID()) {
		return "", true
	}
	state := a.joinStates.ofServer(server)
	if state == "" {
		a.log.Info("the join states of the servers aren't loaded yet, so a player can't join",
			"player", player.Username(), "server", server)
		return settings.messages.Kick.NoJoinState, false
	}
	return a.checkJoinState(settings, player, state, server)
}

func (a *application) checkJoinState(settings *settings, player proxy.Player, name, target string) (kick string, allowed bool) {
	state := settings.config.joinState(name)
	if state == nil {
		a.log.Error(nil, "a join state isn't in config.yml, so nobody can join until it is added or changed", "state", name)
		return settings.messages.Kick.NoJoinState, false
	}
	permission := state.Permission.Join
	if strings.TrimSpace(permission) != "" && !player.HasPermission(permission) {
		a.log.Info("a player doesn't have the permission to join",
			"player", player.Username(), "permission", permission, "target", target)
		return settings.messages.Kick.NoPermission, false
	}
	return "", true
}

// isFull reports whether this proxy and the others of its group have as many players as the group allows.
func (a *application) isFull() bool {
	own, ok := a.network.server(cloud.ServerID())
	if !ok {
		return false
	}
	online, maxPlayers := int(own.PlayerCount), int(own.MaxPlayers)
	if own.GroupName != "" {
		online, maxPlayers = 0, 0
		if group := a.network.group(own.GroupName); group != nil {
			maxPlayers = group.maxPlayers
		}
		for _, server := range a.network.serversOfGroup(own.GroupName) {
			online += int(server.PlayerCount)
		}
	}
	return maxPlayers > 0 && online >= maxPlayers
}
