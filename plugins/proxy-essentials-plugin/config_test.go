package proxyessentials

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/go-logr/logr"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/config"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/matcher"
	"go.minekube.com/gate/pkg/util/uuid"
)

// decodeDefaults reads a bundled file into file, and an empty one into defaults.
func decodeDefaults(t *testing.T, name string, file, defaults any) string {
	t.Helper()
	contents, err := embedded.ReadFile("defaults/" + name)
	if err != nil {
		t.Fatal(err)
	}
	if err := config.Decode(contents, file); err != nil {
		t.Fatal(err)
	}
	if err := config.Decode(nil, defaults); err != nil {
		t.Fatal(err)
	}
	return string(contents)
}

func TestMissingTextsAreLikeTheBundledFile(t *testing.T) {
	var file, defaults MessageConfig
	decodeDefaults(t, "messages.yml", &file, &defaults)
	// The parsed tags can't be compared.
	file.Config, defaults.Config = MessageConfig{}.Config, MessageConfig{}.Config
	if !reflect.DeepEqual(file, defaults) {
		t.Errorf("got  %+v\nwant %+v", defaults, file)
	}
}

func TestServerNameMatcherInTheBundledConfig(t *testing.T) {
	var bundled, defaults, enabled Config
	contents := decodeDefaults(t, "config.yml", &bundled, &defaults)
	if len(bundled.Tablist) != 1 || bundled.Tablist[0].ServerNameMatcher != nil {
		t.Errorf("got the tab lists %+v", bundled.Tablist)
	}
	contents = strings.NewReplacer(
		"    # server-name-matcher:", "    server-name-matcher:",
		"    #   operation: STARTS_WITH", "      operation: STARTS_WITH",
		"    #   value: lobby", "      value: lobby",
		"    #   negate: false", "      negate: false",
	).Replace(contents)
	if err := config.Decode([]byte(contents), &enabled); err != nil {
		t.Fatal(err)
	}
	want := matcher.Matcher{Operation: matcher.StartsWith, Value: "lobby"}
	if got := enabled.Tablist[0].ServerNameMatcher; got == nil || *got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestBundledLayouts(t *testing.T) {
	files, err := fs.Sub(embedded, "defaults/layout")
	if err != nil {
		t.Fatal(err)
	}
	layouts := loadLayouts(files, logr.Discard())
	if len(layouts) != 2 || layouts["public"] == nil || layouts["maintenance"] == nil {
		t.Fatalf("got the layouts %v", layouts)
	}
	icons, err := fs.Sub(files, "server-icons")
	if err != nil {
		t.Fatal(err)
	}
	for name, layout := range layouts {
		if newServerIcons(icons, logr.Discard()).get(layout.ServerIcon.File) == "" {
			t.Errorf("%s has no server icon", name)
		}
	}
}

func TestBrokenLayoutsAreLeftOut(t *testing.T) {
	layouts := loadLayouts(fstest.MapFS{
		"good.yml":       {Data: []byte("motd: {update-type: QUEUE}")},
		"empty.yml":      {Data: []byte(" \n")},
		"broken.yml":     {Data: []byte("motd: {update-type: SOMETIMES}")},
		"other.txt":      {Data: []byte("text")},
		"folder.yml/a":   {},
		"nested/sub.yml": {Data: []byte("motd: {}")},
	}, logr.Discard())
	if len(layouts) != 1 || layouts["good"].Motd.UpdateType != UpdateQueue {
		t.Errorf("got the layouts %v", layouts)
	}
}

func TestWhitelist(t *testing.T) {
	id, err := uuid.Parse("0a1b2c3d-0000-4000-8000-0123456789ab")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		enabled bool
		player  string
		want    bool
	}{
		{true, "alex", true},
		{true, "0A1B2C3D-0000-4000-8000-0123456789AB", true},
		{true, "Alexander", false},
		{false, "Alex", false},
	} {
		if got := (Whitelist{test.enabled, []string{"Other", test.player}}).contains("Alex", id); got != test.want {
			t.Errorf("%+v: got %v", test, got)
		}
	}
}

func TestSlots(t *testing.T) {
	const online, counted = 12, 250
	for _, test := range []struct {
		slots Slots
		want  int
		ok    bool
	}{
		{Slots{Type: SlotsFake, FakeSlots: 40}, 0, false},
		{Slots{Enabled: true, Type: SlotsReal}, counted, true},
		{Slots{Enabled: true, Type: SlotsFake, FakeSlots: 40}, 40, true},
		{Slots{Enabled: true, Type: SlotsDynamic, DynamicPlayerRange: 3}, online + 3, true},
	} {
		if got, ok := test.slots.maxPlayers(online, counted); got != test.want || ok != test.ok {
			t.Errorf("%+v: got %d %v", test.slots, got, ok)
		}
	}
}

func TestTabListGroupFor(t *testing.T) {
	global, lobby := TabListGroup{Name: "global"}, TabListGroup{Name: "lobby"}
	bedwars := TabListGroup{
		Name: "minigames", ServerNameMatcher: &matcher.Matcher{Operation: matcher.Contains, Value: "bedwars"},
	}
	for _, test := range []struct {
		groups []TabListGroup
		server string
		want   string
	}{
		{[]TabListGroup{global, lobby, bedwars}, "lobby-bedwars-1", "minigames"},
		{[]TabListGroup{global, lobby, bedwars}, "Lobby-1", "lobby"},
		{[]TabListGroup{global, lobby, bedwars}, "skywars-1", "global"},
		{[]TabListGroup{lobby, {Name: "lobby-1"}}, "lobby-1", "lobby-1"},
		{[]TabListGroup{global, {Name: "*"}}, "skywars-1", "*"},
		{[]TabListGroup{bedwars}, "minigames-1", ""},
	} {
		got := ""
		if group := tabListGroupFor(test.groups, test.server); group != nil {
			got = group.Name
		}
		if got != test.want {
			t.Errorf("%s: got %q, want %q", test.server, got, test.want)
		}
	}
}

func TestShortestUpdateTime(t *testing.T) {
	if got := shortestUpdateTime([]TabListGroup{{UpdateTime: 40}, {UpdateTime: 0}, {UpdateTime: 20}}); got != 20 {
		t.Errorf("got %d", got)
	}
	if got := shortestUpdateTime([]TabListGroup{{UpdateTime: 0}, {UpdateTime: -1}}); got != 0 {
		t.Errorf("got %d", got)
	}
}

func TestEntriesTakeTurns(t *testing.T) {
	for _, test := range []struct{ milliseconds, ticks, want int64 }{
		{0, 20, 0}, {999, 20, 0}, {1000, 20, 1}, {2999, 20, 2}, {3000, 20, 0}, {5000, 0, 0},
	} {
		if got := entryAt(time.UnixMilli(test.milliseconds), test.ticks, 3); got != int(test.want) {
			t.Errorf("%+v: got %d", test, got)
		}
	}
}

func TestMotdQueueWithoutTime(t *testing.T) {
	layouts, motd := &layouts{}, Motd{UpdateType: UpdateQueue, Layouts: make([]MotdEntry, 2)}
	var got []int
	for _, name := range []string{"public", "public", "other", "public"} {
		got = append(got, layouts.motdIndex(name, motd, time.Now()))
	}
	if !reflect.DeepEqual(got, []int{0, 1, 0, 0}) {
		t.Errorf("got %v", got)
	}
}

func TestMigrateLegacyFolder(t *testing.T) {
	for name, test := range map[string]struct {
		files map[string]string
		want  map[string]string
	}{
		"moves the folder": {
			map[string]string{"proxy-essentials-velocity/layout/public.yml": "old"},
			map[string]string{"simplecloud-proxy-essentials/layout/public.yml": "old"},
		},
		"replaces an empty folder": {
			map[string]string{"proxy-essentials-velocity/config.yml": "old", "simplecloud-proxy-essentials/": ""},
			map[string]string{"simplecloud-proxy-essentials/config.yml": "old"},
		},
		"keeps a folder in use": {
			map[string]string{"proxy-essentials-velocity/config.yml": "old", "simplecloud-proxy-essentials/config.yml": "new"},
			map[string]string{"proxy-essentials-velocity/config.yml": "old", "simplecloud-proxy-essentials/config.yml": "new"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			parent := t.TempDir()
			for file, contents := range test.files {
				path := filepath.Join(parent, file)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if strings.HasSuffix(file, "/") {
					if err := os.Mkdir(path, 0o755); err != nil {
						t.Fatal(err)
					}
				} else if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			migrateLegacyFolder(filepath.Join(parent, folderName), logr.Discard())
			got := map[string]string{}
			if err := filepath.WalkDir(parent, func(path string, entry fs.DirEntry, err error) error {
				if err != nil || entry.IsDir() {
					return err
				}
				contents, err := os.ReadFile(path)
				name, _ := filepath.Rel(parent, path)
				got[filepath.ToSlash(name)] = string(contents)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Errorf("got %v, want %v", got, test.want)
			}
		})
	}
}
