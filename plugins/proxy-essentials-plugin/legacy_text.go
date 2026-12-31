package proxyessentials

import (
	"math"
	"strings"

	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/minimessage"
	"go.minekube.com/common/minecraft/color"
	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/common/minecraft/key"
)

// legacyText writes the component with § codes, which some parts of the server list still need. There, only the 16 named
// colors exist, so the others become the most similar one.
func legacyText(c component.Component) string {
	writer := &legacyWriter{}
	writer.write(c, legacyStyle{})
	return writer.text.String()
}

// legacyCodes are the codes of color.NamesOrder.
const legacyCodes = "0123456789abcdef"

// decorationCodes are the codes of the decorations in legacyStyle.
const decorationCodes = "klmno"

type legacyStyle struct {
	// color is 0 if there is none.
	color       byte
	decorations [len(decorationCodes)]bool
}

func (s legacyStyle) with(style *component.Style) legacyStyle {
	if style.Color != nil {
		s.color = legacyColor(style.Color)
	}
	for i, state := range []component.State{
		style.Obfuscated, style.Bold, style.Strikethrough, style.Underlined, style.Italic,
	} {
		if state != component.NotSet {
			s.decorations[i] = state == component.True
		}
	}
	return s
}

type legacyWriter struct {
	text    strings.Builder
	written legacyStyle
}

func (w *legacyWriter) write(c component.Component, inherited legacyStyle) {
	style := inherited.with(c.Style())
	if text := plainText(c); text != "" {
		w.writeStyle(style)
		w.text.WriteString(text)
	}
	for _, child := range minimessage.Children(c) {
		w.write(child, style)
	}
}

func (w *legacyWriter) writeStyle(style legacyStyle) {
	removed := false
	for i, written := range w.written.decorations {
		removed = removed || written && !style.decorations[i]
	}
	// A decoration can only be removed with a color or a reset, which remove all of them.
	if removed || style.color != w.written.color {
		w.written = legacyStyle{color: style.color}
		if style.color == 0 {
			w.writeCode('r')
		} else {
			w.writeCode(style.color)
		}
	}
	for i, wanted := range style.decorations {
		if wanted && !w.written.decorations[i] {
			w.writeCode(decorationCodes[i])
			w.written.decorations[i] = true
		}
	}
}

func (w *legacyWriter) writeCode(code byte) {
	w.text.WriteString("§")
	w.text.WriteByte(code)
}

// plainText returns the text of the component itself, without its children.
func plainText(c component.Component) string {
	switch c := c.(type) {
	case *component.Text:
		return c.Content
	case *component.Translation:
		return translationText(c)
	case *component.Keybind:
		return c.Key
	case *component.Selector:
		return c.Pattern
	case *component.Object:
		return objectText(c)
	}
	return ""
}

func objectText(object *component.Object) string {
	switch contents := object.Contents.(type) {
	case *component.SpriteObjectContents:
		if atlas := key.Minimal(contents.Atlas); atlas != "blocks" {
			return "[" + key.Minimal(contents.Sprite) + "@" + atlas + "]"
		}
		return "[" + key.Minimal(contents.Sprite) + "]"
	case *component.PlayerHeadObjectContents:
		if contents.Profile == nil || contents.Profile.Name == "" {
			return "[unknown player head]"
		}
		return "[" + contents.Profile.Name + " head]"
	}
	return ""
}

func legacyColor(c color.Color) byte {
	nearest, shortest := 0, float32(math.MaxFloat32)
	for i, named := range color.NamesOrder {
		if distance := colorDistance(c, named); distance < shortest {
			nearest, shortest = i, distance
		}
	}
	return legacyCodes[nearest]
}

// colorDistance says how different two colors look. The hue counts the most.
func colorDistance(a, b color.Color) float32 {
	hueA, saturationA, valueA := hsv(a)
	hueB, saturationB, valueB := hsv(b)
	hue := max(hueA-hueB, hueB-hueA)
	hue = 3 * min(hue, 1-hue)
	saturation, value := saturationA-saturationB, valueA-valueB
	return hue*hue + saturation*saturation + value*value
}

func hsv(c color.Color) (hue, saturation, value float32) {
	r, g, b, _ := c.RGBA()
	red, green, blue := float32(r>>8)/255, float32(g>>8)/255, float32(b>>8)/255
	value = max(red, green, blue)
	delta := value - min(red, green, blue)
	if delta == 0 {
		return 0, 0, value
	}
	switch value {
	case red:
		hue = (green - blue) / delta
	case green:
		hue = 2 + (blue-red)/delta
	default:
		hue = 4 + (red-green)/delta
	}
	hue *= 60
	if hue < 0 {
		hue += 360
	}
	return hue / 360, delta / value, value
}
