package connection

import (
	"cmp"
	"os"
	"slices"
	"strings"
)

// server is what the resolver needs to know about a server on this proxy.
type server struct {
	name     string
	players  int
	stopping bool
}

// traveler is a player who is about to be sent to a server.
type traveler struct {
	// host is the address that the player joined with.
	host string
	// from is the server the player comes from, or "" if they join the network.
	from          string
	hasPermission func(permission string) bool
}

// resolver decides which server a player is sent to.
type resolver struct {
	config  ConnectionConfig
	servers []server
}

// joinTarget returns the server for a player who joins the network, or nil if there is none.
func (r resolver) joinTarget(player traveler) *server {
	if target := r.routeTarget(player); target != nil {
		return target
	}
	if !r.config.NetworkJoinTargets.Enabled {
		return nil
	}
	return r.leastPopulatedOf(r.config.NetworkJoinTargets.TargetConnections, player, nil)
}

// fallbackTarget returns the server for a player who was kicked from a server, or nil if there is none.
func (r resolver) fallbackTarget(player traveler, refused []string) *server {
	var targets []Target
	for _, target := range r.config.Fallback.TargetConnections {
		if r.allowsFrom(target, player.from) {
			targets = append(targets, target)
		}
	}
	return r.leastPopulatedOf(targets, player, refused)
}

// commandTarget returns the server for a player who used a command, or nil if there is none.
func (r resolver) commandTarget(player traveler, targets []Target) (target *server, alreadyThere bool) {
	for _, target := range byPriority(targets) {
		connection := findConnection(target.Name, r.config.Connections)
		if connection == nil || !r.allowsFrom(target, player.from) || !connection.accepts(player) {
			continue
		}
		if player.from != "" && r.contains(connection, player.from) {
			return nil, true
		}
		if server := r.leastPopulated(connection, nil); server != nil {
			return server, false
		}
	}
	return nil, false
}

func (r resolver) routeTarget(player traveler) *server {
	for _, route := range r.config.Address.Routes {
		if !strings.EqualFold(route.Subdomain, player.host) {
			continue
		}
		connection := findConnection(route.TargetConnection, r.config.Connections)
		if connection == nil || !connection.accepts(player) {
			return nil
		}
		return r.leastPopulated(connection, nil)
	}
	return nil
}

func (r resolver) leastPopulatedOf(targets []Target, player traveler, refused []string) *server {
	for _, target := range byPriority(targets) {
		connection := findConnection(target.Name, r.config.Connections)
		if connection == nil || !connection.accepts(player) {
			continue
		}
		if server := r.leastPopulated(connection, refused); server != nil {
			return server
		}
	}
	return nil
}

func (r resolver) leastPopulated(connection *ConnectionEntry, refused []string) *server {
	var best *server
	for i := range r.servers {
		server := &r.servers[i]
		if server.stopping || !connection.ServerNameMatcher.Matches(server.name) || containsFold(refused, server.name) {
			continue
		}
		if best == nil || server.players < best.players {
			best = server
		}
	}
	return best
}

func (r resolver) allowsFrom(target Target, from string) bool {
	if from == "" || len(target.From) == 0 {
		return true
	}
	return slices.ContainsFunc(target.From, func(name string) bool {
		connection := findConnection(name, r.config.Connections)
		return connection != nil && r.contains(connection, from)
	})
}

// contains reports whether the server is on this proxy and belongs to the connection.
func (r resolver) contains(connection *ConnectionEntry, name string) bool {
	return slices.ContainsFunc(r.servers, func(server server) bool {
		return strings.EqualFold(server.name, name) && connection.ServerNameMatcher.Matches(server.name)
	})
}

// accepts reports whether the player passes the rules of the connection.
func (c *ConnectionEntry) accepts(player traveler) bool {
	return !slices.ContainsFunc(c.Rules, func(rule Rule) bool { return !rule.accepts(player) })
}

func (r Rule) accepts(player traveler) bool {
	if r.BypassPermission != "" && player.hasPermission(r.BypassPermission) {
		return true
	}
	if r.Type == RuleEnv {
		return r.Operation.Matches(os.Getenv(r.Name), r.Value) != r.Negate
	}
	required := r.Value == "" || strings.EqualFold(r.Value, "true")
	return player.hasPermission(r.Name) == required
}

func findConnection(name string, connections []ConnectionEntry) *ConnectionEntry {
	for i := range connections {
		if strings.EqualFold(connections[i].Name, name) {
			return &connections[i]
		}
	}
	return nil
}

func byPriority(targets []Target) []Target {
	return slices.SortedStableFunc(slices.Values(targets), func(a, b Target) int {
		return cmp.Compare(b.Priority, a.Priority)
	})
}

func containsFold(names []string, name string) bool {
	return slices.ContainsFunc(names, func(other string) bool { return strings.EqualFold(other, name) })
}
