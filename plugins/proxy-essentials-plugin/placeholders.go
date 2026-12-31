package proxyessentials

import (
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/message"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/minimessage"
	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/gate/pkg/command"
	"go.minekube.com/gate/pkg/edition/java/proxy"
)

const (
	// unknownServer is the name of the server in texts that don't belong to one.
	unknownServer = "unknown"
	unknownPing   = -1
)

// text turns a text of the configs into a component.
func (a *application) text(text string, tags ...minimessage.Resolver) component.Component {
	return a.textWith(a.placeholders(unknownServer, unknownPing), text, tags...)
}

func (a *application) textWith(placeholders []minimessage.Resolver, text string, tags ...minimessage.Resolver) component.Component {
	return a.settings.Load().messages.Text(text, append(placeholders[:len(placeholders):len(placeholders)], tags...)...)
}

func (a *application) send(to command.Source, text string, tags ...minimessage.Resolver) {
	// It only fails if the player has just left.
	_ = to.SendMessage(a.text(text, tags...))
}

func (a *application) playerText(text, server string, player proxy.Player) component.Component {
	return a.textWith(a.placeholders(server, player.Ping()), text)
}

// placeholders are the tags that all texts can use.
func (a *application) placeholders(server string, ping time.Duration) []minimessage.Resolver {
	settings := a.settings.Load()
	online, maxPlayers := a.playerCount.online(), a.playerCount.maxPlayers()
	if slots, ok := settings.layout(a.layouts.name("")).Version.Slots.maxPlayers(online, maxPlayers); ok {
		maxPlayers = slots
	}
	format := settings.messages.Format
	milliseconds := int64(unknownPing)
	if ping >= 0 {
		milliseconds = ping.Milliseconds()
	}
	return []minimessage.Resolver{
		message.Tag("server_name", server),
		minimessage.Parsed("ping", format.pingColor(milliseconds)+strconv.FormatInt(milliseconds, 10)),
		message.Tag("online_players", online),
		message.Tag("max_players", maxPlayers),
		timeTag("date", format.Date),
		timeTag("time", format.Time),
		environmentTag,
		smallCapsTag,
	}
}

func (f FormatConfig) pingColor(ping int64) string {
	color, reached := "<dark_red>", int64(-1)
	for _, entry := range f.PingColors {
		if start := int64(entry.Ping); start <= ping && start > reached {
			color, reached = entry.Color, start
		}
	}
	return color
}

// timeTag shows the current time. Its argument is a pattern that is used instead of the default one.
func timeTag(name, defaultPattern string) minimessage.Resolver {
	return minimessage.Func(name, func(arguments *minimessage.Arguments, _ *minimessage.Context) (minimessage.Tag, error) {
		pattern := defaultPattern
		if arguments.HasNext() {
			pattern, _ = arguments.Pop("")
		}
		text, err := formatTime(time.Now(), pattern)
		return minimessage.SelfClosing(&component.Text{Content: text}), err
	})
}

// environmentTag is replaced with an environment variable, or with its second argument if the variable isn't set.
var environmentTag = minimessage.Func("env", func(arguments *minimessage.Arguments, _ *minimessage.Context) (minimessage.Tag, error) {
	name, err := arguments.Pop("env name expected")
	if err != nil {
		return minimessage.Tag{}, err
	}
	value, found := os.LookupEnv(name)
	if !found && arguments.HasNext() {
		value, _ = arguments.Pop("")
	}
	return minimessage.Preprocessed(value), nil
})

var smallCapsTag = minimessage.Func("smallcaps", func(*minimessage.Arguments, *minimessage.Context) (minimessage.Tag, error) {
	return minimessage.Modifying(func(c component.Component) component.Component {
		if text, ok := c.(*component.Text); ok {
			text.Content = smallCaps(text.Content)
		}
		return c
	}), nil
})

var smallCapsLetters = []rune("ᴀʙᴄᴅᴇꜰɢʜɪᴊᴋʟᴍɴᴏᴘǫʀꜱᴛᴜᴠᴡxʏᴢ")

func smallCaps(text string) string {
	return strings.Map(func(char rune) rune {
		if lower := unicode.ToLower(char); lower >= 'a' && lower <= 'z' {
			return smallCapsLetters[lower-'a']
		}
		return char
	}, text)
}
