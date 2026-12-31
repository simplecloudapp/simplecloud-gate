package command

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	adventurev1 "buf.build/gen/go/simplecloud/adventure/protocolbuffers/go"
	cloudapi "github.com/simplecloudapp/cloud-api/go"
	"github.com/simplecloudapp/cloud-api/go/generated"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/cloud"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/commands"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/message"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/minimessage"
	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/gate/pkg/command"
	"go.minekube.com/gate/pkg/edition/java/proto/util"
	"google.golang.org/protobuf/proto"
)

// target is a group or a persistent server that players are sent to.
type target struct {
	name string
	// persistentServerID is empty for a group.
	persistentServerID string
}

// target returns the target of the command. It returns nil and tells the sender if there is none.
func (a *application) target(c *command.Context, messages *MessageConfig) (*target, error) {
	name, find := c.String("target"), a.findPersistentServerTarget
	if strings.EqualFold(c.String("targetType"), commands.TargetTypeGroup) {
		find = a.findGroupTarget
	}
	found, err := find(c, name)
	if cloud.IsNotFound(err) {
		messages.Send(c, messages.Command.Player.Error.TargetNotFound, message.Tag("target", name))
		return nil, nil
	}
	return found, err
}

func (a *application) findGroupTarget(ctx context.Context, name string) (*target, error) {
	group, err := a.cloud.FindGroup(ctx, name)
	if err != nil {
		return nil, err
	}
	return &target{name: group.GetName()}, nil
}

func (a *application) findPersistentServerTarget(ctx context.Context, name string) (*target, error) {
	server, err := a.cloud.FindPersistentServer(ctx, name)
	if err != nil {
		return nil, err
	}
	return &target{name: server.GetName(), persistentServerID: server.GetPersistentServerId()}, nil
}

// checkTargetType tells the sender if the target type of the command is wrong.
func checkTargetType(c *command.Context, messages *MessageConfig) bool {
	switch strings.ToLower(c.String("targetType")) {
	case commands.TargetTypeGroup, commands.TargetTypePersistentServer:
		return true
	}
	messages.Send(c, messages.Command.Usage.InvalidTargetType)
	return false
}

func (a *application) listPlayers(c *command.Context, messages *MessageConfig) error {
	texts := messages.Command.Player.List
	players, err := a.playersOfTarget(c, messages)
	if err != nil || players == nil {
		return err
	}
	if len(players) == 0 {
		messages.Send(c, texts.Empty)
		return nil
	}
	slices.SortStableFunc(players, func(a, b cloudapi.Player) int {
		return strings.Compare(strings.ToLower(a.GetName()), strings.ToLower(b.GetName()))
	})
	messages.Send(c, texts.Title, message.Tag("count", len(players)))
	for _, player := range players {
		messages.Send(c, texts.Entry, append(playerTags(&player), message.Tag("value", player.GetConnectedServerName()))...)
	}
	return nil
}

// playersOfTarget returns the players on the target of the command, or all if it has none. It returns nil if the sender
// was already told what is wrong.
func (a *application) playersOfTarget(c *command.Context, messages *MessageConfig) ([]cloudapi.Player, error) {
	if c.String("targetType") == "" {
		return a.playersOn(c, nil)
	}
	if !checkTargetType(c, messages) {
		return nil, nil
	}
	if c.String("target") == "" {
		messages.Send(c, messages.Command.Exception.Syntax, message.Tag("command", "/cloud player list [<group|ps> <target>]"))
		return nil, nil
	}
	target, err := a.target(c, messages)
	if err != nil || target == nil {
		return nil, err
	}
	if target.persistentServerID != "" {
		return a.playersOn(c, identifiers(target.persistentServerID, target.name))
	}
	servers, err := a.cloud.ListServers(c, &cloudapi.ServerQuery{Names: []string{target.name}})
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, server := range servers {
		addServer(names, server)
	}
	return a.playersOn(c, names)
}

// playersOn returns the players on servers or proxies with one of the names, or all players without names. The result is
// never nil if there is no error.
func (a *application) playersOn(ctx context.Context, names map[string]bool) ([]cloudapi.Player, error) {
	players, err := cloud.Result(a.cloud.Players.Online(ctx, ""))
	if err != nil {
		return nil, err
	}
	found := []cloudapi.Player{}
	for _, player := range players {
		if names == nil || names[strings.ToLower(player.GetConnectedServerName())] || names[strings.ToLower(player.GetConnectedProxyName())] {
			found = append(found, player)
		}
	}
	return found, nil
}

// identifiers are the lowercase names by which players or commands can refer to a server.
func identifiers(names ...string) map[string]bool {
	identifiers := map[string]bool{}
	for _, name := range names {
		if name != "" {
			identifiers[strings.ToLower(name)] = true
		}
	}
	return identifiers
}

func addServer(names map[string]bool, server cloud.Server) {
	numbered := ""
	if group := cmp.Or(server.GroupName, server.GroupID); group != "" {
		numbered = fmt.Sprintf("%s-%d", group, server.NumericalID)
	}
	for name := range identifiers(server.ID, server.PersistentServerID, server.PersistentServerName, numbered) {
		names[name] = true
	}
}

// findPlayer returns nil if there is no player with the name.
func (a *application) findPlayer(ctx context.Context, name string) (*cloudapi.Player, error) {
	player, err := a.cloud.FindPlayer(ctx, name)
	if cloud.IsNotFound(err) {
		return nil, nil
	}
	return player, err
}

func (a *application) showPlayer(c *command.Context, messages *MessageConfig) error {
	texts := messages.Command.Player
	name := c.String("player")
	player, err := a.findPlayer(c, name)
	if err != nil {
		return err
	}
	if player == nil {
		messages.Send(c, texts.Error.NotFound, message.Tag("playername", name))
		return nil
	}
	online := "No"
	if player.GetOnline() {
		online = "Yes"
	}
	messages.Send(c, texts.Info.Title, playerTags(player)...)
	for _, entry := range []struct{ key, value string }{
		{"Name", player.GetName()},
		{"Display name", player.GetDisplayName()},
		{"Online", online},
		{"Server", player.GetConnectedServerName()},
		{"Proxy", player.GetConnectedProxyName()},
		{"Online time", durationText(time.Duration(player.GetOnlineTimeSeconds()) * time.Second)},
		{"First seen", player.GetFirstSeen()},
		{"Last seen", player.GetLastSeen()},
	} {
		messages.Send(c, texts.Info.Entry, message.Tag("key", entry.key), message.Tag("value", entry.value))
	}
	return nil
}

func (a *application) sendPlayer(c *command.Context, messages *MessageConfig) error {
	texts := messages.Command.Player
	name := c.String("player")
	if !checkTargetType(c, messages) {
		return nil
	}
	player, err := a.findPlayer(c, name)
	if err != nil {
		return err
	}
	if player == nil {
		messages.Send(c, texts.Error.NotFound, message.Tag("playername", name))
		return nil
	}
	if !player.GetOnline() {
		messages.Send(c, texts.Error.NotOnline, message.Tag("playername", player.GetName()))
		return nil
	}
	target, err := a.target(c, messages)
	if err != nil || target == nil {
		return err
	}
	result, err := a.connect(c, player, target)
	if err != nil {
		return err
	}
	text := texts.Error.SendFailed
	switch result {
	case connected:
		text = texts.Send.Success
	case alreadyConnected:
		text = texts.Error.SameTarget
	case targetNotFound:
		text = texts.Error.TargetNotFound
	case playerNotOnline:
		text = texts.Error.NotOnline
	}
	messages.Send(c, text, append(playerTags(player), message.Tag("target", target.name))...)
	return nil
}

func (a *application) sendAllPlayers(c *command.Context, messages *MessageConfig) error {
	texts := messages.Command.Player
	if !checkTargetType(c, messages) {
		return nil
	}
	target, err := a.target(c, messages)
	if err != nil || target == nil {
		return err
	}
	players, err := a.playersOn(c, nil)
	if err != nil {
		return err
	}
	if len(players) == 0 {
		messages.Send(c, texts.Error.NoOnlinePlayers)
		return nil
	}
	a.sendPlayers(c, messages, players, target, texts.Send.SuccessAll)
	return nil
}

func (a *application) sendPlayersFrom(c *command.Context, messages *MessageConfig) error {
	texts := messages.Command.Player
	source := c.String("source")
	if !checkTargetType(c, messages) {
		return nil
	}
	target, err := a.target(c, messages)
	if err != nil || target == nil {
		return err
	}
	names, err := a.sourceNames(c, source)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		messages.Send(c, texts.Error.SourceNotFound, message.Tag("source", source))
		return nil
	}
	players, err := a.playersOn(c, names)
	if err != nil {
		return err
	}
	if len(players) == 0 {
		messages.Send(c, texts.Error.NoSourcePlayers, message.Tag("source", source))
		return nil
	}
	a.sendPlayers(c, messages, players, target, texts.Send.SuccessFromServer, message.Tag("source", source))
	return nil
}

// sourceNames returns the names of all servers that the source stands for. It can be a server, a group or a persistent
// server.
func (a *application) sourceNames(ctx context.Context, source string) (map[string]bool, error) {
	key := strings.ToLower(source)
	names := map[string]bool{}
	servers, err := a.cloud.ListServers(ctx, nil)
	if err != nil {
		return nil, err
	}
	for _, server := range servers {
		serverNames := map[string]bool{}
		addServer(serverNames, server)
		if serverNames[key] || strings.EqualFold(cmp.Or(server.GroupName, server.GroupID), source) {
			addServer(names, server)
		}
	}
	persistentServers, err := cloud.Result(a.cloud.PersistentServers.List(ctx, nil))
	if err != nil {
		return nil, err
	}
	for _, server := range persistentServers {
		if serverNames := identifiers(server.GetPersistentServerId(), server.GetName()); serverNames[key] {
			for name := range serverNames {
				names[name] = true
			}
		}
	}
	return names, nil
}

// sendPlayers sends the players to the target at the same time and tells the sender how it went.
func (a *application) sendPlayers(
	c *command.Context, messages *MessageConfig, players []cloudapi.Player, target *target,
	success string, tags ...minimessage.Resolver,
) {
	texts := messages.Command.Player.Error
	results := make([]connectResult, len(players))
	_, _ = attempt(len(players), func(i int) (err error) {
		results[i], err = a.connect(c, &players[i], target)
		return err
	})
	sent, there := 0, 0
	for _, result := range results {
		switch result {
		case connected:
			sent++
		case alreadyConnected:
			there++
		}
	}
	text := texts.SendAllFailed
	switch {
	case sent > 0:
		text = success
	case there == len(players):
		text = texts.AllOnTarget
	}
	messages.Send(c, text, append(tags, message.Tag("count", sent), message.Tag("target", target.name))...)
}

// connectResult is how it went to send a player to a target.
type connectResult int

const (
	connectFailed connectResult = iota
	connected
	alreadyConnected
	targetNotFound
	playerNotOnline
)

func (a *application) connect(ctx context.Context, player *cloudapi.Player, target *target) (connectResult, error) {
	var response *generated.ModelsConnectPlayerResponse
	var err error
	if target.persistentServerID != "" {
		response, err = cloud.Result(a.cloud.Players.ConnectToPersistentServer(ctx, player.GetId(), target.persistentServerID))
	} else {
		response, err = cloud.Result(a.cloud.Players.ConnectToGroup(ctx, player.GetId(), target.name, cloudapi.SelectRandom))
	}
	if cloud.IsNotFound(err) {
		if strings.Contains(err.Error(), "Player is not online") {
			return playerNotOnline, nil
		}
		return targetNotFound, nil
	}
	if err != nil {
		return connectFailed, err
	}
	switch response.GetResult() {
	case generated.MODELSCONNECTRESULT_ConnectResultSuccess:
		return connected, nil
	case generated.MODELSCONNECTRESULT_ConnectResultAlreadyConnected:
		return alreadyConnected, nil
	case generated.MODELSCONNECTRESULT_ConnectResultServerNotFound, generated.MODELSCONNECTRESULT_ConnectResultNoServerAvailable:
		return targetNotFound, nil
	}
	return connectFailed, nil
}

func (a *application) messagePlayer(c *command.Context, messages *MessageConfig) error {
	texts := messages.Command.Player
	name, text := c.String("player"), c.String("message")
	if strings.TrimSpace(text) == "" {
		messages.Send(c, texts.Error.MessageEmpty, message.Tag("playername", name))
		return nil
	}
	player, err := a.findPlayer(c, name)
	if err != nil {
		return err
	}
	if player == nil || !player.GetOnline() {
		messages.Send(c, texts.Error.NotOnline, message.Tag("playername", name))
		return nil
	}
	if err := a.publishMessage(player, text); err != nil {
		a.log.Error(err, "could not send a message to a player", "player", player.GetName())
		messages.Send(c, texts.Error.MessageFailed, message.Tag("playername", player.GetName()))
		return nil
	}
	messages.Send(c, texts.Message.Success, playerTags(player)...)
	return nil
}

// publishMessage sends the text without parsing it. The server that the player is on shows it.
func (a *application) publishMessage(player *cloudapi.Player, text string) error {
	var json strings.Builder
	if err := util.LatestJsonCodec().Marshal(&json, &component.Text{Content: text}); err != nil {
		return err
	}
	data, err := proto.Marshal(&adventurev1.SendMessageRequest{
		TargetId: player.GetId(),
		Message:  &adventurev1.AdventureComponent{Json: json.String()},
	})
	if err != nil {
		return err
	}
	connection, err := a.cloud.NATS()
	if err != nil {
		return err
	}
	return connection.Publish(a.cloud.NetworkID()+".adventure.player."+player.GetId()+".message", data)
}

func playerTags(player *cloudapi.Player) []minimessage.Resolver {
	return []minimessage.Resolver{
		message.Tag("playername", player.GetName()), message.Tag("displayname", player.GetDisplayName()),
	}
}

// durationText returns a text such as 1d 2h 0m 5s.
func durationText(duration time.Duration) string {
	seconds := int64(duration / time.Second)
	var parts []string
	for _, unit := range []struct {
		name    string
		seconds int64
	}{{"d", 24 * 60 * 60}, {"h", 60 * 60}, {"m", 60}, {"s", 1}} {
		if value := seconds / unit.seconds; value > 0 || (len(parts) > 0 && seconds > 0) {
			parts = append(parts, fmt.Sprint(value, unit.name))
		}
		seconds %= unit.seconds
	}
	if len(parts) == 0 {
		return "0s"
	}
	return strings.Join(parts, " ")
}
