package proxyessentials

import (
	"cmp"
	_ "embed"
	"strconv"
	"strings"
	"sync"

	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/minimessage"
	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/common/minecraft/key"
)

const (
	zeroWidthNonJoiner = '\u200c'
	spaceWidth         = 4
	missingGlyphWidth  = 6
	objectWidth        = 8
)

// The widths of the characters in Minecraft's own fonts.
var (
	//go:embed widths/default-font-widths.txt
	defaultWidthsFile string
	//go:embed widths/alt-font-widths.txt
	altWidthsFile string
	// unifontAdvances has one byte for each character: twice its width, or 0 if it isn't in the font.
	//go:embed widths/unifont-advances.bin
	unifontAdvances string

	defaultWidths = sync.OnceValue(func() map[rune]float32 { return parseWidths(defaultWidthsFile) })
	altWidths     = sync.OnceValue(func() map[rune]float32 { return parseWidths(altWidthsFile) })
)

var defaultFont = key.New("minecraft", "default")

// parseWidths reads lines such as "21=2", which have the character as a hexadecimal number.
func parseWidths(file string) map[rune]float32 {
	widths := map[rune]float32{}
	for line := range strings.Lines(file) {
		char, width, found := strings.Cut(strings.TrimSpace(line), "=")
		if !found || strings.HasPrefix(line, "#") {
			continue
		}
		charNumber, charErr := strconv.ParseInt(char, 16, 32)
		pixels, widthErr := strconv.ParseFloat(width, 32)
		if charErr == nil && widthErr == nil {
			widths[rune(charNumber)] = float32(pixels)
		}
	}
	return widths
}

// textWidth returns how many pixels wide the component is.
func textWidth(c component.Component, inherited textStyle) float32 {
	style := inherited.with(c.Style())
	var width float32
	switch c := c.(type) {
	case *component.Text:
		width = style.width(c.Content)
	case *component.Object:
		width = objectWidth
		if style.bold {
			width++
		}
	case *component.Translation:
		width = style.width(translationText(c))
	case *component.Keybind:
		width = style.width(c.Key)
	}
	for _, child := range minimessage.Children(c) {
		width += textWidth(child, style)
	}
	return width
}

// translationText is shown for a translation where the language of the player isn't known.
func translationText(c *component.Translation) string {
	return cmp.Or(c.Fallback, c.Key)
}

func (s textStyle) width(text string) float32 {
	var width float32
	for _, char := range text {
		advance, boldOffset := s.glyph(char)
		width += advance
		if s.bold {
			width += boldOffset
		}
	}
	return width
}

// glyph returns the width of the character and how much wider it is in bold.
func (s textStyle) glyph(char rune) (advance, boldOffset float32) {
	font := "minecraft:default"
	if s.font != nil {
		font = s.font.String()
	}
	bitmap := map[rune]float32{}
	switch {
	case char == ' ':
		return spaceWidth, 1
	case char == zeroWidthNonJoiner:
		return 0, 1
	case font == "minecraft:default":
		bitmap = defaultWidths()
	case font == "minecraft:alt":
		bitmap = altWidths()
	}
	if width, ok := bitmap[char]; ok {
		return width, 1
	}
	if (font == "minecraft:default" || font == "minecraft:uniform") && unifontAdvances[char] != 0 {
		return float32(unifontAdvances[char]) / 2, 0.5
	}
	return missingGlyphWidth, 1
}
