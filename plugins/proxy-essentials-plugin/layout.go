package proxyessentials

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"maps"
	"math/rand/v2"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-logr/logr"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/cloud"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/config"
)

// layoutProperty has the name of the layout of a group or server in SimpleCloud.
const layoutProperty = "motd-layout"

// loadLayouts returns the layouts by the names of their files. It leaves out broken files.
func loadLayouts(files fs.FS, log logr.Logger) map[string]*Layout {
	names, err := fs.Glob(files, "*.yml")
	if err != nil {
		log.Error(err, "could not list the layouts")
	}
	loaded := map[string]*Layout{}
	for _, name := range names {
		if info, err := fs.Stat(files, name); err == nil && info.IsDir() {
			continue
		}
		layout, err := loadLayout(files, name)
		if err != nil {
			log.Error(err, "could not load a layout", "file", name)
			continue
		}
		loaded[strings.TrimSuffix(name, path.Ext(name))] = layout
	}
	return loaded
}

func loadLayout(files fs.FS, name string) (*Layout, error) {
	contents, err := fs.ReadFile(files, name)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(contents)) == 0 {
		return nil, errors.New("the file is empty")
	}
	layout := &Layout{}
	return layout, config.Decode(contents, layout)
}

// layout returns the layout with the name, or the default one.
func (s *settings) layout(name string) *Layout {
	if layout := s.layouts[name]; layout != nil {
		return layout
	}
	return defaultLayout
}

var defaultLayout = func() *Layout {
	layout := &Layout{}
	if err := config.Decode(nil, layout); err != nil {
		panic(err)
	}
	return layout
}()

func (s *settings) layoutNames() []string { return slices.Collect(maps.Keys(s.layouts)) }

// firstLayout returns the first name that belongs to a layout, or "".
func (s *settings) firstLayout(names ...string) string {
	for _, name := range names {
		if s.layouts[name] != nil {
			return name
		}
	}
	return ""
}

// layouts chooses what the server list shows.
type layouts struct {
	cloud      *cloud.Connection
	joinStates *joinStates
	settings   *atomic.Pointer[settings]
	log        logr.Logger

	// own is the layout of this proxy, or nil if it has none.
	own atomic.Pointer[string]

	mu sync.Mutex
	// pings counts the pings of each layout.
	pings map[string]int
}

// load asks the controller for the layout of this proxy.
func (l *layouts) load(ctx context.Context) error {
	server, err := l.cloud.CurrentServer(ctx)
	if err != nil {
		return err
	}
	layout := textProperty(server.Properties, layoutProperty)
	if layout == "" && server.GroupName != "" {
		group, err := cloud.Result(l.cloud.Groups.GetByName(ctx, server.GroupName))
		if err != nil {
			return err
		}
		layout = textProperty(cloud.Properties(group.Properties), layoutProperty)
	}
	l.set(layout)
	return nil
}

// update follows a change of this proxy in SimpleCloud.
func (l *layouts) update(server cloud.Server) {
	l.set(textProperty(server.Properties, layoutProperty))
}

func (l *layouts) set(layout string) {
	if layout == "" {
		return
	}
	if previous := l.own.Swap(&layout); previous != nil && *previous != layout {
		l.log.Info("the layout changed", "layout", layout)
	}
}

// name returns the name of the layout to show. The domain is what the player entered, or "" if it isn't known.
func (l *layouts) name(domain string) string {
	settings := l.settings.Load()
	own := ""
	if layout := l.own.Load(); layout != nil {
		own = *layout
	}
	initial := settings.config.InitialLayout
	layout := settings.firstLayout(
		l.ofDomain(settings, domain), settings.config.forcedLayout(l.joinStates.ofProxy()), own, initial)
	if layout == "" {
		return initial
	}
	return layout
}

// ofDomain returns "" if the domain has no layout.
func (l *layouts) ofDomain(settings *settings, domain string) string {
	for _, route := range settings.config.Domains {
		if !strings.EqualFold(route.Domain, domain) {
			continue
		}
		state := l.joinStates.ofTarget(route.Target)
		if state == "" {
			return ""
		}
		rule := slices.IndexFunc(route.Rules, func(rule DomainRule) bool { return rule.State == state })
		layout := ""
		if rule != -1 {
			layout = route.Rules[rule].Layout
		}
		return settings.firstLayout(layout, settings.config.forcedLayout(state), settings.config.InitialLayout)
	}
	return ""
}

// motd returns the text to show right now, or nil if there is none.
func (l *layouts) motd(name string, motd Motd) *MotdEntry {
	if !motd.Enabled || len(motd.Layouts) == 0 {
		return nil
	}
	return &motd.Layouts[l.motdIndex(name, motd, time.Now())]
}

func (l *layouts) motdIndex(name string, motd Motd, now time.Time) int {
	count := len(motd.Layouts)
	switch {
	case motd.UpdateTime == nil && motd.UpdateType == UpdateRandom:
		return rand.IntN(count)
	case motd.UpdateTime == nil:
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.pings == nil {
			l.pings = map[string]int{}
		}
		l.pings[name]++
		return (l.pings[name] - 1) % count
	case motd.UpdateType == UpdateRandom && *motd.UpdateTime > 0:
		return kotlinRandom(now.UnixMilli()/(*motd.UpdateTime*tick.Milliseconds()), count)
	default:
		return entryAt(now, *motd.UpdateTime, count)
	}
}

// entryAt returns the index of the entry to show at the time, if each one is shown for the given ticks. All proxies show
// the same entry at the same time. If ticks isn't positive, it is always the first one.
func entryAt(now time.Time, ticks int64, count int) int {
	if ticks <= 0 {
		return 0
	}
	return int(now.UnixMilli() / (ticks * tick.Milliseconds()) % int64(count))
}

// kotlinRandom returns the same number below the limit for a seed as Kotlin's Random(seed).nextInt(limit), so that all
// proxies show the same text at the same time, also those that don't run on Gate.
func kotlinRandom(seed int64, limit int) int {
	first, second := uint32(seed), uint32(seed>>32)
	state := [5]uint32{first, second, 0, 0, ^first}
	added := first<<10 ^ second>>4
	next := func() uint32 {
		mixed := state[0] ^ state[0]>>2
		mixed ^= mixed << 1
		last := state[4]
		mixed ^= last ^ last<<4
		state = [5]uint32{state[1], state[2], state[3], last, mixed}
		added += 362437
		return mixed + added
	}
	for range 64 {
		next()
	}
	bound := int32(limit)
	if bound&-bound == bound {
		// For a power of two, the highest bits are the number.
		return int(uint64(next()) * uint64(bound) >> 32)
	}
	for {
		bits := int32(next() >> 1)
		// The sum overflows for the few numbers at the end that would make some results more likely.
		if number := bits % bound; bits-number+(bound-1) >= 0 {
			return int(number)
		}
	}
}
