package proxyessentials

import (
	"strings"

	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/matcher"
	"go.minekube.com/gate/pkg/util/uuid"
)

// Config is config.yml.
type Config struct {
	Version       int    `default:"2"`
	InitialState  string `default:"public"`
	InitialLayout string `default:"public"`
	Joinstates    []JoinState
	// ExternalServerJoinstates are the join states of servers that SimpleCloud doesn't manage.
	ExternalServerJoinstates map[string]string
	Domains                  []DomainRoute
	Whitelist                Whitelist
	PlayerCount              PlayerCount
	Tablist                  []TabListGroup
}

func (c *Config) SetDefaults() {
	c.Joinstates = []JoinState{
		{Name: "public", Permission: JoinStatePermission{Full: "simplecloud.proxy-essentials.join.full.public"}},
		{
			Name: "maintenance",
			Permission: JoinStatePermission{
				Join: "simplecloud.proxy-essentials.join.maintenance",
				Full: "simplecloud.proxy-essentials.join.maintenance",
			},
			ForcedMotdLayout: "maintenance",
		},
	}
	c.Tablist = []TabListGroup{{Name: "global", Layout: []TabListEntry{defaultTabListEntry}, UpdateTime: 20}}
}

// joinState returns nil if the join state isn't in the config.
func (c *Config) joinState(name string) *JoinState {
	for i := range c.Joinstates {
		if c.Joinstates[i].Name == name {
			return &c.Joinstates[i]
		}
	}
	return nil
}

// forcedLayout returns the layout that the server list has to show in the join state, or "".
func (c *Config) forcedLayout(joinState string) string {
	if state := c.joinState(joinState); state != nil {
		return state.ForcedMotdLayout
	}
	return ""
}

// JoinState says who can join a server.
type JoinState struct {
	Name             string
	Permission       JoinStatePermission
	ForcedMotdLayout string
}

type JoinStatePermission struct {
	Join string
	Full string
}

// DomainRoute makes the layout of a domain follow the join state of a group or persistent server.
type DomainRoute struct {
	Domain string
	Target string
	Rules  []DomainRule
}

type DomainRule struct {
	State  string
	Layout string
}

type Whitelist struct {
	Enabled bool
	// Players are names and UUIDs.
	Players []string
}

func (w Whitelist) contains(name string, id uuid.UUID) bool {
	if !w.Enabled {
		return false
	}
	for _, player := range w.Players {
		if strings.EqualFold(player, name) || strings.EqualFold(player, id.String()) {
			return true
		}
	}
	return false
}

type PlayerCount struct {
	Enabled                     bool `default:"true"`
	Network                     bool
	AdditionalGroups            []string
	AdditionalPersistentServers []string
	// UpdateTime is in ticks, as all times in the configs.
	UpdateTime int64 `default:"20"`
}

// TabListGroup is the tab list of the servers that its name or its matcher fits to.
type TabListGroup struct {
	Name              string `default:"global"`
	ServerNameMatcher *matcher.Matcher
	Layout            []TabListEntry
	UpdateTime        int64 `default:"20"`
}

func (g *TabListGroup) SetDefaults() { g.Layout = []TabListEntry{defaultTabListEntry} }

type TabListEntry struct {
	Header string
	Footer string
}

func (e *TabListEntry) SetDefaults() { *e = defaultTabListEntry }

var defaultTabListEntry = TabListEntry{
	Header: "<br><brand><smallcaps><env:SIMPLECLOUD_NETWORK_DISPLAY_NAME:SimpleCloud></smallcaps><br>",
	Footer: "<br>  <brand>⚡</brand> <highlight>simplecloud.app                <success>●</success> <highlight><online_players> <muted>Online  <br>",
}
