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

func TestIsStatusPing(t *testing.T) {
	const oldest, newer = 4, 763
	for name, test := range map[string]struct {
		from, host string
		protocol   proto.Protocol
		want       bool
	}{
		"same machine":            {"127.0.0.1:50000", "play.example.com:25565", newer, true},
		"SimpleCloud, container":  {"203.0.113.1:50000", "203.0.113.9:25565", oldest, true},
		"SimpleCloud, no address": {"203.0.113.1:50000", "0.0.0.0:25565", oldest, true},
		"SimpleCloud, IPv6":       {"203.0.113.1:50000", "2001:db8::1:25565", oldest, true},
		"player":                  {"203.0.113.1:50000", "play.example.com:25565", newer, false},
		"player, IP":              {"203.0.113.1:50000", "203.0.113.9:25565", newer, false},
		"player, 1.7.2":           {"203.0.113.1:50000", "play.example.com:25565", oldest, false},
	} {
		ping := fakePing{
			from: netutil.NewAddr(test.from, "tcp"), host: netutil.NewAddr(test.host, "tcp"), protocol: test.protocol,
		}
		if got := isStatusPing(ping); got != test.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
	if isStatusPing(fakePing{from: netutil.NewAddr("203.0.113.1:50000", "tcp"), protocol: oldest}) {
		t.Error("without a host: got true")
	}
}
