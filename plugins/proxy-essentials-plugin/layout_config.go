package proxyessentials

// Layout is a file in the layout folder. It is what the server list shows.
type Layout struct {
	Motd       Motd
	ServerIcon ServerIcon
	PlayerList PlayerList
	Version    Version
}

type Motd struct {
	Enabled    bool       `default:"true"`
	UpdateType UpdateType `default:"RANDOM"`
	// UpdateTime is in ticks. Without it, the text changes with every ping.
	UpdateTime *int64
	Layouts    []MotdEntry
}

func (m *Motd) SetDefaults() { m.Layouts = []MotdEntry{defaultMotdEntry} }

type MotdEntry struct {
	Line1 string
	Line2 string
}

func (e *MotdEntry) SetDefaults() { *e = defaultMotdEntry }

var defaultMotdEntry = MotdEntry{
	Line1: "<center><brand>ꜱɪᴍᴘʟᴇᴄʟᴏᴜᴅ</center>",
	Line2: "<center><muted>A network powered by simplecloud.app</center>",
}

// UpdateType is the order in which the texts change.
type UpdateType string

const (
	UpdateRandom UpdateType = "RANDOM"
	UpdateQueue  UpdateType = "QUEUE"
)

func (UpdateType) Values() []string { return []string{string(UpdateRandom), string(UpdateQueue)} }

type ServerIcon struct {
	Enabled bool   `default:"true"`
	File    string `default:"simplecloud.png"`
}

// PlayerList is shown when the mouse is over the player count.
type PlayerList struct {
	Enabled    bool `default:"true"`
	PlayerList []string
}

func (p *PlayerList) SetDefaults() { p.PlayerList = []string{"", "<muted>simplecloud.app", ""} }

type Version struct {
	Name  VersionName
	Slots Slots
}

// VersionName replaces the player count with a text.
type VersionName struct {
	Enabled bool
	Text    string `default:"Example"`
}

type Slots struct {
	Enabled            bool      `default:"true"`
	Type               SlotsType `default:"REAL"`
	FakeSlots          int       `default:"100"`
	DynamicPlayerRange int       `default:"5"`
}

// SlotsType says which number is shown as the max players.
type SlotsType string

const (
	SlotsReal    SlotsType = "REAL"
	SlotsFake    SlotsType = "FAKE"
	SlotsDynamic SlotsType = "DYNAMIC"
)

func (SlotsType) Values() []string {
	return []string{string(SlotsReal), string(SlotsFake), string(SlotsDynamic)}
}

// maxPlayers returns false if the layout doesn't change the max players.
func (s Slots) maxPlayers(online, counted int) (maxPlayers int, ok bool) {
	if !s.Enabled {
		return 0, false
	}
	switch s.Type {
	case SlotsFake:
		return s.FakeSlots, true
	case SlotsDynamic:
		return online + s.DynamicPlayerRange, true
	default:
		return counted, true
	}
}
