package proxyessentials

import (
	"slices"

	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/cloud"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/commands"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/message"
	"go.minekube.com/brigodier"
	"go.minekube.com/gate/pkg/command"
)

const (
	permissionHelp          = "simplecloud.proxy-essentials.command.help"
	permissionReload        = "simplecloud.proxy-essentials.command.reload"
	permissionLayoutHelp    = "simplecloud.proxy-essentials.command.layout.help"
	permissionLayoutInfo    = "simplecloud.proxy-essentials.command.layout.info"
	permissionLayoutSet     = "simplecloud.proxy-essentials.command.layout.set"
	permissionJoinStateHelp = "simplecloud.proxy-essentials.command.joinstate.help"
	permissionJoinStateInfo = "simplecloud.proxy-essentials.command.joinstate.info"
	permissionJoinStateSet  = "simplecloud.proxy-essentials.command.joinstate.set"
)

type usage struct{ text, permission, description string }

// These are the rows of the help in their order.
var (
	joinStateUsages = []usage{
		{"joinstate list", permissionJoinStateInfo, "List the join states of all groups"},
		{"joinstate info", permissionJoinStateInfo, "Show the join state of this server"},
		{"joinstate info <group|ps> <target> [id]", permissionJoinStateInfo, "Show the join state of a target"},
		{"joinstate set <group|ps> <target> <joinstate> [id]", permissionJoinStateSet, "Change the join state of a target"},
	}
	layoutUsages = []usage{
		{"layout info [group]", permissionLayoutInfo, "Show the layout of a group"},
		{"layout set <group> <layout>", permissionLayoutSet, "Change the layout of a group"},
	}
	usages = slices.Concat(
		[]usage{{"reload", permissionReload, "Reload the configuration"}}, joinStateUsages, layoutUsages)
)

func (a *application) rootCommand() brigodier.LiteralNodeBuilder {
	return brigodier.Literal("scproxy").
		Requires(commands.Permission(
			permissionHelp, permissionReload, permissionLayoutHelp, permissionLayoutInfo, permissionLayoutSet,
			permissionJoinStateHelp, permissionJoinStateInfo, permissionJoinStateSet)).
		Executes(a.help(permissionHelp, rootHelp)).
		Then(brigodier.Literal("help").Requires(commands.Permission(permissionHelp)).Executes(a.help(permissionHelp, rootHelp))).
		Then(a.joinStateCommand()).
		Then(a.layoutCommand()).
		Then(brigodier.Literal("reload").Requires(commands.Permission(permissionReload)).Executes(a.run(a.reload)))
}

func (a *application) joinStateCommand() brigodier.LiteralNodeBuilder {
	id := func() brigodier.ArgumentNodeBuilder {
		return commands.ServerIDArgument(a.cloud, func(c *command.Context) string {
			if isPersistentServer(c) {
				return ""
			}
			return c.String("target")
		})
	}
	state := brigodier.Argument("joinstate", brigodier.SingleWord).
		Suggests(commands.Suggest(func(*command.Context) []string {
			var names []string
			for _, state := range a.settings.Load().config.Joinstates {
				names = append(names, state.Name)
			}
			return names
		}))
	return brigodier.Literal("joinstate").
		Requires(commands.Permission(permissionJoinStateHelp, permissionJoinStateInfo, permissionJoinStateSet)).
		Executes(a.help(permissionJoinStateHelp, joinStateHelp)).
		Then(brigodier.Literal("help").Requires(commands.Permission(permissionJoinStateHelp)).
			Executes(a.help(permissionJoinStateHelp, joinStateHelp))).
		Then(brigodier.Literal("info").Requires(commands.Permission(permissionJoinStateInfo)).
			Executes(a.run(a.showAllJoinStates)).
			Then(commands.TargetTypeArgument().
				Then(commands.TargetArgument(a.cloud).Executes(a.run(a.showJoinState)).
					Then(id().Executes(a.run(a.showJoinState)))))).
		Then(brigodier.Literal("list").Requires(commands.Permission(permissionJoinStateInfo)).
			Executes(a.run(a.listJoinStates))).
		Then(brigodier.Literal("set").Requires(commands.Permission(permissionJoinStateSet)).
			Then(commands.TargetTypeArgument().
				Then(commands.TargetArgument(a.cloud).
					Then(state.Executes(a.run(a.setJoinState)).
						Then(id().Executes(a.run(a.setJoinState)))))))
}

func (a *application) layoutCommand() brigodier.LiteralNodeBuilder {
	layout := brigodier.Argument("layout", brigodier.SingleWord).
		Suggests(commands.Suggest(func(*command.Context) []string { return a.settings.Load().layoutNames() }))
	return brigodier.Literal("layout").
		Requires(commands.Permission(permissionLayoutHelp, permissionLayoutInfo, permissionLayoutSet)).
		Executes(a.help(permissionLayoutHelp, layoutHelp)).
		Then(brigodier.Literal("help").Requires(commands.Permission(permissionLayoutHelp)).
			Executes(a.help(permissionLayoutHelp, layoutHelp))).
		Then(brigodier.Literal("info").Requires(commands.Permission(permissionLayoutInfo)).
			Executes(a.run(a.showInitialLayout)).
			Then(commands.GroupArgument(a.cloud).Executes(a.run(a.showLayout)))).
		Then(brigodier.Literal("set").Requires(commands.Permission(permissionLayoutSet)).
			Then(commands.GroupArgument(a.cloud).
				Then(layout.Executes(a.run(a.setLayout)))))
}

// handler runs a command with the current settings.
type handler func(c *command.Context, settings *settings) error

// run turns the handler into a command. If it returns an error, the sender only gets a general text.
func (a *application) run(handler handler) brigodier.Command {
	return command.Command(func(c *command.Context) error {
		settings := a.settings.Load()
		if err := handler(c, settings); err != nil {
			a.log.Error(err, "a command failed", "command", c.Input)
			a.send(c, settings.messages.Command.Failure)
		}
		return nil
	})
}

func rootHelp(texts CommandMessages) (HelpMessages, []usage) { return texts.Help, usages }

func joinStateHelp(texts CommandMessages) (HelpMessages, []usage) {
	return texts.JoinState.Help, joinStateUsages
}

func layoutHelp(texts CommandMessages) (HelpMessages, []usage) {
	return texts.Layout.Help, layoutUsages
}

// help shows a list of commands. It checks the permission itself, because the command can also be reached with the
// permission for one of its subcommands.
func (a *application) help(permission string, list func(CommandMessages) (HelpMessages, []usage)) brigodier.Command {
	return a.run(func(c *command.Context, settings *settings) error {
		texts := settings.messages.Command
		if !c.Source.HasPermission(permission) {
			a.send(c, texts.Exception.Permission)
			return nil
		}
		help, rows := list(texts)
		var shown []string
		for _, usage := range rows {
			// The other lists show all commands.
			if permission != permissionHelp || c.Source.HasPermission(usage.permission) {
				shown = append(shown, usage.text)
			}
		}
		a.send(c, help.Header)
		for _, row := range help.Rows(&settings.messages.Config, "/scproxy", shown) {
			_ = c.SendMessage(row)
		}
		return nil
	})
}

func (a *application) reload(c *command.Context, settings *settings) error {
	a.send(c, settings.messages.Command.Reload.Start)
	if err := a.load(); err != nil {
		a.log.Error(err, "could not reload the configs, the old ones stay in use")
		a.send(c, settings.messages.Command.Reload.Failure, message.Tag("reason", err))
		return nil
	}
	a.send(c, a.settings.Load().messages.Command.Reload.Success)
	return nil
}

func (a *application) showInitialLayout(c *command.Context, settings *settings) error {
	a.sendLayout(c, settings, "default", settings.config.InitialLayout)
	return nil
}

func (a *application) showLayout(c *command.Context, settings *settings) error {
	name := c.String("group")
	group, err := cloud.Result(a.cloud.Groups.GetByName(c, name))
	if cloud.IsNotFound(err) {
		a.send(c, settings.messages.Command.TargetNotFound, message.Tag("target", name))
		return nil
	}
	if err != nil {
		return err
	}
	properties := cloud.Properties(group.Properties)
	layout := settings.config.forcedLayout(a.joinStates.of(properties))
	if layout == "" {
		layout = textProperty(properties, layoutProperty)
	}
	if layout == "" {
		layout = settings.config.InitialLayout
	}
	a.sendLayout(c, settings, name, layout)
	return nil
}

func (a *application) sendLayout(c *command.Context, settings *settings, group, layout string) {
	texts := settings.messages.Command.Layout.Info
	a.send(c, texts.Header, message.Tag("group", group))
	a.send(c, texts.Entry, message.Tag("layout", layout))
}

func (a *application) setLayout(c *command.Context, settings *settings) error {
	texts := settings.messages.Command.Layout.Set
	name, layout := c.String("group"), c.String("layout")
	if settings.layouts[layout] == nil {
		a.send(c, texts.UpdateFailure)
		return nil
	}
	group, err := cloud.Result(a.cloud.Groups.GetByName(c, name))
	switch {
	case cloud.IsNotFound(err):
		a.send(c, settings.messages.Command.TargetNotFound, message.Tag("target", name))
		return nil
	case err == nil && textProperty(cloud.Properties(group.Properties), layoutProperty) == layout:
		a.send(c, texts.UpdateNoChange)
		return nil
	case err == nil:
		err = setGroupProperty(c, a.cloud, group, layoutProperty, layout)
	}
	if err != nil {
		a.log.Error(err, "could not set the layout of a group", "group", name, "layout", layout)
		a.send(c, texts.UpdateFailure)
		return nil
	}
	a.send(c, texts.UpdateSuccess)
	return nil
}
