package proxyessentials

import (
	"context"
	"slices"
	"sync/atomic"
	"time"

	"github.com/go-logr/logr"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/cloud"
	"go.minekube.com/gate/pkg/edition/java/proxy"
)

// idleInterval is how often the config is checked while there is nothing to update.
const idleInterval = time.Second

// playerCount counts the players of all proxies that belong together.
type playerCount struct {
	gate     *proxy.Proxy
	cloud    *cloud.Connection
	network  *network
	settings *atomic.Pointer[settings]
	log      logr.Logger

	// others are the players on other servers than this proxy.
	others atomic.Int64
	max    atomic.Int64

	// missing are the groups of the config that don't exist. They are only logged once.
	missing map[string]bool
}

func (p *playerCount) online() int { return p.gate.PlayerCount() + int(p.others.Load()) }

func (p *playerCount) maxPlayers() int {
	if counted := p.max.Load(); counted > 0 {
		return int(counted)
	}
	return p.gate.Config().Status.ShowMaxPlayers
}

func (p *playerCount) run(ctx context.Context) {
	p.missing = map[string]bool{}
	p.update(ctx)
	for {
		ticks := p.settings.Load().config.PlayerCount.UpdateTime
		interval := time.Duration(ticks) * tick
		if ticks <= 0 {
			interval = idleInterval
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
		if ticks > 0 {
			p.update(ctx)
		}
	}
}

func (p *playerCount) update(ctx context.Context) {
	config := p.settings.Load().config.PlayerCount
	if !config.Enabled {
		p.others.Store(0)
		p.max.Store(0)
		return
	}
	own, ok := p.network.server(cloud.ServerID())
	if !p.network.isLoaded() || !ok {
		return
	}
	others, maxPlayers := p.count(own, config)
	if config.Network {
		online, err := cloud.Result(p.cloud.Players.OnlineCount(ctx))
		if err != nil {
			p.log.Error(err, "could not count the players of the network, showing the last known count")
			return
		}
		others = max(0, int(online)-p.gate.PlayerCount())
	}
	p.others.Store(int64(others))
	p.max.Store(int64(maxPlayers))
}

// count returns the players on the other servers that count, and the max players of all of them.
func (p *playerCount) count(own cloud.Server, config PlayerCount) (others, maxPlayers int) {
	names := config.AdditionalGroups
	if own.GroupName != "" {
		names = append([]string{own.GroupName}, names...)
	} else {
		maxPlayers = int(own.MaxPlayers)
	}
	counted := map[string]bool{}
	for _, name := range names {
		if group := p.group(name); group != nil && !counted[name] {
			counted[name] = true
			maxPlayers += group.maxPlayers
		}
	}
	for _, server := range p.network.allServers() {
		additional := server.PersistentServerName != "" &&
			slices.Contains(config.AdditionalPersistentServers, server.PersistentServerName)
		if additional {
			maxPlayers += int(server.MaxPlayers)
		}
		if server.ID != own.ID && (additional || counted[server.GroupName]) {
			others += int(server.PlayerCount)
		}
	}
	return others, maxPlayers
}

func (p *playerCount) group(name string) *groupInfo {
	group := p.network.group(name)
	if group == nil && !p.missing[name] {
		p.log.Info("a group doesn't exist, so its players aren't counted", "group", name)
	}
	p.missing[name] = group == nil
	return group
}
