package connection

import (
	"embed"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/config"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/matcher"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/message"
)

const configVersion = 2

//go:embed defaults
var embedded embed.FS

func defaultFiles() fs.FS {
	files, err := fs.Sub(embedded, "defaults")
	if err != nil {
		panic(err)
	}
	return files
}

// configs holds what was read from the config folder at one time.
type configs struct {
	connection ConnectionConfig
	commands   CommandConfig
	messages   MessageConfig
}

func loadConfigs(folder *config.Folder) (*configs, error) {
	loaded := &configs{}
	for _, file := range []struct {
		name    string
		target  any
		version *int
	}{
		{"config.yml", &loaded.connection, &loaded.connection.Version},
		{"commands.yml", &loaded.commands, &loaded.commands.Version},
		{"messages.yml", &loaded.messages, &loaded.messages.Version},
	} {
		if err := folder.Load(file.name, file.target); err != nil {
			return nil, err
		}
		if *file.version != configVersion {
			return nil, fmt.Errorf("%s has version %d, but only version %d is supported", file.name, *file.version, configVersion)
		}
	}
	return loaded, nil
}

type ConnectionConfig struct {
	Version            int `default:"2"`
	Registration       RegistrationConfig
	Address            AddressConfig
	Connections        []ConnectionEntry
	NetworkJoinTargets JoinTargetsConfig
	Fallback           FallbackConfig
}

type RegistrationConfig struct {
	Enabled                                bool   `default:"true"`
	ServerNamePattern                      string `default:"<group>-<numerical_id>"`
	PersistentServerNamePattern            string `default:"<name>"`
	IgnoreServerGroupsAndPersistentServers []string
	AdditionalServers                      []AdditionalServer
}

func (c RegistrationConfig) ignores(name string) bool {
	for _, ignored := range c.IgnoreServerGroupsAndPersistentServers {
		if strings.EqualFold(ignored, name) {
			return true
		}
	}
	return false
}

type AdditionalServer struct {
	Name    string
	Address string
	Port    int
}

type AddressConfig struct {
	Routes []Route
}

type Route struct {
	Subdomain        string
	TargetConnection string
}

type ConnectionEntry struct {
	Name              string
	ServerNameMatcher matcher.Matcher
	Rules             []Rule
}

type Rule struct {
	Type             RuleType `default:"PERMISSION"`
	Name             string
	Value            string
	Operation        matcher.Operation `default:"EQUALS"`
	Negate           bool
	BypassPermission string
}

func (r *Rule) Validate() error { return r.Operation.Validate(r.Value) }

// RuleType is what a rule looks at.
type RuleType string

const (
	RulePermission RuleType = "PERMISSION"
	RuleEnv        RuleType = "ENV"
)

func (RuleType) Values() []string { return []string{string(RulePermission), string(RuleEnv)} }

type JoinTargetsConfig struct {
	Enabled           bool `default:"true"`
	TargetConnections []Target
}

type FallbackConfig struct {
	Enabled           bool `default:"true"`
	TargetConnections []Target
}

// Target is a connection that players are sent to. Those with a higher priority are tried first.
type Target struct {
	Name     string
	Priority int
	// From are the connections that the player has to come from. It has no effect when they join the network.
	From []string
}

type CommandConfig struct {
	Version  int `default:"2"`
	Commands []CommandEntry
}

type CommandEntry struct {
	Name              string
	Aliases           []string
	Permission        string
	Messages          CommandMessages
	TargetConnections []Target
}

type CommandMessages struct {
	AlreadyConnected        string `default:"<prefix> <warning>You are already on this server."`
	NoTargetConnectionFound string `default:"<prefix> <error>There is no server to send you to right now."`
}

type MessageConfig struct {
	Version int `default:"2"`
	message.Config
	Kick    KickMessages
	Command ReloadMessages
}

type KickMessages struct {
	NoFallbackServers  string `default:"<error>There is no server to send you to.<br><br><muted>Try again in a few seconds."`
	NoTargetConnection string `default:"<error>There is no server to join right now.<br><br><muted>Try again in a few seconds."`
}

type ReloadMessages struct {
	CommandUsage          string `default:"<prefix> <info>Use /connection reload to reload the configuration."`
	ConfigReloading       string `default:"<prefix> <info>Reloading the connection configuration."`
	ConfigReloadedSuccess string `default:"<prefix> <success>Reloaded the connection configuration!"`
	ConfigReloadedFailed  string `default:"<prefix> <error>Couldn't reload the connection configuration. Check the console."`
}

// undefinedConnections returns the names that are used somewhere, but that no connection has.
func (c *configs) undefinedConnections() []string {
	var names []string
	for _, route := range c.connection.Address.Routes {
		names = append(names, route.TargetConnection)
	}
	targets := slices.Concat(c.connection.NetworkJoinTargets.TargetConnections, c.connection.Fallback.TargetConnections)
	for _, command := range c.commands.Commands {
		targets = append(targets, command.TargetConnections...)
	}
	for _, target := range targets {
		names = append(append(names, target.From...), target.Name)
	}
	var undefined []string
	seen := map[string]bool{}
	for _, name := range names {
		key := strings.ToLower(name)
		if !seen[key] && findConnection(name, c.connection.Connections) == nil {
			undefined = append(undefined, name)
		}
		seen[key] = true
	}
	return undefined
}
