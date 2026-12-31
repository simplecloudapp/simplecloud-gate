package proxyessentials

import (
	"context"
	"strings"
	"time"

	"go.minekube.com/gate/pkg/edition/java/proxy"
)

func (a *application) updateTabLists(ctx context.Context) {
	for {
		ticks := shortestUpdateTime(a.settings.Load().config.Tablist)
		interval := time.Duration(ticks) * tick
		if ticks == 0 {
			interval = idleInterval
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
		if ticks == 0 {
			continue
		}
		for _, player := range a.gate.Players() {
			a.updateTabList(player)
		}
	}
}

// shortestUpdateTime returns 0 if no tab list changes on its own.
func shortestUpdateTime(groups []TabListGroup) int64 {
	var shortest int64
	for _, group := range groups {
		if group.UpdateTime > 0 && (shortest == 0 || group.UpdateTime < shortest) {
			shortest = group.UpdateTime
		}
	}
	return shortest
}

func (a *application) updateTabList(player proxy.Player) {
	connection := player.CurrentServer()
	if connection == nil {
		return
	}
	server := connection.Server().ServerInfo().Name()
	group := tabListGroupFor(a.settings.Load().config.Tablist, server)
	if group == nil || len(group.Layout) == 0 {
		return
	}
	entry := group.Layout[entryAt(time.Now(), group.UpdateTime, len(group.Layout))]
	placeholders := a.placeholders(server, player.Ping())
	if err := player.TabList().SetHeaderFooter(
		a.textWith(placeholders, entry.Header), a.textWith(placeholders, entry.Footer),
	); err != nil {
		a.log.V(1).Info("could not update a tab list", "player", player.Username(), "error", err.Error())
	}
}

// tabListGroupFor returns nil if the server has no tab list. A group with a matcher isn't found by its name.
func tabListGroupFor(groups []TabListGroup, server string) *TabListGroup {
	rules := []func(group TabListGroup) bool{
		func(group TabListGroup) bool {
			return group.ServerNameMatcher != nil && group.ServerNameMatcher.Matches(server)
		},
		named(func(name string) bool { return strings.EqualFold(name, server) }),
		named(func(name string) bool { return strings.HasPrefix(strings.ToLower(server), strings.ToLower(name)) }),
		named(func(name string) bool { return name == "*" }),
		named(func(name string) bool { return strings.EqualFold(name, "global") }),
	}
	for _, applies := range rules {
		for i := range groups {
			if applies(groups[i]) {
				return &groups[i]
			}
		}
	}
	return nil
}

func named(applies func(name string) bool) func(TabListGroup) bool {
	return func(group TabListGroup) bool { return group.ServerNameMatcher == nil && applies(group.Name) }
}
