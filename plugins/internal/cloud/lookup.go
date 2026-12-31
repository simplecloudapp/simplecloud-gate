package cloud

import (
	"context"
	"errors"
	"net/http"
	"strings"

	cloudapi "github.com/simplecloudapp/cloud-api/go"
)

const maxPlayerNameBytes = 16

var errNoPlayerName = &Error{Status: http.StatusNotFound, Err: errors.New("not a player name")}

// FindGroup returns the group with the name. If there is none, it ignores the case.
func (c *Connection) FindGroup(ctx context.Context, name string) (*cloudapi.Group, error) {
	group, err := Result(c.Groups.GetByName(ctx, name))
	if !IsNotFound(err) {
		return group, err
	}
	groups, listErr := Result(c.Groups.List(ctx, nil))
	if listErr != nil {
		return nil, listErr
	}
	for i := range groups {
		if strings.EqualFold(groups[i].GetName(), name) {
			return &groups[i], nil
		}
	}
	return nil, err
}

// FindPersistentServer returns the persistent server with the name. If there is none, it ignores the case.
func (c *Connection) FindPersistentServer(ctx context.Context, name string) (*cloudapi.PersistentServer, error) {
	server, err := Result(c.PersistentServers.GetByName(ctx, name))
	if !IsNotFound(err) {
		return server, err
	}
	servers, listErr := Result(c.PersistentServers.List(ctx, nil))
	if listErr != nil {
		return nil, listErr
	}
	for i := range servers {
		if strings.EqualFold(servers[i].GetName(), name) {
			return &servers[i], nil
		}
	}
	return nil, err
}

// CurrentServer returns the server of this proxy.
func (c *Connection) CurrentServer(ctx context.Context) (Server, error) {
	summary, err := Result(c.Servers.Current(ctx))
	if err != nil {
		return Server{}, err
	}
	return serverFromSummary(summary), nil
}

// FindPlayer returns the player with the name, who doesn't have to be online.
func (c *Connection) FindPlayer(ctx context.Context, name string) (*cloudapi.Player, error) {
	if len(name) > maxPlayerNameBytes {
		return nil, errNoPlayerName
	}
	return Result(c.Players.GetByName(ctx, name))
}
