package proxyessentials

import (
	"strings"

	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/cloud"
	"go.minekube.com/gate/pkg/edition/java/proxy"
)

// checkJoin returns why the player can't join the proxy, or "" if they can.
func (a *application) checkJoin(player proxy.Player) (denied string) {
	settings := a.settings.Load()
	if settings.config.Whitelist.contains(player.Username(), player.ID()) {
		return ""
	}
	state, denied := a.checkJoinState(settings, player, a.joinStates.ofProxy(), "this proxy")
	if denied == "" && a.isFull() && !player.HasPermission(state.Permission.Full) {
		return settings.messages.Kick.NetworkFull
	}
	return denied
}

// checkSwitch returns why the player can't join the server, or "" if they can.
func (a *application) checkSwitch(player proxy.Player, server string) (denied string) {
	settings := a.settings.Load()
	if settings.config.Whitelist.contains(player.Username(), player.ID()) {
		return ""
	}
	state := a.joinStates.ofServer(server)
	if state == "" {
		a.log.Info("the join states of the servers aren't loaded yet, so a player can't join",
			"player", player.Username(), "server", server)
		return settings.messages.Kick.NoJoinState
	}
	_, denied = a.checkJoinState(settings, player, state, server)
	return denied
}

func (a *application) checkJoinState(settings *settings, player proxy.Player, name, target string) (state *JoinState, denied string) {
	state = settings.config.joinState(name)
	if state == nil {
		a.log.Error(nil, "a join state isn't in config.yml, so nobody can join until it is added or changed", "state", name)
		return nil, settings.messages.Kick.NoJoinState
	}
	permission := state.Permission.Join
	if strings.TrimSpace(permission) != "" && !player.HasPermission(permission) {
		a.log.Info("a player doesn't have the permission to join",
			"player", player.Username(), "permission", permission, "target", target)
		return state, settings.messages.Kick.NoPermission
	}
	return state, ""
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
