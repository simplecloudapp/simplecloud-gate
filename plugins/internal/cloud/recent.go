package cloud

import (
	"context"
	"sync"
	"time"

	cloudapi "github.com/simplecloudapp/cloud-api/go"
)

const (
	// recentAge is how old a list can be before it is loaded again.
	recentAge = 2 * time.Second
	// recentWait is how long to wait for a new list before the last one is used.
	recentWait = 500 * time.Millisecond
)

// recent has lists for suggestions. Gate asks for suggestions while it reads the packets of a player, so a slow answer
// of the controller would hold up everything else that the player does.
type recent struct {
	groups            *recentList[cloudapi.Group]
	persistentServers *recentList[cloudapi.PersistentServer]
	servers           *recentList[Server]
	players           *recentList[cloudapi.Player]
}

func newRecent(c *Connection) recent {
	return recent{
		groups: &recentList[cloudapi.Group]{load: func(ctx context.Context) ([]cloudapi.Group, error) {
			return Result(c.Groups.List(ctx, nil))
		}},
		persistentServers: &recentList[cloudapi.PersistentServer]{load: func(ctx context.Context) ([]cloudapi.PersistentServer, error) {
			return Result(c.PersistentServers.List(ctx, nil))
		}},
		servers: &recentList[Server]{load: func(ctx context.Context) ([]Server, error) {
			return c.ListRunningServers(ctx, "")
		}},
		players: &recentList[cloudapi.Player]{load: func(ctx context.Context) ([]cloudapi.Player, error) {
			return Result(c.Players.Online(ctx, ""))
		}},
	}
}

// RecentGroups returns all groups for suggestions.
func (r recent) RecentGroups() []cloudapi.Group { return r.groups.get() }

// RecentPersistentServers returns all persistent servers for suggestions.
func (r recent) RecentPersistentServers() []cloudapi.PersistentServer {
	return r.persistentServers.get()
}

// RecentServers returns all servers that aren't stopped for suggestions.
func (r recent) RecentServers() []Server { return r.servers.get() }

// RecentPlayers returns all online players for suggestions.
func (r recent) RecentPlayers() []cloudapi.Player { return r.players.get() }

// recentList is the last list that the controller sent.
type recentList[T any] struct {
	load func(ctx context.Context) ([]T, error)

	mu       sync.Mutex
	list     []T
	loadedAt time.Time
	loading  bool
}

// get returns a new list, or the last one if the controller is slow or can't be reached, or if the list is already being
// loaded.
func (r *recentList[T]) get() []T {
	if loaded := r.refresh(); loaded != nil {
		select {
		case <-loaded:
		case <-time.After(recentWait):
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.list
}

// refresh loads the list in the background and closes the channel when it is done. It returns nil if the list is still
// new or already being loaded.
func (r *recentList[T]) refresh() <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.loading || time.Since(r.loadedAt) < recentAge {
		return nil
	}
	r.loading = true
	loaded := make(chan struct{})
	go func() {
		defer close(loaded)
		list, err := r.load(context.Background())
		r.mu.Lock()
		defer r.mu.Unlock()
		r.loading = false
		if err == nil {
			r.list, r.loadedAt = list, time.Now()
		}
	}()
	return loaded
}
