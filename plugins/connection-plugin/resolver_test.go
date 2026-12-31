package connection

import (
	"testing"

	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/matcher"
)

func startsWith(name string, rules ...Rule) ConnectionEntry {
	return ConnectionEntry{
		Name: name, ServerNameMatcher: matcher.Matcher{Operation: matcher.StartsWith, Value: name}, Rules: rules,
	}
}

func player(host, from string, permissions ...string) traveler {
	return traveler{host: host, from: from, hasPermission: func(name string) bool { return containsFold(permissions, name) }}
}

func nameOf(server *server) string {
	if server == nil {
		return ""
	}
	return server.name
}

func testResolver() resolver {
	needsVIP := Rule{Type: RulePermission, Name: "vip", Value: "true", Operation: matcher.Equals, BypassPermission: "admin"}
	return resolver{
		config: ConnectionConfig{
			Address:            AddressConfig{Routes: []Route{{"vip.example.com", "VIP"}, {"old.example.com", "gone"}}},
			Connections:        []ConnectionEntry{startsWith("lobby"), startsWith("vip", needsVIP), startsWith("game")},
			NetworkJoinTargets: JoinTargetsConfig{Enabled: true, TargetConnections: []Target{{Name: "Lobby"}, {Name: "vip", Priority: 1}}},
			Fallback: FallbackConfig{Enabled: true, TargetConnections: []Target{
				{Name: "lobby"}, {Name: "vip", Priority: 5, From: []string{"game"}},
			}},
		},
		servers: []server{
			{name: "lobby-0", stopping: true},
			{name: "lobby-1", players: 3},
			{name: "lobby-2", players: 1},
			{name: "lobby-3", players: 1},
			{name: "vip-1", players: 50},
			{name: "game-1"},
		},
	}
}

func TestJoinTarget(t *testing.T) {
	for name, test := range map[string]struct {
		player traveler
		change func(*resolver)
		want   string
	}{
		"least populated":               {player: player("play.example.com", ""), want: "lobby-2"},
		"higher priority":               {player: player("", "", "vip"), want: "vip-1"},
		"bypass permission":             {player: player("", "", "admin"), want: "vip-1"},
		"route":                         {player: player("VIP.example.com", "", "vip"), want: "vip-1"},
		"route with failed rule":        {player: player("vip.example.com", ""), want: "lobby-2"},
		"route to undefined connection": {player: player("old.example.com", ""), want: "lobby-2"},
		"route while join targets are off": {
			player: player("vip.example.com", "", "vip"),
			change: func(r *resolver) { r.config.NetworkJoinTargets.Enabled = false },
			want:   "vip-1",
		},
		"join targets off": {
			player: player("", ""), change: func(r *resolver) { r.config.NetworkJoinTargets.Enabled = false },
		},
		"no servers": {player: player("", ""), change: func(r *resolver) { r.servers = nil }},
	} {
		t.Run(name, func(t *testing.T) {
			resolver := testResolver()
			if test.change != nil {
				test.change(&resolver)
			}
			if got := nameOf(resolver.joinTarget(test.player)); got != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestFallbackTarget(t *testing.T) {
	for name, test := range map[string]struct {
		player  traveler
		refused []string
		want    string
	}{
		"least populated":       {player: player("", ""), want: "lobby-2"},
		"skips refused":         {player: player("", ""), refused: []string{"LOBBY-2", "lobby-3"}, want: "lobby-1"},
		"everything refused":    {player: player("", ""), refused: []string{"lobby-1", "lobby-2", "lobby-3"}},
		"from":                  {player: player("", "Game-1", "vip"), want: "vip-1"},
		"other from":            {player: player("", "lobby-1", "vip"), want: "lobby-2"},
		"from with failed rule": {player: player("", "game-1"), want: "lobby-2"},
	} {
		t.Run(name, func(t *testing.T) {
			if test.player.from == "" {
				test.player.from = "stopped-1"
			}
			if got := nameOf(testResolver().fallbackTarget(test.player, test.refused)); got != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestCommandTarget(t *testing.T) {
	lobby, vip, game := Target{Name: "lobby"}, Target{Name: "vip", Priority: 1}, Target{Name: "game", From: []string{"lobby"}}
	for name, test := range map[string]struct {
		player       traveler
		targets      []Target
		want         string
		alreadyThere bool
	}{
		"connects":               {player("", "game-1"), []Target{lobby}, "lobby-2", false},
		"already there":          {player("", "LOBBY-1"), []Target{lobby}, "", true},
		"higher priority first":  {player("", "lobby-1", "vip"), []Target{lobby, vip}, "vip-1", false},
		"failed rule is skipped": {player("", "game-1"), []Target{lobby, vip}, "lobby-2", false},
		"from":                   {player("", "lobby-1"), []Target{game}, "game-1", false},
		"wrong from":             {player("", "vip-1"), []Target{game}, "", false},
		"undefined":              {player("", "vip-1"), []Target{{Name: "gone"}}, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			target, alreadyThere := testResolver().commandTarget(test.player, test.targets)
			if nameOf(target) != test.want || alreadyThere != test.alreadyThere {
				t.Errorf("got %q, %v", nameOf(target), alreadyThere)
			}
		})
	}
}

func TestRules(t *testing.T) {
	t.Setenv("REGION", "eu-west")
	for name, test := range map[string]struct {
		rule Rule
		want bool
	}{
		"has permission":               {Rule{Type: RulePermission, Name: "vip", Value: "TRUE"}, true},
		"empty value means true":       {Rule{Type: RulePermission, Name: "vip"}, true},
		"must not have permission":     {Rule{Type: RulePermission, Name: "vip", Value: "false"}, false},
		"doesn't have permission":      {Rule{Type: RulePermission, Name: "admin", Value: "false"}, true},
		"environment":                  {Rule{Type: RuleEnv, Name: "REGION", Operation: matcher.StartsWith, Value: "EU"}, true},
		"negated environment":          {Rule{Type: RuleEnv, Name: "REGION", Operation: matcher.StartsWith, Value: "eu", Negate: true}, false},
		"missing environment is empty": {Rule{Type: RuleEnv, Name: "MISSING", Operation: matcher.Equals}, true},
	} {
		if got := test.rule.accepts(player("", "", "vip")); got != test.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}
