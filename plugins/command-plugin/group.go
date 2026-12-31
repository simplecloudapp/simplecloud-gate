package command

import (
	"fmt"
	"sync"

	cloudapi "github.com/simplecloudapp/cloud-api/go"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/cloud"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/message"
	"go.minekube.com/gate/pkg/command"
)

func (a *application) listGroups(c *command.Context, messages *MessageConfig) error {
	texts := messages.Command.Group.List
	groups, err := cloud.Result(a.cloud.Groups.List(c, nil))
	if err != nil {
		return err
	}
	if len(groups) == 0 {
		messages.Send(c, texts.Empty)
		return nil
	}
	servers, err := a.cloud.ListRunningServers(c, "")
	if err != nil {
		return err
	}
	online, total := map[string]int{}, map[string]int{}
	for _, server := range servers {
		total[server.GroupID]++
		if server.Online() {
			online[server.GroupID]++
		}
	}
	messages.Send(c, texts.Title, message.Tag("count", len(groups)))
	for _, group := range groups {
		id := group.GetServerGroupId()
		messages.Send(c, texts.Entry,
			message.Tag("group", group.GetName()), message.Tag("online", online[id]), message.Tag("total", total[id]))
	}
	return nil
}

func (a *application) showGroup(c *command.Context, messages *MessageConfig, group *cloudapi.Group) error {
	texts := messages.Command.Group.Info
	servers, err := a.cloud.ListRunningServers(c, group.GetName())
	if err != nil {
		return err
	}
	messages.Send(c, texts.Title, message.Tag("group", group.GetName()))
	for _, entry := range []struct {
		key   string
		value any
	}{
		{"Type", sentence(group.GetType())},
		{"Memory", fmt.Sprintf("%d-%d MB", group.GetMinMemory(), group.GetMaxMemory())},
		{"Max players", group.GetMaxPlayers()},
		{"Running servers", len(servers)},
	} {
		messages.Send(c, texts.Entry, message.Tag("key", entry.key), message.Tag("value", entry.value))
	}
	return nil
}

func (a *application) startGroup(c *command.Context, messages *MessageConfig, group *cloudapi.Group) error {
	texts := messages.Command.Group
	count := max(int(c.Int32("count")), 1)
	started, failure := attempt(count, func(int) error {
		_, err := cloud.Result(a.cloud.Groups.RequestStart(c, group.GetServerGroupId()))
		return err
	})
	name := message.Tag("group", group.GetName())
	switch {
	case failure == nil:
		messages.Send(c, texts.Start.Success, name, message.Tag("count", count))
	case started == 0:
		messages.Send(c, texts.Error.StartFailed, name, message.Tag("reason", cloud.Reason(failure)))
	default:
		messages.Send(c, texts.Start.Partial, name,
			message.Tag("count", started), message.Tag("total", count), message.Tag("reason", cloud.Reason(failure)))
	}
	return nil
}

// stopGroup stops all servers of the group, or only the one with the ID if there is one.
func (a *application) stopGroup(c *command.Context, messages *MessageConfig, group *cloudapi.Group) error {
	texts := messages.Command
	servers, err := a.cloud.ListServers(c, &cloudapi.ServerQuery{Names: []string{group.GetName()}})
	if err != nil {
		return err
	}
	id := c.Int32("id")
	name, idTag := message.Tag("group", group.GetName()), message.Tag("id", id)
	found := false
	var running []cloud.Server
	for _, server := range servers {
		if id != 0 && server.NumericalID != id {
			continue
		}
		found = true
		if !server.Stopping() {
			running = append(running, server)
		}
	}
	switch {
	case id != 0 && !found:
		messages.Send(c, texts.Server.Error.NotFound, name, idTag)
		return nil
	case id != 0 && len(running) == 0:
		messages.Send(c, texts.Server.Error.AlreadyStopping, name, idTag)
		return nil
	case len(running) == 0:
		messages.Send(c, texts.Group.Error.AlreadyEmpty, name)
		return nil
	}
	stopped, failure := attempt(len(running), func(i int) error {
		_, err := cloud.Result(a.cloud.Servers.Stop(c, running[i].ID))
		return err
	})
	switch {
	case failure == nil && id != 0:
		messages.Send(c, texts.Group.Stop.SuccessWithIds, name, message.Tag("ids", id))
	case failure == nil:
		messages.Send(c, texts.Group.Stop.Success, name)
	case stopped == 0:
		messages.Send(c, texts.Group.Error.StopFailed, name, message.Tag("reason", cloud.Reason(failure)))
	default:
		messages.Send(c, texts.Group.Stop.Partial, name,
			message.Tag("count", stopped), message.Tag("total", len(running)), message.Tag("reason", cloud.Reason(failure)))
	}
	return nil
}

// attempt calls do with 0 up to count at the same time. It returns how many calls worked and the first error.
func attempt(count int, do func(i int) error) (succeeded int, failure error) {
	errs := make([]error, count)
	var calls sync.WaitGroup
	for i := range count {
		calls.Go(func() { errs[i] = do(i) })
	}
	calls.Wait()
	for _, err := range errs {
		if err == nil {
			succeeded++
		} else if failure == nil {
			failure = err
		}
	}
	return succeeded, failure
}
