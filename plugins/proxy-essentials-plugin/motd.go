package proxyessentials

import (
	"math"
	"strings"

	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/minimessage"
	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/common/minecraft/key"
)

const (
	// centerMarker is the insertion of the components that have to be centered.
	centerMarker = "simplecloud:motd_center"
	// motdWidth is the width of the text in the server list, which is 305 pixels without 35 on both sides.
	motdWidth = 305 - 2*35
)

var centerTag = minimessage.Func("center", func(*minimessage.Arguments, *minimessage.Context) (minimessage.Tag, error) {
	marker := centerMarker
	return minimessage.Styling(component.Style{Insertion: &marker}), nil
})

func (a *application) motdText(entry *MotdEntry) component.Component {
	placeholders := append([]minimessage.Resolver{centerTag}, a.placeholders(unknownServer, unknownPing)...)
	return motdLines(a.textWith(placeholders, entry.Line1), a.textWith(placeholders, entry.Line2))
}

func motdLines(line1, line2 component.Component) component.Component {
	return &component.Text{Extra: []component.Component{
		centered(line1, textStyle{}),
		&component.Text{Content: "\n"},
		centered(line2, textStyle{}),
	}}
}

// centered puts spaces before the components that are marked with <center>.
func centered(c component.Component, inherited textStyle) component.Component {
	style := inherited.with(c.Style())
	var children []component.Component
	for _, child := range minimessage.Children(c) {
		children = append(children, centered(child, style))
	}
	c = minimessage.WithChildren(c, children)
	if insertion := c.Style().Insertion; insertion == nil || *insertion != centerMarker {
		return c
	}
	c.Style().Insertion = nil
	if inherited.centered {
		return c
	}
	padding := int(math.Round(float64(motdWidth-textWidth(c, inherited)) / 2))
	if padding <= 0 {
		return c
	}
	return &component.Text{Extra: []component.Component{paddingText(padding), c}}
}

// paddingText is a text with the exact width. A space is 4 pixels wide, and a bold zero-width character 1 pixel.
func paddingText(width int) component.Component {
	part := func(text string, count int, bold component.State) component.Component {
		return &component.Text{Content: strings.Repeat(text, count), S: component.Style{Font: defaultFont, Bold: bold}}
	}
	return &component.Text{Extra: []component.Component{
		part(" ", width/spaceWidth, component.False),
		part(string(zeroWidthNonJoiner), width%spaceWidth, component.True),
	}}
}

// textStyle is what the width of a text depends on.
type textStyle struct {
	font key.Key
	bold bool
	// centered is true inside of <center>.
	centered bool
}

// with returns the style of a component inside of this one.
func (s textStyle) with(style *component.Style) textStyle {
	if style.Font != nil {
		s.font = style.Font
	}
	if style.Bold != component.NotSet {
		s.bold = style.Bold == component.True
	}
	if style.Insertion != nil {
		s.centered = *style.Insertion == centerMarker
	}
	return s
}
