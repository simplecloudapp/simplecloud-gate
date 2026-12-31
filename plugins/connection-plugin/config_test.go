package connection

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/go-logr/logr"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/config"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/matcher"
)

func loadFiles(t *testing.T, files map[string]string) (*configs, error) {
	t.Helper()
	directory := t.TempDir()
	t.Setenv("SIMPLECLOUD_GATE_CONFIG_DIR", directory)
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return loadConfigs(config.NewFolder("simplecloud-connection", defaultFiles(), logr.Discard()))
}

func TestDefaultConfigs(t *testing.T) {
	loaded, err := loadFiles(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	lobby := []Target{{Name: "lobby"}}
	if !reflect.DeepEqual(loaded.connection.NetworkJoinTargets.TargetConnections, lobby) {
		t.Errorf("wrong join targets: %+v", loaded.connection.NetworkJoinTargets)
	}
	if name := loaded.commands.Commands[0].Name; name != "lobby" {
		t.Errorf("wrong command: %s", name)
	}
	if undefined := loaded.undefinedConnections(); len(undefined) != 0 {
		t.Errorf("undefined connections: %v", undefined)
	}
}

func TestEveryKeyIsRead(t *testing.T) {
	loaded, err := loadFiles(t, map[string]string{
		"config.yml": `version: "2"
registration:
  enabled: false
  server-name-pattern: '<region>-<group>'
  persistent-server-name-pattern: 'persistent-<name>'
  ignore-server-groups-and-persistent-servers: [private]
  additional-servers: [{name: external, address: localhost, port: 25566}]
address:
  routes: [{subdomain: vip.example.com, target-connection: vip}]
connections:
  - name: vip
    server-name-matcher: {value: vip}
    rules:
      - {name: network.vip, value: 'true', bypass-permission: network.admin}
      - {type: ENV, name: REGION, value: eu, operation: CONTAINS, negate: true}
network-join-targets:
  enabled: false
  target-connections: [{name: vip, priority: 17}]
fallback:
  enabled: false
  target-connections: [{name: vip, priority: 8, from: [games]}]
`,
		"commands.yml": `version: 2
commands:
  - name: vip
    aliases: [v]
    permission: command.vip
    messages: {already-connected: here, no-target-connection-found: missing}
    target-connections: [{name: vip, priority: 9, from: [Games]}]
  - name: custom
`,
		"messages.yml": `version: 2
kick: {no-fallback-servers: fallback missing, no-target-connection: join missing}
command: {command-usage: usage, config-reloading: loading, config-reloaded-success: success, config-reloaded-failed: failed}
`,
	})
	if err != nil {
		t.Fatal(err)
	}
	loaded.messages.Config = MessageConfig{}.Config
	want := configs{
		connection: ConnectionConfig{
			Version: 2,
			Registration: RegistrationConfig{
				ServerNamePattern: "<region>-<group>", PersistentServerNamePattern: "persistent-<name>",
				IgnoreServerGroupsAndPersistentServers: []string{"private"},
				AdditionalServers:                      []AdditionalServer{{"external", "localhost", 25566}},
			},
			Address: AddressConfig{Routes: []Route{{"vip.example.com", "vip"}}},
			Connections: []ConnectionEntry{{
				Name:              "vip",
				ServerNameMatcher: matcher.Matcher{Operation: matcher.StartsWith, Value: "vip"},
				Rules: []Rule{
					{Type: RulePermission, Name: "network.vip", Value: "true", Operation: matcher.Equals, BypassPermission: "network.admin"},
					{Type: RuleEnv, Name: "REGION", Value: "eu", Operation: matcher.Contains, Negate: true},
				},
			}},
			NetworkJoinTargets: JoinTargetsConfig{TargetConnections: []Target{{Name: "vip", Priority: 17}}},
			Fallback:           FallbackConfig{TargetConnections: []Target{{Name: "vip", Priority: 8, From: []string{"games"}}}},
		},
		commands: CommandConfig{Version: 2, Commands: []CommandEntry{
			{
				Name: "vip", Aliases: []string{"v"}, Permission: "command.vip",
				Messages:          CommandMessages{"here", "missing"},
				TargetConnections: []Target{{Name: "vip", Priority: 9, From: []string{"Games"}}},
			},
			{Name: "custom", Messages: CommandMessages{
				"<prefix> <warning>You are already on this server.",
				"<prefix> <error>There is no server to send you to right now.",
			}},
		}},
		messages: MessageConfig{
			Version: 2,
			Kick:    KickMessages{"fallback missing", "join missing"},
			Command: ReloadMessages{"usage", "loading", "success", "failed"},
		},
	}
	if !reflect.DeepEqual(*loaded, want) {
		t.Errorf("got  %+v\nwant %+v", *loaded, want)
	}
	if undefined := loaded.undefinedConnections(); !reflect.DeepEqual(undefined, []string{"games"}) {
		t.Errorf("undefined connections: %v", undefined)
	}
}

func TestInvalidConfigs(t *testing.T) {
	for _, contents := range []string{
		"version: 99",
		"version: 1",
		"version: 0",
		"version: broken",
		"connections: [{name: a, server-name-matcher: {operation: STARTS}}]",
		"connections: [{name: a, server-name-matcher: {operation: REGEX, value: '('}}]",
		"connections: [{name: a, rules: [{type: ENV, operation: REGEX, value: '('}]}]",
	} {
		if _, err := loadFiles(t, map[string]string{"config.yml": contents}); err == nil {
			t.Errorf("accepted %s", contents)
		}
	}
	if _, err := loadFiles(t, map[string]string{"config.yml": "connections: []"}); err != nil {
		t.Errorf("a file without a version should load: %v", err)
	}
}
