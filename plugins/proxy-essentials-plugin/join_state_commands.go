package proxyessentials

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/cloud"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/commands"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/message"
	"go.minekube.com/gate/pkg/command"
)

func (a *application) listJoinStates(c *command.Context, settings *settings) error {
	texts := settings.messages.Command.JoinState.List.States
	a.send(c, texts.Header)
	for _, state := range settings.config.Joinstates {
		permission := state.Permission.Join
		if strings.TrimSpace(permission) == "" {
			permission = "-"
		}
		a.send(c, texts.Entry, message.Tag("state", state.Name), message.Tag("join_permission", permission))
	}
	return nil
}

func (a *application) showAllJoinStates(c *command.Context, settings *settings) error {
	a.send(c, settings.messages.Command.JoinState.List.Groups.Header)
	groups, err := cloud.Result(a.cloud.Groups.List(c, nil))
	if err != nil {
		return err
	}
	for _, group := range groups {
		a.sendJoinState(c, settings, group.GetName(), a.joinStates.of(cloud.Properties(group.Properties)))
	}
	servers, err := cloud.Result(a.cloud.PersistentServers.List(c, nil))
	if err != nil {
		return err
	}
	for _, server := range servers {
		a.sendJoinState(c, settings, server.GetName(), a.joinStates.of(cloud.Properties(server.Properties)))
	}
	return nil
}

func (a *application) sendJoinState(c *command.Context, settings *settings, target, state string) {
	a.send(c, settings.messages.Command.JoinState.List.Groups.Entry,
		message.Tag("group", target), message.Tag("state", state))
}

func (a *application) showJoinState(c *command.Context, settings *settings) error {
	target, wrong := targetOf(c, settings)
	if wrong != "" {
		a.send(c, wrong)
		return nil
	}
	state, err := a.targetState(c, target)
	if cloud.IsNotFound(err) {
		a.send(c, settings.messages.Command.TargetNotFound, message.Tag("target", target.String()))
		return nil
	}
	if err != nil {
		return err
	}
	a.sendJoinState(c, settings, target.String(), state.name)
	return nil
}

func (a *application) setJoinState(c *command.Context, settings *settings) error {
	target, wrong := targetOf(c, settings)
	if wrong != "" {
		a.send(c, wrong)
		return nil
	}
	texts := settings.messages.Command.JoinState.Server
	if !target.persistent && target.id == 0 {
		texts = settings.messages.Command.JoinState.Group
	}
	wanted := c.String("joinstate")
	if settings.config.joinState(wanted) == nil {
		a.send(c, texts.UpdateFailure)
		return nil
	}
	state, err := a.targetState(c, target)
	if cloud.IsNotFound(err) {
		a.send(c, settings.messages.Command.TargetNotFound, message.Tag("target", target.String()))
		return nil
	}
	unchanged := false
	if err == nil {
		unchanged, err = state.is(c, wanted)
	}
	if unchanged {
		a.send(c, texts.UpdateNoChange)
		return nil
	}
	if err == nil {
		err = state.set(c, wanted)
	}
	if err != nil {
		a.log.Error(err, "could not set a join state", "target", target.String(), "state", wanted)
		a.send(c, texts.UpdateFailure)
		return nil
	}
	a.send(c, texts.UpdateSuccess)
	return nil
}

// target is a group, a server of a group or a persistent server.
type target struct {
	name       string
	persistent bool
	// id is the number of the server, or 0 for the whole group.
	id int32
}

func (t target) String() string {
	if t.id == 0 {
		return t.name
	}
	return fmt.Sprintf("%s-%d", t.name, t.id)
}

func isPersistentServer(c *command.Context) bool {
	return strings.EqualFold(c.String("targetType"), commands.TargetTypePersistentServer)
}

// targetOf returns the target of the command, or the text that says what is wrong with it.
func targetOf(c *command.Context, settings *settings) (target target, wrong string) {
	target.name, target.persistent, target.id = c.String("target"), isPersistentServer(c), c.Int32("id")
	switch {
	case !target.persistent && !strings.EqualFold(c.String("targetType"), commands.TargetTypeGroup):
		return target, settings.messages.Command.InvalidTargetType
	case target.persistent && target.id != 0:
		return target, settings.messages.Command.PersistentServerId
	default:
		return target, ""
	}
}

// targetState is the current join state of a target.
type targetState struct {
	name string
	set  func(ctx context.Context, state string) error
	// servers returns the servers that must have the join state as well. It is nil if there are none.
	servers func(ctx context.Context) ([]cloud.Server, error)
}

func (t targetState) is(ctx context.Context, state string) (bool, error) {
	if t.name != state || t.servers == nil {
		return t.name == state, nil
	}
	servers, err := t.servers(ctx)
	other := slices.ContainsFunc(servers, func(server cloud.Server) bool {
		return textProperty(server.Properties, joinStateProperty) != state
	})
	return err == nil && !other, err
}

func (a *application) targetState(ctx context.Context, target target) (targetState, error) {
	switch {
	case target.persistent:
		server, err := cloud.Result(a.cloud.PersistentServers.GetByName(ctx, target.name))
		if err != nil {
			return targetState{}, err
		}
		return targetState{
			name: a.joinStates.of(cloud.Properties(server.Properties)),
			set: func(ctx context.Context, state string) error {
				return setPersistentServerProperty(ctx, a.cloud, server, joinStateProperty, state)
			},
		}, nil
	case target.id != 0:
		return a.serverState(ctx, target)
	default:
		return a.groupState(ctx, target)
	}
}

func (a *application) serverState(ctx context.Context, target target) (targetState, error) {
	server, err := a.cloud.FindServer(ctx, target.name, target.id)
	if err != nil {
		return targetState{}, err
	}
	state := textProperty(server.Properties, joinStateProperty)
	return targetState{
		name: cmp.Or(state, a.joinStates.of(server.BaseProperties)),
		set: func(ctx context.Context, state string) error {
			return setServerProperty(ctx, a.cloud, server.ID, joinStateProperty, state)
		},
	}, nil
}

func (a *application) groupState(ctx context.Context, target target) (targetState, error) {
	group, err := cloud.Result(a.cloud.Groups.GetByName(ctx, target.name))
	if err != nil {
		return targetState{}, err
	}
	return targetState{
		name: a.joinStates.of(cloud.Properties(group.Properties)),
		set: func(ctx context.Context, state string) error {
			return setGroupProperty(ctx, a.cloud, group, joinStateProperty, state)
		},
		servers: func(ctx context.Context) ([]cloud.Server, error) {
			return a.cloud.ListRunningServers(ctx, target.name)
		},
	}, nil
}
