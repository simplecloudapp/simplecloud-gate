package cloud

import (
	"cmp"
	"errors"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	controllerv2 "buf.build/gen/go/simplecloud/controller/protocolbuffers/go"
	playerv2 "buf.build/gen/go/simplecloud/player/protocolbuffers/go"
	"github.com/robinbraemer/event"
	"go.minekube.com/gate/pkg/edition/java/proxy"
	"go.minekube.com/gate/pkg/edition/java/proxy/player"
	"go.minekube.com/gate/pkg/util/uuid"
	"google.golang.org/protobuf/proto"
)

const (
	requestTimeout = 30 * time.Second
	// loginWait is how long a player waits for the controller before they join a server.
	loginWait = 5 * time.Second
	// loginPriority lets other login listeners run after SimpleCloud knows the player.
	loginPriority = 100
)

// players tells SimpleCloud about the players on this proxy, which the SimpleCloud API plugin does on other proxies.
type players struct {
	connection *Connection
	gate       *proxy.Proxy
	reports    sync.WaitGroup

	mu       sync.Mutex
	sessions map[uuid.UUID]*session
}

type session struct {
	player proxy.Player
	login  time.Time
	// id is empty until the controller accepted the login.
	id string
}

func newPlayers(connection *Connection, gate *proxy.Proxy) *players {
	return &players{connection: connection, gate: gate, sessions: map[uuid.UUID]*session{}}
}

func (p *players) reportSessions() {
	event.Subscribe(p.gate.Event(), loginPriority, func(event *proxy.PostLoginEvent) { p.login(event.Player()) })
	event.Subscribe(p.gate.Event(), 0, func(event *proxy.DisconnectEvent) { p.disconnect(event.Player()) })
	event.Subscribe(p.gate.Event(), 0, func(event *proxy.PlayerSettingsChangedEvent) {
		if session := p.session(event.Player()); session.id != "" {
			p.reportSettings(event.Player(), session.id, event.Settings())
		}
	})
	event.Subscribe(p.gate.Event(), 0, func(event *proxy.ServerConnectedEvent) {
		p.report(event.Player(), "switch", &playerv2.PlayerServerSwitchRequest{
			PlayerId: event.Player().ID().String(), NewServerName: event.Server().ServerInfo().Name(),
		}, &playerv2.PlayerServerSwitchResponse{})
	})
}

// session returns an empty session if the player has none.
func (p *players) session(player proxy.Player) session {
	p.mu.Lock()
	defer p.mu.Unlock()
	if session := p.sessions[player.ID()]; session != nil && session.player == player {
		return *session
	}
	return session{}
}

func (p *players) login(player proxy.Player) {
	p.mu.Lock()
	p.sessions[player.ID()] = &session{player: player, login: time.Now()}
	p.mu.Unlock()

	done := make(chan struct{})
	p.reports.Go(func() {
		defer close(done)
		if err := p.reportLogin(player); err != nil {
			p.connection.log.Error(err, "could not report the login", "player", player.Username())
		}
	})
	select {
	case <-done:
	case <-time.After(loginWait):
	}
}

func (p *players) reportLogin(player proxy.Player) error {
	response := &playerv2.PlayerLoginResponse{}
	err := p.request("login", &playerv2.PlayerLoginRequest{
		UniqueId:           player.ID().String(),
		Name:               player.Username(),
		DisplayName:        player.Username(),
		ConnectedProxyName: cmp.Or(proxyName(), "unknown"),
		AddressHash:        addressHash(player.RemoteAddr().String()),
		ClientVersion:      int32(player.Protocol()),
		OnlineMode:         player.OnlineMode(),
		ClientLanguage:     language(player),
		Texture:            texture(player),
	}, response)
	if err != nil {
		return err
	}
	if !response.GetSuccess() {
		return errors.New(response.GetErrorMessage())
	}
	p.mu.Lock()
	if session := p.sessions[player.ID()]; session != nil && session.player == player {
		session.id = response.GetSessionId()
	}
	p.mu.Unlock()
	if hasSettings(player) {
		p.reportSettings(player, response.GetSessionId(), player.Settings())
	}
	return nil
}

func (p *players) disconnect(player proxy.Player) {
	p.report(player, "disconnect", &playerv2.PlayerDisconnectRequest{PlayerId: player.ID().String()},
		&playerv2.PlayerDisconnectResponse{})
	p.mu.Lock()
	defer p.mu.Unlock()
	if session := p.sessions[player.ID()]; session != nil && session.player == player {
		delete(p.sessions, player.ID())
	}
}

func (p *players) reportSettings(player proxy.Player, sessionID string, settings player.Settings) {
	p.report(player, "settings", &playerv2.UpdateClientSettingsRequest{
		SessionId: sessionID,
		Settings: &playerv2.PlayerClientSettings{
			SessionId:            sessionID,
			ChatMode:             chatMode(settings),
			Locale:               locale(settings),
			MainHand:             mainHand(settings),
			ViewDistance:         int32(settings.ViewDistance()),
			ChatColors:           settings.ChatColors(),
			ClientListingAllowed: settings.ClientListing(),
			SkinParts:            skinParts(settings.SkinParts()),
		},
	}, nil)
}

// answer is what the controller's answers have in common.
type answer interface {
	proto.Message
	GetSuccess() bool
}

// report sends a request without waiting for the answer. It logs if the controller doesn't accept it.
func (p *players) report(player proxy.Player, action string, request proto.Message, response answer) {
	p.reports.Go(func() {
		err := p.request(action, request, response)
		if err == nil && response != nil && !response.GetSuccess() {
			err = errors.New("the controller rejected it")
		}
		if err != nil {
			p.connection.log.Error(err, "could not report a change of a player", "player", player.Username(), "change", action)
		}
	})
}

func (p *players) request(action string, request, response proto.Message) error {
	data, err := proto.Marshal(request)
	if err != nil {
		return err
	}
	reply, err := p.connection.nats.Request(p.connection.NetworkID()+".player."+action, data, requestTimeout)
	if err != nil || response == nil {
		return err
	}
	return proto.Unmarshal(reply.Data, response)
}

// wait gives the reports about the last players time to arrive.
func (p *players) wait(timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for p.count() > 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	done := make(chan struct{})
	go func() {
		p.reports.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Until(deadline)):
	}
}

func (p *players) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.sessions)
}

// snapshot returns the players as the controller compares them with its own list.
func (p *players) snapshot() []*controllerv2.ProxyPresencePlayerSnapshot {
	var snapshots []*controllerv2.ProxyPresencePlayerSnapshot
	for _, player := range p.gate.Players() {
		session := p.session(player)
		snapshot := &controllerv2.ProxyPresencePlayerSnapshot{
			PlayerId:           player.ID().String(),
			Name:               player.Username(),
			DisplayName:        player.Username(),
			ConnectedProxyName: proxyName(),
			ClientLanguage:     language(player),
			ClientVersion:      int32(player.Protocol()),
			OnlineMode:         player.OnlineMode(),
			SessionId:          session.id,
		}
		if !session.login.IsZero() {
			snapshot.LoginTimestampUnixMillis = session.login.UnixMilli()
		}
		if server := player.CurrentServer(); server != nil {
			snapshot.ConnectedServerName = server.Server().ServerInfo().Name()
		}
		snapshots = append(snapshots, snapshot)
	}
	slices.SortFunc(snapshots, func(a, b *controllerv2.ProxyPresencePlayerSnapshot) int {
		return strings.Compare(presenceRecord(a), presenceRecord(b))
	})
	return snapshots
}

// hasSettings reports whether the client already sent its settings.
func hasSettings(p proxy.Player) bool { return p.Settings() != player.DefaultSettings }

func language(player proxy.Player) string { return locale(player.Settings()) }

// locale returns a text such as en_US.
func locale(settings player.Settings) string {
	return strings.ReplaceAll(settings.Locale().String(), "-", "_")
}

func texture(player proxy.Player) string {
	for _, property := range player.GameProfile().Properties {
		if property.Name == "textures" {
			return property.Value
		}
	}
	return ""
}

func chatMode(settings player.Settings) playerv2.ChatMode {
	switch settings.ChatMode() {
	case player.CommandsOnly:
		return playerv2.ChatMode_CHAT_MODE_COMMANDS_ONLY
	case player.Hidden:
		return playerv2.ChatMode_CHAT_MODE_HIDDEN
	default:
		return playerv2.ChatMode_CHAT_MODE_ENABLED
	}
}

func mainHand(settings player.Settings) playerv2.MainHand {
	if settings.MainHand() == player.LeftMainHand {
		return playerv2.MainHand_MAIN_HAND_LEFT
	}
	return playerv2.MainHand_MAIN_HAND_RIGHT
}

func skinParts(parts player.SkinParts) []string {
	var names []string
	for _, part := range []struct {
		name  string
		shown bool
	}{
		{"CAPE", parts.Cape()},
		{"JACKET", parts.Jacket()},
		{"LEFT_SLEEVE", parts.LeftSleeve()},
		{"RIGHT_SLEEVE", parts.RightSleeve()},
		{"LEFT_PANTS", parts.LeftPants()},
		{"RIGHT_PANTS", parts.RightPants()},
		{"HAT", parts.Hat()},
	} {
		if part.shown {
			names = append(names, part.name)
		}
	}
	return names
}

// addressHash is the hashCode of Java's InetSocketAddress, by which the controller recognizes the address.
func addressHash(address string) string {
	parsed, err := netip.ParseAddrPort(address)
	if err != nil {
		return "0"
	}
	hash := int32(parsed.Port())
	ip := parsed.Addr().Unmap()
	for group := range slices.Chunk(ip.AsSlice(), 4) {
		var number int32
		for _, value := range group {
			number <<= 8
			if ip.Is4() {
				number += int32(value)
			} else {
				// Java's bytes are signed, which it only corrects for IPv4.
				number += int32(int8(value))
			}
		}
		hash += number
	}
	return strconv.Itoa(int(hash))
}
