package cloud

import (
	"context"
	"hash/fnv"
	"strings"

	controllerv2 "buf.build/gen/go/simplecloud/controller/protocolbuffers/go"
	playerv2 "buf.build/gen/go/simplecloud/player/protocolbuffers/go"
	"github.com/nats-io/nats.go"
	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/gate/pkg/edition/java/proto/util"
	"go.minekube.com/gate/pkg/edition/java/proxy"
	"go.minekube.com/gate/pkg/util/uuid"
	"google.golang.org/protobuf/proto"
)

// answerRequests lets SimpleCloud and other plugins kick players and send them to servers.
func (p *players) answerRequests() error {
	subject := p.connection.NetworkID() + ".player.*."
	if err := Subscribed(p.connection.nats.Subscribe(subject+"kick", func(message *nats.Msg) { go p.kick(message) })); err != nil {
		return err
	}
	return Subscribed(p.connection.nats.Subscribe(subject+"connect", func(message *nats.Msg) { go p.connect(message) }))
}

// find returns nil if the player isn't on this proxy. Then another proxy answers the request.
func (p *players) find(id string) (proxy.Player, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return nil, err
	}
	return p.gate.Player(parsed), nil
}

func (p *players) kick(message *nats.Msg) {
	success := false
	request := &playerv2.KickPlayerRequest{}
	if err := proto.Unmarshal(message.Data, request); err == nil {
		player, err := p.find(request.GetPlayerId())
		if err == nil && player == nil {
			return
		}
		if reason, reasonErr := kickReason(request); err == nil && reasonErr == nil {
			player.Disconnect(reason)
			success = true
		}
	}
	p.respond(message, &playerv2.KickPlayerResponse{Success: success})
}

func kickReason(request *playerv2.KickPlayerRequest) (component.Component, error) {
	json := request.GetReason().GetJson()
	if strings.TrimSpace(json) == "" {
		return &component.Text{}, nil
	}
	return util.LatestJsonCodec().Unmarshal([]byte(json))
}

func (p *players) connect(message *nats.Msg) {
	result := playerv2.ConnectResult_CONNECT_RESULT_FAILED
	request := &playerv2.ConnectPlayerRequest{}
	if err := proto.Unmarshal(message.Data, request); err == nil {
		player, err := p.find(request.GetPlayerId())
		if err == nil && player == nil {
			return
		}
		if err == nil {
			result = p.connectTo(player, request)
		}
	}
	p.respond(message, &playerv2.ConnectPlayerResponse{Result: result})
}

func (p *players) connectTo(player proxy.Player, request *playerv2.ConnectPlayerRequest) playerv2.ConnectResult {
	name, found := request.GetServerName(), true
	if id := request.GetServerId(); id != "" {
		name, found = p.connection.ServerName(id)
	}
	server := p.gate.Server(name)
	if !found || server == nil {
		return playerv2.ConnectResult_CONNECT_RESULT_SERVER_NOT_FOUND
	}
	result, err := player.CreateConnectionRequest(server).Connect(context.Background())
	switch {
	case err != nil:
		return playerv2.ConnectResult_CONNECT_RESULT_FAILED
	case result.Status().Successful():
		return playerv2.ConnectResult_CONNECT_RESULT_SUCCESS
	case result.Status().AlreadyConnected():
		return playerv2.ConnectResult_CONNECT_RESULT_ALREADY_CONNECTED
	default:
		return playerv2.ConnectResult_CONNECT_RESULT_FAILED
	}
}

// answerPresence lets the controller check whether it knows the same players as this proxy.
func (p *players) answerPresence() error {
	subject := p.connection.NetworkID() + ".server." + ServerID() + ".presence.compare"
	return Subscribed(p.connection.nats.Subscribe(subject, func(message *nats.Msg) {
		request := &controllerv2.PresenceCompareRequest{}
		if err := proto.Unmarshal(message.Data, request); err != nil {
			p.connection.log.Error(err, "could not read the request to compare the players")
			return
		}
		players := p.snapshot()
		if presenceHash(players) == request.GetHash() {
			p.respond(message, &controllerv2.ProxyPresenceCompareResponse{Match: true})
			return
		}
		p.respond(message, &controllerv2.ProxyPresenceCompareResponse{Players: players})
	}))
}

func presenceRecord(player *controllerv2.ProxyPresencePlayerSnapshot) string {
	return player.GetPlayerId() + "\x1f" + player.GetConnectedServerName()
}

func presenceHash(players []*controllerv2.ProxyPresencePlayerSnapshot) uint32 {
	if len(players) == 0 {
		return 0
	}
	hash := fnv.New32a()
	for _, player := range players {
		hash.Write([]byte(presenceRecord(player)))
	}
	return hash.Sum32()
}

func (p *players) respond(message *nats.Msg, response proto.Message) {
	if message.Reply == "" {
		return
	}
	data, err := proto.Marshal(response)
	if err == nil {
		err = message.Respond(data)
	}
	if err != nil {
		p.connection.log.Error(err, "could not answer a request", "subject", message.Subject)
	}
}
