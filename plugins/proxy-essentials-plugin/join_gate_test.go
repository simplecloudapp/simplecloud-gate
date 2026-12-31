package proxyessentials

import (
	"net"
	"slices"
	"testing"

	"go.minekube.com/gate/pkg/edition/java/proxy"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/util/netutil"
	"go.minekube.com/gate/pkg/util/uuid"
)

type fakePlayer struct {
	proxy.Player
	name        string
	permissions []string
}

func (p fakePlayer) Username() string               { return p.name }
func (p fakePlayer) ID() uuid.UUID                  { return uuid.Nil }
func (p fakePlayer) HasPermission(name string) bool { return slices.Contains(p.permissions, name) }

func TestJoinGate(t *testing.T) {
	texts := KickMessages{NoPermission: "no permission", NetworkFull: "full", NoJoinState: "no join state"}
	guest := fakePlayer{name: "Guest"}
	staff := fakePlayer{name: "Staff", permissions: []string{"join"}}
	vip := fakePlayer{name: "Vip", permissions: []string{"full"}}
	listed := fakePlayer{name: "Listed"}

	for name, test := range map[string]struct {
		player     fakePlayer
		joinState  string
		maxPlayers int
		notLoaded  bool
		// kickJoin and kickSwitch are empty if the player is allowed.
		kickJoin, kickSwitch string
	}{
		"open":                                 {player: guest, joinState: "public"},
		"without the permission":               {player: guest, joinState: "maintenance", kickJoin: "no permission", kickSwitch: "no permission"},
		"with the permission":                  {player: staff, joinState: "maintenance"},
		"unknown join state":                   {player: staff, joinState: "gone", kickJoin: "no join state", kickSwitch: "no join state"},
		"full":                                 {player: guest, joinState: "public", maxPlayers: 27, kickJoin: "full"},
		"full, with the permission":            {player: vip, joinState: "public", maxPlayers: 27},
		"full and unknown join state":          {player: vip, joinState: "gone", maxPlayers: 27, kickJoin: "no join state", kickSwitch: "no join state"},
		"whitelist":                            {player: listed, joinState: "maintenance", maxPlayers: 27},
		"whitelist, unknown state":             {player: listed, joinState: "gone"},
		"servers aren't loaded yet":            {player: guest, joinState: "public", notLoaded: true, kickSwitch: "no join state"},
		"whitelist, servers aren't loaded yet": {player: listed, joinState: "public", notLoaded: true},
	} {
		// Without a text, players must still be kept out.
		for _, texts := range []KickMessages{texts, {}} {
			app := testApplication(t)
			settings := app.settings.Load()
			settings.messages = &MessageConfig{Kick: texts}
			settings.config.Whitelist = Whitelist{Enabled: true, Players: []string{"listed"}}
			settings.config.Joinstates = []JoinState{
				{Name: "public", Permission: JoinStatePermission{Full: "full"}},
				{Name: "maintenance", Permission: JoinStatePermission{Join: "join", Full: "join"}},
			}
			app.joinStates.own.Store(&test.joinState)
			app.network.groups["g1"].maxPlayers = test.maxPlayers
			app.network.groups["g2"].properties = map[string]any{joinStateProperty: test.joinState}
			app.network.loaded = !test.notLoaded

			check := func(what, wantKick, kick string, allowed bool) {
				if allowed != (wantKick == "") {
					t.Errorf("%s, %s: got allowed %v with the texts %v", name, what, allowed, texts)
				}
				if texts.NoPermission != "" && kick != wantKick {
					t.Errorf("%s, %s: got the text %q, want %q", name, what, kick, wantKick)
				}
			}
			kick, allowed := app.checkJoin(test.player)
			check("join", test.kickJoin, kick, allowed)
			kick, allowed = app.checkSwitch(test.player, "lobby-1")
			check("switch", test.kickSwitch, kick, allowed)
		}
	}
}

func TestIsLocal(t *testing.T) {
	for address, want := range map[string]bool{
		"127.0.0.1:25565": true, "[::1]:25565": true, "[::ffff:127.0.0.1]:25565": true, "203.0.113.9:25565": false,
	} {
		if got := isLocal(netutil.NewAddr(address, "tcp")); got != want {
			t.Errorf("%s: got %v, want %v", address, got, want)
		}
	}
	own, err := net.InterfaceAddrs()
	if err != nil {
		t.Skip(err)
	}
	for _, address := range own {
		if network, ok := address.(*net.IPNet); ok && !isLocal(&net.TCPAddr{IP: network.IP, Port: 25565}) {
			t.Errorf("%s belongs to this machine", network.IP)
		}
	}
}

type fakePing struct {
	proxy.Inbound
	from, host net.Addr
	protocol   proto.Protocol
}

func (p fakePing) RemoteAddr() net.Addr     { return p.from }
func (p fakePing) VirtualHost() net.Addr    { return p.host }
func (p fakePing) Protocol() proto.Protocol { return p.protocol }

func TestMayBeFromSimpleCloud(t *testing.T) {
	// No machine that runs the tests should have the first address, because its own addresses always match.
	const container, website = "10.254.213.77:50000", "198.51.100.7:50000"
	for name, test := range map[string]struct {
		from, host string
		protocol   proto.Protocol
		want       bool
	}{
		"same machine":              {"127.0.0.1:50000", "play.example.com:25565", 763, true},
		"container":                 {container, "203.0.113.9:25565", 4, true},
		"container, any address":    {container, "0.0.0.0:25565", 4, true},
		"container, IPv6":           {"[fd9a:77c1:e3::1]:50000", "2001:db8::1:25565", 4, true},
		"IP of the machine":         {"203.0.113.9:50000", "203.0.113.9:25565", 4, true},
		"website":                   {website, "203.0.113.9:25565", 4, false},
		"private network":           {container, "203.0.113.9:25565", 763, false},
		"private network, 1.7.6":    {container, "203.0.113.9:25565", 5, false},
		"private network, a domain": {container, "play.example.com:25565", 4, false},
		"without a port":            {container, "203.0.113.9", 4, false},
	} {
		ping := fakePing{
			from: netutil.NewAddr(test.from, "tcp"), host: netutil.NewAddr(test.host, "tcp"), protocol: test.protocol,
		}
		if got := mayBeFromSimpleCloud(ping); got != test.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
	if mayBeFromSimpleCloud(fakePing{from: netutil.NewAddr(container, "tcp"), protocol: 4}) {
		t.Error("without a host: got true")
	}
}
