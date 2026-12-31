package command

import (
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/commands"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/message"
)

// MessageConfig is messages.yml.
type MessageConfig struct {
	Version int `default:"1"`
	message.Config
	Command CommandMessages
}

type CommandMessages struct {
	Help   HelpMessages
	Usage  UsageMessages
	Group  GroupMessages
	Server ServerMessages
	Player PlayerMessages
	Reload struct {
		Success string `default:"<prefix> <success>Reloaded the cloud commands!"`
		Failed  string `default:"<prefix> <error>Couldn't reload the cloud commands. Check the console."`
	}
	Exception commands.Exceptions
}

type HelpMessages struct {
	Title string `default:"<prefix> <info>Cloud commands  <separator>/cloud"`
	commands.Help
	Empty string `default:"<prefix> <warning>You can't use any cloud commands."`
}

func (h *HelpMessages) SetDefaults() {
	h.Descriptions = map[string]string{}
	for _, usage := range usages {
		h.Descriptions[usage.text] = usage.description
	}
}

type UsageMessages struct {
	InvalidTargetType string `default:"<prefix> <error>Use group or ps as the target type."`
}

type GroupMessages struct {
	List struct {
		Title string `default:"<prefix> <info>Groups <separator>(</separator><muted><count></muted><separator>)</separator>"`
		Entry string `default:"<separator>•</separator> <highlight><group> <separator>(</separator><muted><online>/<total> online</muted><separator>)</separator>"`
		Empty string `default:"<prefix> <warning>No groups were found."`
	}
	Info struct {
		Title string `default:"<prefix> <info>Group <group>"`
		Entry string `default:"<separator>•</separator> <muted><key><separator>:</separator> <highlight><value>"`
	}
	Start struct {
		Success string `default:"<prefix> <info>Sent the start request for <count> servers of group <group>."`
		Partial string `default:"<prefix> <warning>Started only <count>/<total> servers for group <group> because <reason>."`
	}
	Stop struct {
		Success        string `default:"<prefix> <info>Sent the stop request for the servers of group <group>."`
		SuccessWithIds string `default:"<prefix> <info>Sent the stop request for servers <ids> of group <group>."`
		Partial        string `default:"<prefix> <warning>Stopped only <count>/<total> servers of group <group> because <reason>."`
	}
	Error struct {
		NotFound     string `default:"<prefix> <error>Group <group> was not found."`
		AlreadyEmpty string `default:"<prefix> <warning>Group <group> has no running servers."`
		StartFailed  string `default:"<prefix> <error>Couldn't start servers for group <group> because <reason>."`
		StopFailed   string `default:"<prefix> <error>Couldn't stop the servers of group <group> because <reason>."`
	}
}

type ServerMessages struct {
	List struct {
		Title string `default:"<prefix> <info>Servers <separator>(</separator><muted><count></muted><separator>)</separator>"`
		Entry string `default:"<separator>•</separator> <highlight><server> <separator>(</separator><muted><value></muted><separator>)</separator>"`
		Empty string `default:"<prefix> <warning>No running servers were found."`
	}
	Info struct {
		Title string `default:"<prefix> <info>Server <server>"`
		Entry string `default:"<separator>•</separator> <muted><key><separator>:</separator> <highlight><value>"`
	}
	Start struct {
		Requested string `default:"<prefix> <info>Sent the start request for a new server of group <group>."`
	}
	Stop struct {
		Success string `default:"<prefix> <info>Sent the stop request for server <group>-<id>."`
	}
	Error struct {
		NotFound        string `default:"<prefix> <error>Server <group>-<id> was not found."`
		AlreadyStopping string `default:"<prefix> <warning>Server <group>-<id> is already stopping."`
		StartFailed     string `default:"<prefix> <error>Couldn't queue a new server for group <group> because <reason>."`
		StopFailed      string `default:"<prefix> <error>Couldn't stop server <group>-<id> because <reason>."`
	}
}

type PlayerMessages struct {
	List struct {
		Title string `default:"<prefix> <info>Players <separator>(</separator><muted><count></muted><separator>)</separator>"`
		Entry string `default:"<separator>•</separator> <highlight><white><head:<playername>:true></white> <displayname> <separator>(</separator><muted><value></muted><separator>)</separator>"`
		Empty string `default:"<prefix> <warning>No players were found."`
	}
	Info struct {
		Title string `default:"<prefix> <info>Player <white><head:<playername>:true></white> <displayname>"`
		Entry string `default:"<separator>•</separator> <muted><key><separator>:</separator> <highlight><value>"`
	}
	Send struct {
		Success           string `default:"<prefix> <success>Sent <white><head:<playername>:true></white> <displayname> to <target>."`
		SuccessAll        string `default:"<prefix> <success>Sent <count> players to <target>."`
		SuccessFromServer string `default:"<prefix> <success>Sent <count> players from <source> to <target>."`
	}
	Message struct {
		Success string `default:"<prefix> <success>Sent your message to <white><head:<playername>:true></white> <displayname>."`
	}
	Error struct {
		NotFound        string `default:"<prefix> <error>Player <playername> was not found."`
		NotOnline       string `default:"<prefix> <error>Player <playername> is not online."`
		SameTarget      string `default:"<prefix> <warning><white><head:<playername>:true></white> <displayname> is already on <target>."`
		TargetNotFound  string `default:"<prefix> <error>Target <target> was not found."`
		SourceNotFound  string `default:"<prefix> <error>Source <source> was not found."`
		SendFailed      string `default:"<prefix> <error>Couldn't send <white><head:<playername>:true></white> <displayname> to <target>."`
		SendAllFailed   string `default:"<prefix> <error>Couldn't send the players to <target>."`
		NoOnlinePlayers string `default:"<prefix> <warning>No players are online."`
		AllOnTarget     string `default:"<prefix> <warning>All players are already on <target>."`
		NoSourcePlayers string `default:"<prefix> <warning>No players are on <source>."`
		MessageEmpty    string `default:"<prefix> <error>Write a message for <playername>."`
		MessageFailed   string `default:"<prefix> <error>Couldn't send the message to <playername>."`
	}
}
