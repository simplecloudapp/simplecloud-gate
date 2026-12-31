package command

import (
	"strings"

	cloudapi "github.com/simplecloudapp/cloud-api/go"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/cloud"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/commands"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/message"
	"go.minekube.com/brigodier"
	"go.minekube.com/gate/pkg/command"
)

const (
	permissionUse           = "simplecloud.command.use"
	permissionGroupList     = "simplecloud.command.group.list"
	permissionGroupInfo     = "simplecloud.command.group.info"
	permissionGroupStart    = "simplecloud.command.group.start"
	permissionGroupStop     = "simplecloud.command.group.stop"
	permissionServerList    = "simplecloud.command.server.list"
	permissionServerInfo    = "simplecloud.command.server.info"
	permissionServerStart   = "simplecloud.command.server.start"
	permissionServerStop    = "simplecloud.command.server.stop"
	permissionPlayerList    = "simplecloud.command.player.list"
	permissionPlayerInfo    = "simplecloud.command.player.info"
	permissionPlayerSend    = "simplecloud.command.player.send"
	permissionPlayerMessage = "simplecloud.command.player.message"
	permissionReload        = "simplecloud.command.reload"
)

const maxStartCount = 50

// usages are the rows of the help in their order.
var usages = []struct{ text, permission, description string }{
	{"group list", permissionGroupList, "List all groups"},
	{"group info <group>", permissionGroupInfo, "Show a group"},
	{"group start <group> [count]", permissionGroupStart, "Start servers of a group"},
	{"group stop <group> [id]", permissionGroupStop, "Stop servers of a group"},
	{"server list [group]", permissionServerList, "List the running servers"},
	{"server info <group> <id>", permissionServerInfo, "Show a server"},
	{"server start <group>", permissionServerStart, "Start a new server"},
	{"server stop <group> <id>", permissionServerStop, "Stop a server"},
	{"player list [<group|ps> <target>]", permissionPlayerList, "List the online players"},
	{"player info <player>", permissionPlayerInfo, "Show a player"},
	{"player send <player> <group|ps> <target>", permissionPlayerSend, "Send a player to a target"},
	{"player sendall <group|ps> <target>", permissionPlayerSend, "Send all players to a target"},
	{"player sendfrom <source> <group|ps> <target>", permissionPlayerSend, "Move the players of a source"},
	{"player message <player> <message>", permissionPlayerMessage, "Send a player a message"},
	{"reload", permissionReload, "Reload the messages"},
}

func (a *application) rootCommand() brigodier.LiteralNodeBuilder {
	permissions := []string{permissionUse}
	for _, usage := range usages {
		permissions = append(permissions, usage.permission)
	}
	return brigodier.Literal("cloud").
		Requires(commands.Permission(permissions...)).
		Executes(a.run(a.help)).
		Then(a.groupCommand()).
		Then(a.playerCommand()).
		Then(brigodier.Literal("reload").Requires(commands.Permission(permissionReload)).Executes(a.run(a.reload))).
		Then(a.serverCommand())
}

func (a *application) groupCommand() brigodier.LiteralNodeBuilder {
	return brigodier.Literal("group").
		Requires(commands.Permission(permissionGroupList, permissionGroupInfo, permissionGroupStart, permissionGroupStop)).
		Then(brigodier.Literal("info").Requires(commands.Permission(permissionGroupInfo)).
			Then(a.groupArgument().Executes(a.runWithGroup(a.showGroup)))).
		Then(brigodier.Literal("list").Requires(commands.Permission(permissionGroupList)).Executes(a.run(a.listGroups))).
		Then(brigodier.Literal("start").Requires(commands.Permission(permissionGroupStart)).
			Then(a.groupArgument().Executes(a.runWithGroup(a.startGroup)).
				Then(brigodier.Argument("count", &brigodier.Int32ArgumentType{Min: 1, Max: maxStartCount}).
					Suggests(commands.SuggestNumbers(maxStartCount)).
					Executes(a.runWithGroup(a.startGroup))))).
		Then(brigodier.Literal("stop").Requires(commands.Permission(permissionGroupStop)).
			Then(a.groupArgument().Executes(a.runWithGroup(a.stopGroup)).
				Then(a.idArgument().Executes(a.runWithGroup(a.stopGroup)))))
}

func (a *application) serverCommand() brigodier.LiteralNodeBuilder {
	return brigodier.Literal("server").
		Requires(commands.Permission(permissionServerList, permissionServerInfo, permissionServerStart, permissionServerStop)).
		Then(brigodier.Literal("info").Requires(commands.Permission(permissionServerInfo)).
			Then(a.groupArgument().Then(a.idArgument().Executes(a.runWithGroup(a.showServer))))).
		Then(brigodier.Literal("list").Requires(commands.Permission(permissionServerList)).
			Executes(a.run(a.listAllServers)).
			Then(a.groupArgument().Executes(a.runWithGroup(a.listGroupServers)))).
		Then(brigodier.Literal("start").Requires(commands.Permission(permissionServerStart)).
			Then(a.groupArgument().Executes(a.runWithGroup(a.startServer)))).
		Then(brigodier.Literal("stop").Requires(commands.Permission(permissionServerStop)).
			Then(a.groupArgument().Then(a.idArgument().Executes(a.runWithGroup(a.stopServer)))))
}

func (a *application) playerCommand() brigodier.LiteralNodeBuilder {
	return brigodier.Literal("player").
		Requires(commands.Permission(permissionPlayerList, permissionPlayerInfo, permissionPlayerSend, permissionPlayerMessage)).
		Then(brigodier.Literal("info").Requires(commands.Permission(permissionPlayerInfo)).
			Then(a.playerArgument().Executes(a.run(a.showPlayer)))).
		Then(brigodier.Literal("list").Requires(commands.Permission(permissionPlayerList)).
			Executes(a.run(a.listPlayers)).
			Then(commands.TargetTypeArgument().Executes(a.run(a.listPlayers)).
				Then(commands.TargetArgument(a.cloud).Executes(a.run(a.listPlayers))))).
		Then(brigodier.Literal("message").Requires(commands.Permission(permissionPlayerMessage)).
			Then(a.playerArgument().Then(brigodier.Argument("message", brigodier.StringPhrase).Executes(a.run(a.messagePlayer))))).
		Then(brigodier.Literal("send").Requires(commands.Permission(permissionPlayerSend)).
			Then(a.playerArgument().Then(commands.TargetTypeArgument().Then(commands.TargetArgument(a.cloud).Executes(a.run(a.sendPlayer)))))).
		Then(brigodier.Literal("sendall").Requires(commands.Permission(permissionPlayerSend)).
			Then(commands.TargetTypeArgument().Then(commands.TargetArgument(a.cloud).Executes(a.run(a.sendAllPlayers))))).
		Then(brigodier.Literal("sendfrom").Requires(commands.Permission(permissionPlayerSend)).
			Then(a.sourceArgument().Then(commands.TargetTypeArgument().Then(commands.TargetArgument(a.cloud).Executes(a.run(a.sendPlayersFrom))))))
}

// handler runs a command with the current messages.
type handler func(c *command.Context, messages *MessageConfig) error

func (a *application) run(handler handler) brigodier.Command {
	texts := func() (*message.Config, commands.Exceptions) {
		messages := a.messages.Load()
		return &messages.Config, messages.Command.Exception
	}
	return commands.Run(a.log, texts, func(c *command.Context) error { return handler(c, a.messages.Load()) })
}

type groupHandler func(c *command.Context, messages *MessageConfig, group *cloudapi.Group) error

// runWithGroup runs a command with the group of its argument.
func (a *application) runWithGroup(handler groupHandler) brigodier.Command {
	return a.run(func(c *command.Context, messages *MessageConfig) error {
		name := c.String("group")
		group, err := a.cloud.FindGroup(c, name)
		if cloud.IsNotFound(err) {
			messages.Send(c, messages.Command.Group.Error.NotFound, message.Tag("group", name))
			return nil
		}
		if err != nil {
			return err
		}
		return handler(c, messages, group)
	})
}

func (a *application) help(c *command.Context, messages *MessageConfig) error {
	if !c.Source.HasPermission(permissionUse) {
		messages.Send(c, messages.Command.Exception.Permission)
		return nil
	}
	var allowed []string
	for _, usage := range usages {
		if c.Source.HasPermission(usage.permission) {
			allowed = append(allowed, usage.text)
		}
	}
	help := messages.Command.Help
	if len(allowed) == 0 {
		messages.Send(c, help.Empty)
		return nil
	}
	messages.Send(c, help.Title)
	for _, row := range help.Rows(&messages.Config, "/cloud", allowed) {
		_ = c.SendMessage(row)
	}
	return nil
}

func (a *application) reload(c *command.Context, messages *MessageConfig) error {
	if err := a.load(); err != nil {
		a.log.Error(err, "could not reload the messages, the old ones stay in use")
		messages.Send(c, messages.Command.Reload.Failed)
		return nil
	}
	messages = a.messages.Load()
	messages.Send(c, messages.Command.Reload.Success)
	return nil
}

// sentence turns a name such as SERVER_TYPE into "Server type".
func sentence(name string) string {
	text := strings.ToLower(strings.Join(strings.FieldsFunc(name, func(r rune) bool { return r == '_' }), " "))
	if text == "" {
		return ""
	}
	return strings.ToUpper(text[:1]) + text[1:]
}
