package command

import (
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/commands"
	"go.minekube.com/brigodier"
	"go.minekube.com/gate/pkg/command"
)

// Without an answer of the controller there are no suggestions.

func (a *application) groupArgument() brigodier.ArgumentNodeBuilder {
	return commands.GroupArgument(a.cloud)
}

func (a *application) idArgument() brigodier.ArgumentNodeBuilder {
	return commands.ServerIDArgument(a.cloud, func(c *command.Context) string { return c.String("group") })
}

func (a *application) playerArgument() brigodier.ArgumentNodeBuilder {
	return brigodier.Argument("player", brigodier.SingleWord).
		Suggests(commands.Suggest(func(c *command.Context) []string {
			players, _, _ := a.cloud.Players.Online(c, "")
			var names []string
			for _, player := range players {
				names = append(names, player.GetName())
			}
			return names
		}))
}

func (a *application) sourceArgument() brigodier.ArgumentNodeBuilder {
	return brigodier.Argument("source", brigodier.SingleWord).
		Suggests(commands.Suggest(func(c *command.Context) []string {
			servers, _ := a.cloud.ListRunningServers(c, "")
			var names []string
			for _, server := range servers {
				if name := server.Name(); name != "" {
					names = append(names, name)
				}
			}
			return names
		}))
}
