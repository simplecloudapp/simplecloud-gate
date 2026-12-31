package connection

import (
	"slices"
	"testing"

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
