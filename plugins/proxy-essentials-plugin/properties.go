package proxyessentials

import (
	"context"

	cloudapi "github.com/simplecloudapp/cloud-api/go"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/cloud"
)

func setServerProperty(ctx context.Context, connection *cloud.Connection, id, property, value string) error {
	_, err := cloud.Result(connection.Servers.PatchProperties(ctx, id, map[string]any{property: value}))
	return err
}

// setGroupProperty sets the property of the group and of its running servers.
func setGroupProperty(ctx context.Context, connection *cloud.Connection, group *cloudapi.Group, property, value string) error {
	_, err := cloud.Result(connection.Groups.PatchProperties(ctx, group.GetServerGroupId(), map[string]any{property: value}))
	if err != nil {
		return err
	}
	servers, err := connection.ListRunningServers(ctx, group.GetName())
	if err != nil {
		return err
	}
	return setServerProperties(ctx, connection, servers, property, value)
}

// setPersistentServerProperty sets the property of the persistent server and of its running server.
func setPersistentServerProperty(
	ctx context.Context, connection *cloud.Connection, server *cloudapi.PersistentServer, property, value string,
) error {
	id := server.GetPersistentServerId()
	_, err := cloud.Result(connection.PersistentServers.PatchProperties(ctx, id, map[string]any{property: value}))
	if err != nil {
		return err
	}
	servers, err := connection.ListServers(ctx, &cloudapi.ServerQuery{PersistentServerIDs: []string{id}})
	if err != nil {
		return err
	}
	return setServerProperties(ctx, connection, servers, property, value)
}

func setServerProperties(ctx context.Context, connection *cloud.Connection, servers []cloud.Server, property, value string) error {
	for _, server := range servers {
		if server.State == cloud.StateStopped {
			continue
		}
		if err := setServerProperty(ctx, connection, server.ID, property, value); err != nil {
			return err
		}
	}
	return nil
}
