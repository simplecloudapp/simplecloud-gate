package proxyessentials

import (
	"sync/atomic"
	"testing"

	"github.com/go-logr/logr"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/cloud"
)

const testProxyID = "proxy-1"

// testApplication is a proxy in a network with two proxies, two lobbies and a persistent server.
func testApplication(t *testing.T) *application {
	t.Helper()
	t.Setenv("SIMPLECLOUD_UNIQUE_ID", testProxyID)
	connection := &cloud.Connection{}
	settings := &atomic.Pointer[settings]{}
	settings.Store(newTestSettings())
	network := &network{cloud: connection, log: logr.Discard(), loaded: true}
	network.reset()
	for _, group := range []*groupInfo{
		{id: "g1", name: "proxy", maxPlayers: 100},
		{id: "g2", name: "lobby", maxPlayers: 50, properties: map[string]any{joinStateProperty: "maintenance"}},
	} {
		network.groups[group.id] = group
	}
	network.persistentServers["p1"] = &groupInfo{id: "p1", name: "build", properties: map[string]any{joinStateProperty: "staff"}}
	for _, server := range []cloud.Server{
		{ID: testProxyID, GroupName: "proxy", NumericalID: 1, PlayerCount: 7},
		{ID: "proxy-2", GroupName: "proxy", NumericalID: 2, PlayerCount: 20},
		{ID: "lobby-1", GroupName: "lobby", NumericalID: 1, PlayerCount: 3},
		{ID: "lobby-2", GroupName: "lobby", NumericalID: 2, PlayerCount: 4, Properties: map[string]any{joinStateProperty: "own"}},
		{ID: "build", PersistentServerName: "build", PlayerCount: 5, MaxPlayers: 30},
	} {
		network.servers[server.ID] = server
	}
	joinStates := &joinStates{cloud: connection, network: network, settings: settings, log: logr.Discard()}
	return &application{
		cloud: connection, log: logr.Discard(), settings: settings, network: network, joinStates: joinStates,
		layouts:     &layouts{cloud: connection, joinStates: joinStates, settings: settings, log: logr.Discard()},
		playerCount: &playerCount{network: network, settings: settings, log: logr.Discard(), missing: map[string]bool{}},
	}
}

func newTestSettings() *settings {
	return &settings{
		config: &Config{
			InitialState: "public", InitialLayout: "public",
			Joinstates: []JoinState{
				{Name: "public"},
				{Name: "maintenance", ForcedMotdLayout: "maintenance"},
			},
			ExternalServerJoinstates: map[string]string{"External": "maintenance"},
			Domains: []DomainRoute{
				{Domain: "lobby.example.com", Target: "lobby", Rules: []DomainRule{{State: "maintenance", Layout: "lobby"}}},
				{Domain: "build.example.com", Target: "build", Rules: []DomainRule{{State: "maintenance", Layout: "lobby"}}},
				{Domain: "missing.example.com", Target: "missing"},
			},
		},
		layouts: map[string]*Layout{"public": {}, "maintenance": {}, "lobby": {}, "event": {}},
	}
}

func TestJoinStateOfServer(t *testing.T) {
	app := testApplication(t)
	for server, want := range map[string]string{
		"proxy-2":  "public",
		"lobby-1":  "maintenance",
		"lobby-2":  "own",
		"build":    "staff",
		"external": "maintenance",
		"unknown":  "public",
	} {
		if got := app.joinStates.ofServer(server); got != want {
			t.Errorf("%s: got %q, want %q", server, got, want)
		}
	}
	app.cloud.SetServerNames(func(serverID string) (string, bool) { return "hub", serverID == "lobby-1" })
	if got := app.joinStates.ofServer("hub"); got != "maintenance" {
		t.Errorf("a server with another name on this proxy: got %q", got)
	}
	app.network.loaded = false
	if got := app.joinStates.ofServer("lobby-1"); got != "" {
		t.Errorf("before the servers are loaded: got %q", got)
	}
}

func TestLayoutName(t *testing.T) {
	for name, test := range map[string]struct {
		domain, state, own string
		want               string
	}{
		"initial":                             {want: "public"},
		"own":                                 {own: "event", want: "event"},
		"own that doesn't exist":              {own: "missing", want: "public"},
		"forced by the join state":            {own: "event", state: "maintenance", want: "maintenance"},
		"rule of the domain":                  {domain: "LOBBY.example.com", own: "event", want: "lobby"},
		"domain without a rule for the state": {domain: "build.example.com", own: "event", want: "public"},
		"domain without a target":             {domain: "missing.example.com", own: "event", want: "event"},
		"unknown domain":                      {domain: "example.com", state: "maintenance", want: "maintenance"},
	} {
		app := testApplication(t)
		if test.state != "" {
			app.joinStates.own.Store(&test.state)
		}
		app.layouts.set(test.own)
		if got := app.layouts.name(test.domain); got != test.want {
			t.Errorf("%s: got %q, want %q", name, got, test.want)
		}
	}
}

func TestPlayerCount(t *testing.T) {
	for name, test := range map[string]struct {
		config             PlayerCount
		others, maxPlayers int
	}{
		"own group":       {PlayerCount{}, 20, 100},
		"another group":   {PlayerCount{AdditionalGroups: []string{"lobby", "missing", "lobby", "proxy"}}, 27, 150},
		"another server":  {PlayerCount{AdditionalPersistentServers: []string{"build", "missing"}}, 25, 130},
		"unknown servers": {PlayerCount{AdditionalGroups: []string{""}, AdditionalPersistentServers: []string{""}}, 20, 100},
	} {
		app := testApplication(t)
		own, _ := app.network.server(testProxyID)
		others, maxPlayers := app.playerCount.count(own, test.config)
		if others != test.others || maxPlayers != test.maxPlayers {
			t.Errorf("%s: got %d of %d players, want %d of %d", name, others, maxPlayers, test.others, test.maxPlayers)
		}
	}
}

func TestIsFull(t *testing.T) {
	app := testApplication(t)
	for maxPlayers, want := range map[int]bool{0: false, 26: true, 27: true, 28: false} {
		app.network.groups["g1"].maxPlayers = maxPlayers
		if got := app.isFull(); got != want {
			t.Errorf("27 of %d players: got %v", maxPlayers, got)
		}
	}
	app.network.servers[testProxyID] = cloud.Server{ID: testProxyID, PersistentServerName: "proxy", PlayerCount: 5, MaxPlayers: 5}
	if !app.isFull() {
		t.Error("a full persistent server isn't full")
	}
}
