package connection

import (
	"strings"
	"testing"

	"github.com/go-logr/logr"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/cloud"
)

// fakeRegistry has one address for each name and counts the changes.
type fakeRegistry struct {
	addresses      map[string]string
	changes        int
	beforeRegister func(name string)
}

func (r *fakeRegistry) register(name, address string, _ int) {
	if r.beforeRegister != nil {
		r.beforeRegister(name)
	}
	r.addresses[strings.ToLower(name)] = address
	r.changes++
}

func (r *fakeRegistry) unregister(name string) {
	delete(r.addresses, strings.ToLower(name))
	r.changes++
}

func newTestRegistrations() (*registrations, *fakeRegistry) {
	registry := &fakeRegistry{addresses: map[string]string{}}
	return newRegistrations(registry, logr.Discard()), registry
}

// named is a server that has its ID as address.
func named(id, name string) registration {
	return registration{name: name, server: cloud.Server{ID: id, IP: id, Port: 25565}}
}

func TestRegistrations(t *testing.T) {
	type names map[string]string
	for name, test := range map[string]struct {
		change    func(*registrations)
		addresses map[string]string
		names     names
	}{
		"a server": {
			func(r *registrations) { r.register(named("a", "lobby-1")) },
			names{"lobby-1": "a"}, names{"a": "lobby-1"},
		},
		"the last server is removed": {
			func(r *registrations) { r.register(named("a", "lobby-1")); r.unregister("a") },
			names{}, names{},
		},
		"a new server replaces the old one": {
			func(r *registrations) { r.register(named("a", "lobby-1")); r.register(named("b", "Lobby-1")) },
			names{"lobby-1": "b"}, names{"b": "Lobby-1"},
		},
		"the replaced server is removed": {
			func(r *registrations) {
				r.register(named("a", "lobby-1"))
				r.register(named("b", "Lobby-1"))
				r.unregister("a")
			},
			names{"lobby-1": "b"}, names{"b": "Lobby-1"},
		},
		"the replaced server takes over": {
			func(r *registrations) {
				r.register(named("a", "lobby-1"))
				r.register(named("b", "lobby-1"))
				r.unregister("b")
			},
			names{"lobby-1": "a"}, names{"a": "lobby-1"},
		},
		"the replaced server takes over with its latest address": {
			func(r *registrations) {
				r.register(named("a", "lobby-1"))
				r.register(named("b", "lobby-1"))
				moved := named("a", "lobby-1")
				moved.server.IP = "moved"
				r.register(moved)
				r.unregister("b")
			},
			names{"lobby-1": "moved"}, names{"a": "lobby-1"},
		},
		"the replaced server registers again": {
			func(r *registrations) {
				r.register(named("a", "lobby-1"))
				r.register(named("b", "lobby-1"))
				r.register(named("a", "lobby-1"))
			},
			names{"lobby-1": "b"}, names{"b": "lobby-1"},
		},
		"a new name": {
			func(r *registrations) { r.register(named("a", "lobby-1")); r.register(named("a", "hub-1")) },
			names{"hub-1": "a"}, names{"a": "hub-1"},
		},
		"a new name of another server": {
			func(r *registrations) {
				r.register(named("a", "lobby-1"))
				r.register(named("b", "hub-1"))
				r.register(named("a", "hub-1"))
			},
			names{"hub-1": "a"}, names{"a": "hub-1"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			registrations, registry := newTestRegistrations()
			test.change(registrations)
			if len(registry.addresses) != len(test.addresses) {
				t.Errorf("got the servers %v, want %v", registry.addresses, test.addresses)
			}
			for name, address := range test.addresses {
				if registry.addresses[name] != address {
					t.Errorf("got the servers %v, want %v", registry.addresses, test.addresses)
				}
			}
			for _, id := range []string{"a", "b"} {
				if got, ok := registrations.nameOf(id); got != test.names[id] || ok != (got != "") {
					t.Errorf("got the name %q for %s, want %q", got, id, test.names[id])
				}
			}
		})
	}
}

func TestRegistrationsLeaveTheProxyAlone(t *testing.T) {
	registrations, registry := newTestRegistrations()
	registrations.register(named("a", "lobby-1"))
	registrations.register(named("b", "lobby-1"))
	before := registry.changes
	registrations.register(named("a", "lobby-1"))
	registrations.unregister("a")
	if registry.changes != before {
		t.Error("changes of a replaced server must not change the proxy")
	}
	registrations.register(named("b", "Lobby-1"))
	if registry.changes != before+1 {
		t.Error("a name that differs only in case needs exactly one change")
	}
}

func TestNameIsKnownOnlyAfterTheProxyHasTheServer(t *testing.T) {
	registrations, registry := newTestRegistrations()
	registrations.register(named("a", "lobby-1"))
	registrations.register(named("b", "lobby-1"))
	registry.beforeRegister = func(string) {
		if _, ok := registrations.nameOf("a"); ok {
			t.Error("the successor is known too early")
		}
	}
	registrations.unregister("b")
	registry.beforeRegister = func(string) {
		if _, ok := registrations.nameOf("a"); !ok {
			t.Error("the name must stay known while the server registers again")
		}
	}
	registrations.register(named("a", "lobby-1"))
}

func TestServerName(t *testing.T) {
	config := RegistrationConfig{
		ServerNamePattern: "<group>-<numerical_id>-<region_code>", PersistentServerNamePattern: "<red><name>/<id>",
	}
	group := cloud.Server{
		ID: "id", GroupName: "lobby", NumericalID: 3,
		BaseProperties: map[string]any{"Region.Code": "us"}, Properties: map[string]any{"Region.Code": "<b>eu"},
	}
	if got := serverName(group, config); got != "lobby-3-<b>eu" {
		t.Errorf("got %q", got)
	}
	if got := serverName(cloud.Server{ID: "id", PersistentServerName: "build"}, config); got != "build/id" {
		t.Errorf("got %q", got)
	}
}
