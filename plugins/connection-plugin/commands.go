package connection

import (
	"strings"

	"github.com/robinbraemer/event"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/commands"
	"go.minekube.com/brigodier"
	"go.minekube.com/gate/pkg/command"
	"go.minekube.com/gate/pkg/edition/java/proto/util"
	"go.minekube.com/gate/pkg/edition/java/proxy"
)

const reloadPermission = "simplecloud.connection.reload"

func (a *application) registerCommands() {
	a.gate.Command().Register(brigodier.Literal("connection").
		Requires(commands.Permission(reloadPermission)).
		Executes(command.Command(a.connectionCommand)).
		Then(brigodier.Argument("arguments", brigodier.StringPhrase).Executes(command.Command(a.connectionCommand))))

	// The commands of commands.yml change with a reload. Gate's own commands can't be changed while players use them, so
	// these are handled before Gate looks for a command.
	event.Subscribe(a.gate.Event(), 0, a.onCommand)
	event.Subscribe(a.gate.Event(), 0, a.onAvailableCommands)
}

func (a *application) connectionCommand(c *command.Context) error {
	configs := a.configs.Load()
	texts := configs.messages.Command
	arguments := strings.Fields(c.String("arguments"))
	if len(arguments) == 0 || !strings.EqualFold(arguments[0], "reload") {
		return c.SendMessage(configs.messages.Text(texts.CommandUsage))
	}
	if err := c.SendMessage(configs.messages.Text(texts.ConfigReloading)); err != nil {
		return err
	}
	if err := a.reload(); err != nil {
		a.log.Error(err, "could not reload the configs, the old ones stay in use")
		return c.SendMessage(configs.messages.Text(texts.ConfigReloadedFailed))
	}
	configs = a.configs.Load()
	return c.SendMessage(configs.messages.Text(configs.messages.Command.ConfigReloadedSuccess))
}

func (a *application) onCommand(e *proxy.CommandExecuteEvent) {
	player, ok := e.Source().(proxy.Player)
	if !ok || !e.Allowed() || e.Forward() {
		return
	}
	configs := a.configs.Load()
	name, _, _ := strings.Cut(e.Command(), " ")
	entry := configs.commands.find(name)
	if entry == nil || !entry.allows(player) {
		return
	}
	e.SetAllowed(false)
	// The event blocks the player's connection, which is needed to change the server.
	go a.runCommand(player, configs, entry)
}

func (a *application) runCommand(player proxy.Player, configs *configs, entry *CommandEntry) {
	target, alreadyThere := a.resolver(configs).commandTarget(travelerOf(player), entry.TargetConnections)
	if alreadyThere {
		_ = player.SendMessage(configs.messages.Text(entry.Messages.AlreadyConnected))
		return
	}
	if target == nil {
		_ = player.SendMessage(configs.messages.Text(entry.Messages.NoTargetConnectionFound))
		return
	}
	server := a.gate.Server(target.name)
	if server == nil {
		_ = player.SendMessage(configs.messages.Text(entry.Messages.NoTargetConnectionFound))
		return
	}
	log := a.log.WithValues("player", player.Username(), "server", target.name)
	result, err := player.CreateConnectionRequest(server).Connect(player.Context())
	if err != nil {
		log.Error(err, "could not send a player to a server")
	} else if !result.Status().Successful() {
		reason := ""
		if result.Reason() != nil {
			reason, _ = util.MarshalPlain(result.Reason())
		}
		log.Info("could not send a player to a server", "status", result.Status(), "reason", reason)
	}
}

// runnable tells a client that a command is complete. The command itself runs in onCommand.
var runnable = brigodier.CommandFunc(func(*brigodier.CommandContext) error { return nil })

// onAvailableCommands tells the player's client about the commands.
func (a *application) onAvailableCommands(e *proxy.PlayerAvailableCommandsEvent) {
	if !a.gate.Config().AnnounceProxyCommands {
		return
	}
	entries := a.configs.Load().commands.Commands
	for i := range entries {
		if !entries[i].allows(e.Player()) {
			continue
		}
		for _, name := range entries[i].names() {
			e.RootNode().RemoveChild(name)
			e.RootNode().AddChild(brigodier.Literal(name).
				Executes(runnable).
				Then(brigodier.Argument("arguments", brigodier.StringPhrase).Executes(runnable)).
				Build())
		}
	}
}

// find returns the command with the name or alias. The last one wins if there are several.
func (c CommandConfig) find(name string) *CommandEntry {
	for i := len(c.Commands) - 1; i >= 0; i-- {
		if containsFold(c.Commands[i].names(), name) {
			return &c.Commands[i]
		}
	}
	return nil
}

// names returns the name and the aliases without empty ones.
func (c *CommandEntry) names() []string {
	var names []string
	for _, name := range append([]string{c.Name}, c.Aliases...) {
		if name = strings.ToLower(strings.TrimSpace(name)); name != "" {
			names = append(names, name)
		}
	}
	return names
}

func (c *CommandEntry) allows(player proxy.Player) bool {
	return c.Permission == "" || player.HasPermission(c.Permission)
}
