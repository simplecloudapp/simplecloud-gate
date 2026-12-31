// Package message is what the message files of all plugins have in common: the colors, the variables and MiniMessage.
package message

import (
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/minimessage"
	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/gate/pkg/command"
)

// Prefix is the default of the <prefix> variable.
const Prefix = "<brand><b>⚡</b></brand>"

var defaultPalette = map[string]string{
	"brand":       "#3B95FF",
	"interactive": "#62ADFF",
	"highlight":   "#CFE4FF",
	"muted":       "#A1A7B5",
	"separator":   "#5F5F63",
	"info":        "#4FA3FF",
	"success":     "#6AD13C",
	"warning":     "#FF9029",
	"error":       "#FF3B30",
	"mint":        "#1FD98E",
	"violet":      "#9566FF",
	"pink":        "#E94BA6",
	"gold":        "#F2C230",
	"cyan":        "#22C3DB",
	"amber":       "#FFA329",
}

// Config is embedded by the message files.
type Config struct {
	// Palette adds color tags to the default ones or changes them.
	Palette map[string]string
	// Variables are texts that every message can use as a tag.
	Variables map[string]string

	tags []minimessage.Resolver
}

func (c *Config) SetDefaults() {
	c.Variables = map[string]string{"prefix": Prefix}
}

// Validate parses the palette and the variables.
func (c *Config) Validate() error {
	palette := maps.Clone(defaultPalette)
	maps.Copy(palette, c.Palette)
	var colors []minimessage.Resolver
	for name, hex := range palette {
		color, ok := minimessage.ParseHexColor(hex)
		if !ok {
			return fmt.Errorf("palette: %s must be a color like #3B95FF, but is %q", name, hex)
		}
		colors = append(colors, minimessage.Color(name, color))
	}
	c.tags = colors
	for name, text := range c.Variables {
		c.tags = append(c.tags, minimessage.Component(name, parse(text, colors)))
	}
	return nil
}

// Text turns a text of the config into a component. The palette and the variables win over tags with the same name.
func (c *Config) Text(text string, tags ...minimessage.Resolver) component.Component {
	return parse(text, slices.Concat(tags, c.tags))
}

// Send sends a text of the config to a player.
func (c *Config) Send(to command.Source, text string, tags ...minimessage.Resolver) {
	// It only fails if the player has just left.
	_ = to.SendMessage(c.Text(text, tags...))
}

func parse(text string, tags []minimessage.Resolver) component.Component {
	parsed, err := minimessage.Deserialize(text, tags...)
	if err != nil {
		// Only texts with § codes fail. They are shown as they are.
		return &component.Text{Content: text}
	}
	return parsed
}

var playerName = regexp.MustCompile(`^[^<>:'"\\\s]{1,32}$`)

// Tag is a placeholder with a value. The value isn't parsed, so players can't add tags with it.
func Tag(name string, value any) minimessage.Resolver {
	text := fmt.Sprint(value)
	if name == "playername" && playerName.MatchString(text) {
		// Parsed tags also work inside of other tags, such as <head:<playername>>.
		return minimessage.Parsed(name, text)
	}
	return minimessage.Unparsed(name, text)
}
