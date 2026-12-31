package minimessage

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"go.minekube.com/common/minecraft/color"
	"go.minekube.com/common/minecraft/component"
)

// The calculations use the same number types and rounding as Adventure, so that every character gets the same color.

var colorAliases = map[string]*color.Named{
	"grey":      color.Gray,
	"dark_grey": color.DarkGray,
}

// parseColor returns nil if the name is neither a color nor a hex code.
func parseColor(name string) color.Color {
	if named, found := color.Names[name]; found {
		return named
	}
	if named, found := colorAliases[name]; found {
		return named
	}
	if value, ok := ParseHexColor(name); ok {
		return value
	}
	return nil
}

// ParseHexColor reads a color such as "#ff8800".
func ParseHexColor(text string) (color.Color, bool) {
	digits, found := strings.CutPrefix(text, "#")
	if !found {
		return nil, false
	}
	value, err := strconv.ParseInt(digits, 16, 32)
	if err != nil {
		return nil, false
	}
	return colorOf(int(value) & 0xffffff), true
}

func colorOf(rgb int) color.Color {
	for _, named := range color.NamesOrder {
		if rgbOf(named) == rgb {
			return named
		}
	}
	return color.HexInt(rgb)
}

func rgbOf(c color.Color) int {
	red, green, blue, _ := c.RGBA()
	return int(red>>8)<<16 | int(green>>8)<<8 | int(blue>>8)
}

func mix(amount float32, from, to int) int {
	amount = min(1, max(0, amount))
	channel := func(shift int) int {
		a, b := from>>shift&0xff, to>>shift&0xff
		value := float32(a) + float32(amount*float32(b-a))
		return int(math.Floor(float64(value)+0.5)) << shift
	}
	return channel(16) | channel(8) | channel(0)
}

// colorSource returns the color of the character at the index.
type colorSource func(index, length int) int

// colorChanger gives every character inside of a tag its own color.
type colorChanger struct {
	color        colorSource
	index        int
	length       int
	coloredDepth int // depth of the component with an own color that is being skipped, -1 if there is none
}

func newColorChanger(colors colorSource, length int) *colorChanger {
	return &colorChanger{color: colors, length: length, coloredDepth: -1}
}

func (c *colorChanger) apply(current component.Component, depth int) component.Component {
	result := c.colored(current, depth)
	children := append([]component.Component(nil), childrenOf(result)...)
	for _, child := range childrenOf(current) {
		children = append(children, c.apply(child, depth+1))
	}
	return withChildren(result, children)
}

// colored returns the component without its children.
func (c *colorChanger) colored(current component.Component, depth int) component.Component {
	if depth == 0 {
		return &component.Text{S: *current.Style()}
	}
	text, isText := current.(*component.Text)
	if c.coloredDepth != -1 && depth > c.coloredDepth || current.Style().Color != nil {
		if c.coloredDepth == -1 || depth < c.coloredDepth {
			c.coloredDepth = depth
		}
		if isText {
			c.index += length(text.Content)
		}
		return withChildren(current, nil)
	}
	c.coloredDepth = -1
	switch {
	case !isText:
		single := withChildren(current, nil)
		single.Style().Color = c.next()
		return single
	case text.Content == "":
		return &component.Text{S: text.S}
	default:
		parent := &component.Text{}
		for _, char := range text.Content {
			style := text.S
			style.Color = c.next()
			parent.Extra = append(parent.Extra, &component.Text{Content: string(char), S: style})
		}
		return parent
	}
}

func (c *colorChanger) next() color.Color {
	c.index++
	return colorOf(c.color(c.index-1, c.length))
}

func gradientTag(arguments *Arguments, _ *Context) (Tag, error) {
	colors, phase, err := gradientColors(arguments)
	if err != nil {
		return Tag{}, err
	}
	return Tag{kind: colorChangingTag, colors: gradient(colors, phase)}, nil
}

// gradientColors reads colors and an optional phase behind them.
func gradientColors(arguments *Arguments) (colors []int, phase float64, err error) {
	if !arguments.HasNext() {
		return []int{0xffffff, 0x000000}, 0, nil
	}
	for arguments.HasNext() {
		argument, _ := arguments.Pop("")
		if value := parseColor(argument); value != nil {
			colors = append(colors, rgbOf(value))
			continue
		}
		if arguments.HasNext() {
			return nil, 0, fmt.Errorf("unknown color %q", argument)
		}
		if phase, err = parsePhase(argument); err != nil {
			return nil, 0, err
		}
	}
	if len(colors) == 1 {
		return nil, 0, errors.New("at least two colors are required")
	}
	return colors, phase, nil
}

func parsePhase(argument string) (float64, error) {
	phase, err := parseDouble(argument)
	if err != nil {
		return 0, err
	}
	if phase < -1 || phase > 1 {
		return 0, fmt.Errorf("the phase %s is not between -1 and 1", argument)
	}
	return phase, nil
}

func gradient(colors []int, phase float64) colorSource {
	if len(colors) == 0 {
		colors = []int{0xffffff, 0x000000}
	}
	if phase < 0 {
		phase++
		colors = reversed(colors)
	}
	steps := float64(len(colors) - 1)
	phase *= steps
	return func(index, length int) int {
		multiplier := 0.0
		if length != 1 {
			multiplier = steps / float64(length-1)
		}
		position := float64(float64(index)*multiplier) + phase
		low := int(math.Floor(position))
		high := int(math.Ceil(position)) % len(colors)
		return mix(float32(position)-float32(low), colors[low%len(colors)], colors[high])
	}
}

func reversed(colors []int) []int {
	result := make([]int, 0, len(colors))
	for i := len(colors) - 1; i >= 0; i-- {
		result = append(result, colors[i])
	}
	return result
}

func rainbowTag(arguments *Arguments, _ *Context) (Tag, error) {
	backwards := false
	phase := 0
	if arguments.HasNext() {
		value, _ := arguments.Pop("")
		value, backwards = strings.CutPrefix(value, "!")
		if value != "" {
			var err error
			if phase, err = strconv.Atoi(value); err != nil {
				return Tag{}, fmt.Errorf("expected a phase, got %q", value)
			}
		}
	}
	return Tag{kind: colorChangingTag, colors: rainbow(backwards, float64(phase)/10)}, nil
}

func rainbow(backwards bool, phase float64) colorSource {
	return func(index, length int) int {
		if backwards {
			index = length - 1 - index%length
		}
		hue := float32(math.Mod(float64(float32(index)/float32(length))+phase, 1))
		if hue < 0 {
			hue++
		}
		return hueToRGB(hue)
	}
}

func hueToRGB(hue float32) int {
	sector := float32(hue * 6)
	i := int(math.Floor(float64(sector)))
	fraction := sector - float32(i)
	falling := int(float32((1 - fraction) * 0xff))
	rising := int(float32((1 - float32(1-fraction)) * 0xff))
	switch i {
	case 0:
		return 0xff<<16 | rising<<8
	case 1:
		return falling<<16 | 0xff<<8
	case 2:
		return 0xff<<8 | rising
	case 3:
		return falling<<8 | 0xff
	case 4:
		return rising<<16 | 0xff
	default:
		return 0xff<<16 | falling
	}
}

var flags = map[string][]int{
	"pride":              {0xE50000, 0xFF8D00, 0xFFEE00, 0x028121, 0x004CFF, 0x770088},
	"progress":           {0xFFFFFF, 0xFFAFC7, 0x73D7EE, 0x613915, 0x000000, 0xE50000, 0xFF8D00, 0xFFEE00, 0x028121, 0x004CFF, 0x770088},
	"trans":              {0x5BCFFB, 0xF5ABB9, 0xFFFFFF, 0xF5ABB9, 0x5BCFFB},
	"bi":                 {0xD60270, 0x9B4F96, 0x0038A8},
	"pan":                {0xFF1C8D, 0xFFD700, 0x1AB3FF},
	"nb":                 {0xFCF431, 0xFCFCFC, 0x9D59D2, 0x282828},
	"lesbian":            {0xD62800, 0xFF9B56, 0xFFFFFF, 0xD462A6, 0xA40062},
	"ace":                {0x000000, 0xA4A4A4, 0xFFFFFF, 0x810081},
	"agender":            {0x000000, 0xBABABA, 0xFFFFFF, 0xBAF484, 0xFFFFFF, 0xBABABA, 0x000000},
	"demisexual":         {0x000000, 0xFFFFFF, 0x6E0071, 0xD3D3D3},
	"genderqueer":        {0xB57FDD, 0xFFFFFF, 0x49821E},
	"genderfluid":        {0xFE76A2, 0xFFFFFF, 0xBF12D7, 0x000000, 0x303CBE},
	"intersex":           {0xFFD800, 0x7902AA, 0xFFD800},
	"aro":                {0x3BA740, 0xA8D47A, 0xFFFFFF, 0xABABAB, 0x000000},
	"femboy":             {0xD260A5, 0xE4AFCD, 0xFEFEFE, 0x57CEF8, 0xFEFEFE, 0xE4AFCD, 0xD260A5},
	"intersex inclusive": {0xFFD800, 0x7902AA, 0xFFD800, 0xFFFFFF, 0xFFAFC7, 0x73D7EE, 0x613915, 0x000000, 0xE50000, 0xFF8D00, 0xFFEE00, 0x028121, 0x004CFF, 0x770088},
	"baker":              {0xCD66FF, 0xFF6599, 0xFE0000, 0xFE9900, 0xFFFF01, 0x009900, 0x0099CB, 0x350099, 0x990099},
	"philly":             {0x000000, 0x784F17, 0xFE0000, 0xFD8C00, 0xFFE500, 0x119F0B, 0x0644B3, 0xC22EDC},
	"queer":              {0x000000, 0x9AD9EA, 0x00A3E8, 0xB5E51D, 0xFFFFFF, 0xFFC90D, 0xFC6667, 0xFEAEC9, 0x000000},
	"gay":                {0x078E70, 0x26CEAA, 0x98E8C1, 0xFFFFFF, 0x7BADE2, 0x5049CB, 0x3D1A78},
	"bigender":           {0xC479A0, 0xECA6CB, 0xD5C7E8, 0xFFFFFF, 0xD5C7E8, 0x9AC7E8, 0x6C83CF},
	"demigender":         {0x7F7F7F, 0xC3C3C3, 0xFBFF74, 0xFFFFFF, 0xFBFF74, 0xC3C3C3, 0x7F7F7F},
}

func prideTag(arguments *Arguments, _ *Context) (Tag, error) {
	colors := flags["pride"]
	phase := 0.0
	if arguments.HasNext() {
		value, _ := arguments.Pop("")
		value = strings.ToLower(value)
		if flag, found := flags[value]; found {
			colors = flag
		} else if value != "" {
			var err error
			if phase, err = parsePhase(value); err != nil {
				return Tag{}, err
			}
		}
	}
	return Tag{kind: colorChangingTag, colors: gradient(colors, phase)}, nil
}

func transitionTag(arguments *Arguments, _ *Context) (Tag, error) {
	colors, phase, err := gradientColors(arguments)
	if err != nil {
		return Tag{}, err
	}
	if len(colors) < 2 {
		return Tag{}, errors.New("at least two colors are required")
	}
	return Styling(component.Style{Color: colorOf(transition(colors, float32(phase)))}), nil
}

func transition(colors []int, phase float32) int {
	negative := phase < 0
	if negative {
		phase++
		colors = reversed(colors)
	}
	steps := float32(1) / float32(len(colors)-1)
	for i := 1; i < len(colors); i++ {
		value := float32(i) * steps
		if value < phase {
			continue
		}
		factor := 1 + float32((phase-value)*float32(len(colors)-1))
		if negative {
			return mix(1-factor, colors[i], colors[i-1])
		}
		return mix(factor, colors[i-1], colors[i])
	}
	return colors[0]
}

func shadowTag(arguments *Arguments, _ *Context) (Tag, error) {
	name, err := arguments.Pop("expected a color name, #RRGGBB or #RRGGBBAA")
	if err != nil {
		return Tag{}, err
	}
	name = strings.ToLower(name)
	if strings.HasPrefix(name, "#") && len(name) == 9 {
		value, err := strconv.ParseUint(name[1:], 16, 32)
		if err != nil {
			return Tag{}, fmt.Errorf("unknown shadow color %q", name)
		}
		return shadow(int(value>>8), int(value&0xff)), nil
	}
	value := parseColor(name)
	if value == nil {
		return Tag{}, fmt.Errorf("unknown color %q", name)
	}
	alpha := 0.25
	if arguments.HasNext() {
		argument, _ := arguments.Pop("")
		if alpha, err = parseDouble(argument); err != nil {
			return Tag{}, err
		}
	}
	return shadow(rgbOf(value), int(float32(float32(alpha)*0xff))&0xff), nil
}

func shadow(rgb, alpha int) Tag {
	return Styling(component.Style{ShadowColor: component.ShadowColorFromARGB(alpha<<24 | rgb)})
}

// parseDouble accepts the same numbers as Java's Double.parseDouble, except for infinity and NaN.
func parseDouble(text string) (float64, error) {
	number := strings.TrimRight(strings.TrimSpace(text), "dDfF")
	if len(strings.TrimSpace(text))-len(number) > 1 || strings.ContainsAny(number, "nN_xX") {
		return 0, fmt.Errorf("%q is not a number", text)
	}
	return strconv.ParseFloat(number, 64)
}
