package commands

import (
	"strconv"
	"strings"

	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/cloud"
	"go.minekube.com/brigodier"
	"go.minekube.com/gate/pkg/command"
)

// What players enter to choose between a group and a persistent server.
const (
	TargetTypeGroup            = "group"
	TargetTypePersistentServer = "ps"
)

// Without an answer of the controller there are no suggestions.

// GroupArgument is the name of a group.
func GroupArgument(connection *cloud.Connection) brigodier.ArgumentNodeBuilder {
	return brigodier.Argument("group", brigodier.SingleWord).
		Suggests(Suggest(func(c *command.Context) []string { return groupNames(c, connection) }))
}

// TargetTypeArgument says whether the next argument is a group or a persistent server.
func TargetTypeArgument() brigodier.ArgumentNodeBuilder {
	return brigodier.Argument("targetType", brigodier.SingleWord).
		Suggests(Suggest(func(*command.Context) []string {
			return []string{TargetTypeGroup, TargetTypePersistentServer}
		}))
}

// TargetArgument is the name of a group or a persistent server.
func TargetArgument(connection *cloud.Connection) brigodier.ArgumentNodeBuilder {
	return brigodier.Argument("target", brigodier.SingleWord).
		Suggests(Suggest(func(c *command.Context) []string {
			switch strings.ToLower(c.String("targetType")) {
			case TargetTypeGroup:
				return groupNames(c, connection)
			case TargetTypePersistentServer:
				servers, _, _ := connection.PersistentServers.List(c, nil)
				var names []string
				for _, server := range servers {
					names = append(names, server.GetName())
				}
				return names
			}
			return nil
		}))
}

// ServerIDArgument is the number of a server. Group returns the name of its group.
func ServerIDArgument(connection *cloud.Connection, group func(c *command.Context) string) brigodier.ArgumentNodeBuilder {
	return brigodier.Argument("id", &brigodier.Int32ArgumentType{Min: 1, Max: brigodier.MaxInt32}).
		Suggests(Suggest(func(c *command.Context) []string {
			name := group(c)
			if name == "" {
				return nil
			}
			servers, _ := connection.ListRunningServers(c, name)
			var ids []string
			for _, server := range servers {
				ids = append(ids, strconv.Itoa(int(server.NumericalID)))
			}
			return ids
		}))
}

func groupNames(c *command.Context, connection *cloud.Connection) []string {
	groups, _, _ := connection.Groups.List(c, nil)
	var names []string
	for _, group := range groups {
		names = append(names, group.GetName())
	}
	return names
}
