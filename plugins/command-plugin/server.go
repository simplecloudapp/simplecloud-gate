package command

import (
	"cmp"
	"fmt"
	"strings"

	cloudapi "github.com/simplecloudapp/cloud-api/go"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/cloud"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/message"
	"go.minekube.com/gate/pkg/command"
)

func (a *application) listAllServers(c *command.Context, messages *MessageConfig) error {
	return a.listServers(c, messages, "")
}

func (a *application) listGroupServers(c *command.Context, messages *MessageConfig, group *cloudapi.Group) error {
	return a.listServers(c, messages, group.GetName())
}

func (a *application) listServers(c *command.Context, messages *MessageConfig, group string) error {
	texts := messages.Command.Server.List
	servers, err := a.cloud.ListRunningServers(c, group)
	if err != nil {
		return err
	}
	if len(servers) == 0 {
		messages.Send(c, texts.Empty)
		return nil
	}
	messages.Send(c, texts.Title, message.Tag("count", len(servers)))
	for _, server := range servers {
		value := fmt.Sprintf("%d/%d, %s", server.PlayerCount, server.MaxPlayers, strings.ToLower(server.State))
		messages.Send(c, texts.Entry, message.Tag("server", displayName(server)), message.Tag("value", value))
	}
	return nil
}

// displayName uses the IDs if the controller didn't send the names.
func displayName(server cloud.Server) string {
	if server.GroupName == "" && server.GroupID != "" {
		return fmt.Sprintf("%s-%d", server.GroupID, server.NumericalID)
	}
	return cmp.Or(server.Name(), server.PersistentServerID, server.ID)
}

// findServer returns the server of the group with the ID of the command. It returns nil and tells the sender if there
// is none.
func (a *application) findServer(c *command.Context, messages *MessageConfig, group string) (*cloud.Server, error) {
	id := c.Int32("id")
	server, err := a.cloud.FindServer(c, group, id)
	if cloud.IsNotFound(err) {
		messages.Send(c, messages.Command.Server.Error.NotFound, message.Tag("group", group), message.Tag("id", id))
		return nil, nil
	}
	return &server, err
}

func (a *application) showServer(c *command.Context, messages *MessageConfig, group *cloudapi.Group) error {
	texts := messages.Command.Server.Info
	server, err := a.findServer(c, messages, group.GetName())
	if err != nil || server == nil {
		return err
	}
	messages.Send(c, texts.Title, message.Tag("server", fmt.Sprintf("%s-%d", group.GetName(), c.Int32("id"))))
	for _, entry := range []struct{ key, value string }{
		{"State", sentence(server.State)},
		{"Memory", fmt.Sprintf("%d-%d MB", server.MinMemory, server.MaxMemory)},
		{"Players", fmt.Sprintf("%d/%d", server.PlayerCount, server.MaxPlayers)},
	} {
		messages.Send(c, texts.Entry, message.Tag("key", entry.key), message.Tag("value", entry.value))
	}
	return nil
}

func (a *application) startServer(c *command.Context, messages *MessageConfig, group *cloudapi.Group) error {
	texts := messages.Command.Server
	name := message.Tag("group", group.GetName())
	if _, err := cloud.Result(a.cloud.Groups.RequestStart(c, group.GetServerGroupId())); err != nil {
		messages.Send(c, texts.Error.StartFailed, name, message.Tag("reason", cloud.Reason(err)))
		return nil
	}
	messages.Send(c, texts.Start.Requested, name)
	return nil
}

func (a *application) stopServer(c *command.Context, messages *MessageConfig, group *cloudapi.Group) error {
	texts := messages.Command.Server
	server, err := a.findServer(c, messages, group.GetName())
	if err != nil || server == nil {
		return err
	}
	name, id := message.Tag("group", group.GetName()), message.Tag("id", c.Int32("id"))
	if server.Stopping() {
		messages.Send(c, texts.Error.AlreadyStopping, name, id)
		return nil
	}
	if _, err := cloud.Result(a.cloud.Servers.Stop(c, server.ID)); err != nil {
		messages.Send(c, texts.Error.StopFailed, name, id, message.Tag("reason", cloud.Reason(err)))
		return nil
	}
	messages.Send(c, texts.Stop.Success, name, id)
	return nil
}
