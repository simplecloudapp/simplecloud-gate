package proxyessentials

import (
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/commands"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/message"
)

// MessageConfig is messages.yml.
type MessageConfig struct {
	Version int `default:"2"`
	message.Config
	Format  FormatConfig
	Kick    KickMessages
	Command CommandMessages
}

type FormatConfig struct {
	Date       string `default:"dd.MM.yyyy"`
	Time       string `default:"HH:mm:ss"`
	PingColors []PingColor
}

func (f *FormatConfig) SetDefaults() {
	f.PingColors = []PingColor{{0, "<success>"}, {100, "<warning>"}, {200, "<error>"}}
}

// PingColor is the color of all pings from Ping up to the next color.
type PingColor struct {
	Ping  int
	Color string
}

type KickMessages struct {
	NoPermission string `default:"<warning>The network is in maintenance.<br><br><muted>Try again later."`
	NetworkFull  string `default:"<error>The network is full.<br><br><muted>Try again in a few minutes."`
	NoJoinState  string `default:"<error>This server can't be joined right now.<br><br><muted>Try again later."`
}

type CommandMessages struct {
	Help               HelpMessages
	Failure            string `default:"<prefix> <error>The command failed. Check the console."`
	InvalidTargetType  string `default:"<prefix> <error>Use group or ps as the target type."`
	PersistentServerId string `default:"<prefix> <error>Persistent servers don't have an id."`
	TargetNotFound     string `default:"<prefix> <error>Target <target> was not found."`
	Reload             struct {
		Start   string `default:"<prefix> <info>Reloading the proxy configuration."`
		Success string `default:"<prefix> <success>Reloaded the proxy configuration!"`
		Failure string `default:"<prefix> <error>Couldn't reload the proxy configuration because <reason>."`
	}
	JoinState JoinStateMessages
	Layout    LayoutMessages
	Exception commands.Exceptions
}

func (c *CommandMessages) SetDefaults() {
	c.Help.setDefaults("<prefix> <info>Proxy commands  <separator>/scproxy", usages)
}

type HelpMessages struct {
	Header string
	commands.Help
}

func (h *HelpMessages) setDefaults(header string, usages []usage) {
	h.Header = header
	h.Descriptions = map[string]string{}
	for _, usage := range usages {
		h.Descriptions[usage.text] = usage.description
	}
}

type UpdateMessages struct {
	UpdateSuccess  string `default:"<prefix> <success>Updated!"`
	UpdateFailure  string `default:"<prefix> <error>Couldn't update it."`
	UpdateNoChange string `default:"<prefix> <warning>Nothing changed."`
}

type ListMessages struct {
	Header string
	Entry  string
}

type JoinStateMessages struct {
	Server UpdateMessages
	Group  UpdateMessages
	Help   HelpMessages
	List   JoinStateListMessages
}

func (j *JoinStateMessages) SetDefaults() {
	j.Server = UpdateMessages{
		UpdateSuccess:  "<prefix> <success>Updated the join state of the server.",
		UpdateFailure:  "<prefix> <error>Couldn't update the join state of the server.",
		UpdateNoChange: "<prefix> <warning>The server already has this join state.",
	}
	j.Group = UpdateMessages{
		UpdateSuccess:  "<prefix> <success>Updated the join state of the group.",
		UpdateFailure:  "<prefix> <error>Couldn't update the join state of the group.",
		UpdateNoChange: "<prefix> <warning>The group already has this join state.",
	}
	j.Help.setDefaults("<prefix> <info>Join state commands  <separator>/scproxy", joinStateUsages)
}

type JoinStateListMessages struct {
	Groups ListMessages
	States ListMessages
}

func (l *JoinStateListMessages) SetDefaults() {
	l.Groups = ListMessages{
		Header: "<prefix> <info>Groups and their join states",
		Entry:  "<separator>•</separator> <highlight><group> <separator>(</separator><muted><state></muted><separator>)</separator>",
	}
	l.States = ListMessages{
		Header: "<prefix> <info>Join states",
		Entry:  "<separator>•</separator> <highlight><state> <separator>(</separator><muted><join_permission></muted><separator>)</separator>",
	}
}

type LayoutMessages struct {
	Help HelpMessages
	Info ListMessages
	Set  UpdateMessages
}

func (l *LayoutMessages) SetDefaults() {
	l.Help.setDefaults("<prefix> <info>Layout commands  <separator>/scproxy", layoutUsages)
	l.Info = ListMessages{
		Header: "<prefix> <info>Layout of group <group>",
		Entry:  "<separator>•</separator> <highlight><layout>",
	}
	l.Set = UpdateMessages{
		UpdateSuccess:  "<prefix> <success>Updated the layout of the group.",
		UpdateFailure:  "<prefix> <error>Couldn't update the layout of the group.",
		UpdateNoChange: "<prefix> <warning>The group already has this layout.",
	}
}
