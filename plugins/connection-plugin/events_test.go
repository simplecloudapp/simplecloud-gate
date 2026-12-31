package connection

import (
	"net"
	"slices"
	"testing"

	"go.minekube.com/gate/pkg/edition/java/proxy"
	"go.minekube.com/gate/pkg/util/netutil"
	"go.minekube.com/gate/pkg/util/uuid"
)

func TestKickedServers(t *testing.T) {
	var kicks kickedServers
	alice, bob := uuid.New(), uuid.New()
	kicks.record(alice, "lobby-1")
	kicks.record(bob, "game-1")
	if got := kicks.record(alice, "lobby-2"); !slices.Equal(got, []string{"lobby-1", "lobby-2"}) {
		t.Errorf("got %v", got)
	}
	kicks.clear(alice)
	if got := kicks.record(alice, "lobby-3"); !slices.Equal(got, []string{"lobby-3"}) {
		t.Errorf("got %v after the kicks were cleared", got)
	}
}

type fakePlayer struct {
	proxy.Player
	host net.Addr
}

func (p fakePlayer) VirtualHost() net.Addr                 { return p.host }
func (p fakePlayer) CurrentServer() proxy.ServerConnection { return nil }
func (p fakePlayer) HasPermission(string) bool             { return false }

func TestTravelerHost(t *testing.T) {
	for _, host := range []string{
		"play.example.com", "play.example.com.", "play.example.com\x00FML2\x00", "play.example.com.\x00FML\x00",
	} {
		player := fakePlayer{host: netutil.NewAddr(net.JoinHostPort(host, "25565"), "tcp")}
		if got := travelerOf(player).host; got != "play.example.com" {
			t.Errorf("%q: got %q", host, got)
		}
	}
	if got := travelerOf(fakePlayer{}).host; got != "" {
		t.Errorf("without a host: got %q", got)
	}
}
