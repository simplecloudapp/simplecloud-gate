// Package cloud is the connection to SimpleCloud, which all plugins of a proxy share.
package cloud

import (
	"context"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-logr/logr"
	"github.com/nats-io/nats.go"
	"github.com/robinbraemer/event"
	cloudapi "github.com/simplecloudapp/cloud-api/go"
	"go.minekube.com/gate/pkg/edition/java/proxy"
)

const (
	defaultComponent = "simplecloud-gate"
	shutdownTimeout  = 3 * time.Second
	// closePriority is lower than that of the plugins, so that they can still use the connection when they stop.
	closePriority = -1000
)

// Connection is a client for SimpleCloud. It also tells SimpleCloud which players are on this proxy.
type Connection struct {
	*cloudapi.Client

	nats        *nats.Conn
	log         logr.Logger
	serverNames atomic.Pointer[ServerNames]
	recent
}

// ServerNames returns the name that a server has on this proxy, or false if it isn't registered.
type ServerNames func(serverID string) (name string, ok bool)

var (
	connectionsMu sync.Mutex
	connections   = map[*proxy.Proxy]*Connection{}
)

// Connect returns the connection of the proxy. The first plugin that needs it opens it.
//
// It also works while SimpleCloud can't be reached. Subscriptions start as soon as the connection is there.
func Connect(ctx context.Context, gate *proxy.Proxy) (*Connection, error) {
	connectionsMu.Lock()
	defer connectionsMu.Unlock()
	if connection := connections[gate]; connection != nil {
		return connection, nil
	}
	connection, err := open(ctx, gate)
	if err != nil {
		return nil, err
	}
	connections[gate] = connection
	return connection, nil
}

// ServerName returns the name that a server has on the proxy, or false if it isn't registered.
func ServerName(gate *proxy.Proxy, serverID string) (name string, ok bool) {
	connectionsMu.Lock()
	connection := connections[gate]
	connectionsMu.Unlock()
	if connection == nil {
		return "", false
	}
	return connection.ServerName(serverID)
}

func open(ctx context.Context, gate *proxy.Proxy) (*Connection, error) {
	log := logr.FromContextOrDiscard(ctx).WithName("simplecloud")
	options := cloudapi.DefaultOptions()
	if options.Component == "" {
		options.Component = defaultComponent
	}
	options.NATSOptions = natsOptions(log)
	client, err := cloudapi.NewClient(options)
	if err != nil {
		return nil, err
	}
	client.Events.SetErrorHandler(func(subject string, err error) {
		log.Error(err, "could not read an event", "subject", subject)
	})
	natsConnection, err := client.NATS()
	if err != nil {
		return nil, err
	}
	connection := &Connection{Client: client, nats: natsConnection, log: log}
	connection.recent = newRecent(connection)
	players := newPlayers(connection, gate)
	if err := connection.start(ctx, players); err != nil {
		client.Close()
		return nil, err
	}
	event.Subscribe(gate.Event(), closePriority, func(*proxy.ShutdownEvent) {
		connectionsMu.Lock()
		delete(connections, gate)
		connectionsMu.Unlock()
		players.wait(shutdownTimeout)
		if err := client.Close(); err != nil {
			log.Error(err, "could not close the connection to SimpleCloud")
		}
	})
	return connection, nil
}

func (c *Connection) start(ctx context.Context, players *players) error {
	if err := players.answerRequests(); err != nil {
		return err
	}
	players.reportSessions()
	if ServerID() == "" {
		return nil
	}
	if err := players.answerPresence(); err != nil {
		return err
	}
	go c.reportHeap(ctx)
	return nil
}

func natsOptions(log logr.Logger) []nats.Option {
	return []nats.Option{
		nats.RetryOnFailedConnect(true),
		nats.IgnoreAuthErrorAbort(),
		nats.ConnectHandler(func(*nats.Conn) { log.Info("connected to SimpleCloud") }),
		nats.ReconnectHandler(func(*nats.Conn) { log.Info("connected to SimpleCloud again") }),
		nats.DisconnectErrHandler(func(_ *nats.Conn, err error) {
			if err != nil {
				log.Error(err, "lost the connection to SimpleCloud, trying to connect again")
			}
		}),
		nats.ErrorHandler(func(_ *nats.Conn, _ *nats.Subscription, err error) {
			log.Error(err, "problem with the connection to SimpleCloud")
		}),
	}
}

// Connected reports whether events arrive right now.
func (c *Connection) Connected() bool { return c.nats.IsConnected() }

// Session returns a number that changes with each new connection, or 0 while there is none.
func (c *Connection) Session() uint64 {
	if !c.Connected() {
		return 0
	}
	return c.nats.Stats().Reconnects + 1
}

// SetServerNames sets how the connection finds the servers that players are sent to.
func (c *Connection) SetServerNames(names ServerNames) { c.serverNames.Store(&names) }

// ServerName returns the name that a server has on this proxy, or false if it isn't registered.
func (c *Connection) ServerName(serverID string) (name string, ok bool) {
	names := c.serverNames.Load()
	if names == nil {
		return "", false
	}
	return (*names)(serverID)
}

// ServerID returns the ID of this proxy, or "" if SimpleCloud didn't start it.
func ServerID() string { return environment("SIMPLECLOUD_UNIQUE_ID") }

// proxyName returns a name such as proxy-1.
func proxyName() string {
	group, number := environment("SIMPLECLOUD_GROUP"), environment("SIMPLECLOUD_NUMERICAL_ID")
	switch {
	case group == "":
		return ServerID()
	case number == "":
		return group
	default:
		return group + "-" + number
	}
}

func environment(name string) string { return strings.TrimSpace(os.Getenv(name)) }
