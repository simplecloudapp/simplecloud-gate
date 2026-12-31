package connection

import (
	"maps"
	"slices"
	"testing"

	"github.com/go-logr/logr"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/cloud"
)

func newTestRegisterer(config RegistrationConfig) (*registerer, *fakeRegistry) {
	registrations, registry := newTestRegistrations()
	return &registerer{
		config: func() RegistrationConfig { return config }, log: logr.Discard(),
		registrations: registrations, stopping: map[string]bool{},
	}, registry
}

func lobby(state string) cloud.Server {
	return cloud.Server{
		ID: "a", Type: cloud.TypeServer, State: state, GroupName: "lobby", NumericalID: 1, IP: "10.0.0.1", Port: 25565,
	}
}

func TestServerEvents(t *testing.T) {
	changed := func(server cloud.Server, oldState string) cloud.ServerEvent {
		return cloud.ServerEvent{Server: server, OldState: oldState}
	}
	available := changed(lobby(cloud.StateAvailable), "STARTING")
	proxy := lobby(cloud.StateAvailable)
	proxy.Type = cloud.TypeProxy
	withoutPort := lobby(cloud.StateAvailable)
	withoutPort.Port = 0
	standalone := lobby(cloud.StateAvailable)
	standalone.BlueprintConfigurator = "standalone"
	renamed := lobby(cloud.StateIngame)
	renamed.Properties = map[string]any{"map": "castle"}

	for name, test := range map[string]struct {
		events   []cloud.ServerEvent
		names    []string
		stopping []string
	}{
		"available":      {events: []cloud.ServerEvent{available}, names: []string{"lobby-1"}},
		"starting":       {events: []cloud.ServerEvent{changed(lobby("STARTING"), "QUEUED")}},
		"only started":   {events: []cloud.ServerEvent{changed(lobby(cloud.StateAvailable), "")}},
		"proxy":          {events: []cloud.ServerEvent{changed(proxy, "STARTING")}},
		"without a port": {events: []cloud.ServerEvent{changed(withoutPort, "STARTING")}},
		"standalone":     {events: []cloud.ServerEvent{changed(standalone, "STARTING")}},
		"gone":           {events: []cloud.ServerEvent{available, {Server: lobby(cloud.StateStopped), Gone: true}}},
		"new name while it runs": {
			events: []cloud.ServerEvent{available, changed(renamed, "")}, names: []string{"castle"},
		},
		"stopping": {
			events: []cloud.ServerEvent{available, changed(lobby(cloud.StateStopping), cloud.StateAvailable)},
			names:  []string{"lobby-1"}, stopping: []string{"lobby-1"},
		},
		"available again": {
			events: []cloud.ServerEvent{
				available, changed(lobby(cloud.StateStopping), cloud.StateAvailable),
				changed(lobby(cloud.StateAvailable), cloud.StateStopping),
			},
			names: []string{"lobby-1"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			pattern := "<group>-<numerical_id>"
			registerer, registry := newTestRegisterer(RegistrationConfig{ServerNamePattern: pattern})
			for i, event := range test.events {
				if event.Server.Properties != nil {
					registerer.config = func() RegistrationConfig { return RegistrationConfig{ServerNamePattern: "<map>"} }
				}
				registerer.onEvent(test.events[i])
			}
			if got := slices.Collect(maps.Keys(registry.addresses)); !slices.Equal(got, test.names) {
				t.Errorf("got the servers %v, want %v", got, test.names)
			}
			if got := slices.Collect(maps.Keys(registerer.stoppingNames())); !slices.Equal(got, test.stopping) {
				t.Errorf("got the stopping servers %v, want %v", got, test.stopping)
			}
		})
	}
}

func TestIgnoredGroups(t *testing.T) {
	registerer, registry := newTestRegisterer(RegistrationConfig{ServerNamePattern: "<group>"})
	registerer.register(lobby(cloud.StateAvailable))
	registerer.config = func() RegistrationConfig {
		return RegistrationConfig{ServerNamePattern: "<group>", IgnoreServerGroupsAndPersistentServers: []string{"LOBBY"}}
	}
	registerer.applyConfig()
	if len(registry.addresses) != 0 {
		t.Errorf("an ignored group is still registered: %v", registry.addresses)
	}
}
