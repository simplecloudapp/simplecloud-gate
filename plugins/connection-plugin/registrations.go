package connection

import (
	"strings"
	"sync"

	"github.com/go-logr/logr"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/cloud"
)

// registration is a server of SimpleCloud with the name that it has on this proxy.
type registration struct {
	name   string
	server cloud.Server
}

// registry is where the proxy keeps its servers. It compares names ignoring the case.
type registry interface {
	register(name, address string, port int)
	unregister(name string)
}

// registrations are the servers of SimpleCloud on this proxy.
//
// Several servers can have the same name, for example while a new server replaces an old one. Then the proxy has the
// one that came last, which is the holder of the name. When it is gone, another server with the name takes over.
type registrations struct {
	registry registry
	log      logr.Logger
	servers  map[string]registration
	holders  map[string]string
	// names has the names of the holders by their server ID. It can be read at any time.
	names sync.Map
}

func newRegistrations(registry registry, log logr.Logger) *registrations {
	return &registrations{
		registry: registry, log: log, servers: map[string]registration{}, holders: map[string]string{},
	}
}

func (r *registrations) nameOf(serverID string) (string, bool) {
	name, ok := r.names.Load(serverID)
	if !ok {
		return "", false
	}
	return name.(string), true
}

func (r *registrations) register(added registration) {
	id := added.server.ID
	previous, known := r.servers[id]
	r.servers[id] = added
	if known && !strings.EqualFold(previous.name, added.name) {
		r.log.Info("a server has a new name", "server", id, "old", previous.name, "new", added.name)
		r.release(previous)
		known = false
	}
	holder, held := r.holders[strings.ToLower(added.name)]
	if known && held && holder != id {
		// A replaced server doesn't take its name back.
		return
	}
	r.hold(added)
}

func (r *registrations) unregister(serverID string) {
	removed, known := r.servers[serverID]
	if !known {
		return
	}
	delete(r.servers, serverID)
	r.log.Info("removing a server", "server", serverID, "name", removed.name)
	r.release(removed)
}

func (r *registrations) hold(server registration) {
	id, key := server.server.ID, strings.ToLower(server.name)
	if holder, held := r.holders[key]; held && holder != id {
		r.log.Info("a server replaces another one with the same name", "server", id, "old", holder, "name", server.name)
		r.names.Delete(holder)
	} else if !held {
		r.log.Info("adding a server", "server", id, "name", server.name)
	}
	r.registry.register(server.name, server.server.IP, int(server.server.Port))
	r.holders[key] = id
	r.names.Store(id, server.name)
}

// release takes the name away from the server. If another server has the same name, that one takes over.
func (r *registrations) release(server registration) {
	id, key := server.server.ID, strings.ToLower(server.name)
	if r.holders[key] != id {
		return
	}
	delete(r.holders, key)
	r.names.Delete(id)
	for _, other := range r.servers {
		if other.server.ID != id && strings.EqualFold(other.name, server.name) {
			r.hold(other)
			return
		}
	}
	r.registry.unregister(server.name)
}
