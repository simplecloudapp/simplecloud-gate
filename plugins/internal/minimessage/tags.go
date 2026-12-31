package minimessage

import (
	"errors"
	"fmt"
	"strings"

	"go.minekube.com/common/minecraft/color"
	"go.minekube.com/common/minecraft/component"
)

type tagKind int

const (
	insertingTag tagKind = iota
	selfClosingTag
	parsedTag
	resetTag
	colorChangingTag
	modifyingTag
)

// Tag is what a resolver puts in the place of a tag.
type Tag struct {
	kind      tagKind
	component component.Component
	text      string
	colors    colorSource
	modify    func(component.Component) component.Component
}

// Inserting is a tag that puts what is inside of it behind the component, with the component's style.
func Inserting(c component.Component) Tag {
	return Tag{kind: insertingTag, component: c}
}

// SelfClosing is a tag that inserts the component and has nothing inside of it.
func SelfClosing(c component.Component) Tag {
	return Tag{kind: selfClosingTag, component: c}
}

// Styling is a tag that changes the style of what is inside of it.
func Styling(style component.Style) Tag {
	return Inserting(&component.Text{S: style})
}

// Modifying is a tag that changes everything inside of it. Modify gets each component without its children.
func Modifying(modify func(component.Component) component.Component) Tag {
	return Tag{kind: modifyingTag, modify: modify}
}

// Preprocessed is a tag that is replaced with the text before the message is parsed, so the text may contain tags.
func Preprocessed(text string) Tag {
	return Tag{kind: parsedTag, text: text}
}

// Arguments are the values behind a tag's name.
type Arguments struct {
	values []string
	next   int
}

// HasNext returns whether there is another argument.
func (a *Arguments) HasNext() bool {
	return a.next < len(a.values)
}

// Pop returns the next argument, or an error with the message if there is none.
func (a *Arguments) Pop(missing string) (string, error) {
	if !a.HasNext() {
		return "", errors.New(missing)
	}
	a.next++
	return a.values[a.next-1], nil
}

func (a *Arguments) peek() string {
	return a.values[a.next]
}

// Resolver knows one or more tags.
type Resolver struct {
	has     func(name string) bool
	resolve func(name string, arguments *Arguments, ctx *Context) (Tag, error)
}

// Func resolves a tag with a function. The tag stays text if it returns an error.
func Func(name string, resolve func(arguments *Arguments, ctx *Context) (Tag, error)) Resolver {
	return tagMap{name: resolve}.resolver()
}

// Parsed replaces the tag with the value before the text is parsed, so the value may contain tags.
func Parsed(name, value string) Resolver {
	return fixed(name, Preprocessed(value))
}

// Unparsed replaces the tag with exactly the value.
func Unparsed(name, value string) Resolver {
	return Component(name, &component.Text{Content: value})
}

// Component replaces the tag with the component.
func Component(name string, value component.Component) Resolver {
	return fixed(name, SelfClosing(value))
}

// Color colors what is inside of the tag.
func Color(name string, value color.Color) Resolver {
	return fixed(name, Styling(component.Style{Color: value}))
}

func fixed(name string, tag Tag) Resolver {
	return Func(name, withoutArguments(tag))
}

type tagMap map[string]func(*Arguments, *Context) (Tag, error)

func (m tagMap) resolver() Resolver {
	return Resolver{
		has: func(name string) bool {
			_, found := m[name]
			return found
		},
		resolve: func(name string, arguments *Arguments, ctx *Context) (Tag, error) {
			return m[name](arguments, ctx)
		},
	}
}

var standardTags = newStandardTags()

func newStandardTags() Resolver {
	tags := tagMap{
		"hover":        hoverTag,
		"click":        clickTag,
		"insert":       insertionTag,
		"newline":      newlineTag,
		"br":           newlineTag,
		"font":         fontTag,
		"key":          keybindTag,
		"lang":         translatableTag,
		"translate":    translatableTag,
		"tr":           translatableTag,
		"lang_or":      translatableFallbackTag,
		"translate_or": translatableFallbackTag,
		"tr_or":        translatableFallbackTag,
		"selector":     selectorTag,
		"sel":          selectorTag,
		"score":        scoreTag,
		"nbt":          nbtTag,
		"data":         nbtTag,
		"sprite":       spriteTag,
		"head":         headTag,
		"color":        colorTag,
		"colour":       colorTag,
		"c":            colorTag,
		"shadow":       shadowTag,
		"gradient":     gradientTag,
		"rainbow":      rainbowTag,
		"pride":        prideTag,
		"transition":   transitionTag,
	}
	tags["reset"] = withoutArguments(Tag{kind: resetTag})
	tags["!shadow"] = withoutArguments(Styling(component.Style{ShadowColor: component.ShadowColorFromARGB(0)}))
	for decoration, names := range map[component.Decoration][]string{
		component.Obfuscated:    {"obfuscated", "obf"},
		component.Bold:          {"bold", "b"},
		component.Strikethrough: {"strikethrough", "st"},
		component.Underlined:    {"underlined", "u"},
		component.Italic:        {"italic", "em", "i"},
	} {
		for _, name := range names {
			tags[name] = decorationTag(decoration)
			tags["!"+name] = withoutArguments(decorated(decoration, component.False))
		}
	}

	named := tags.resolver()
	return Resolver{
		has: func(name string) bool {
			return named.has(name) || parseColor(name) != nil
		},
		resolve: func(name string, arguments *Arguments, ctx *Context) (Tag, error) {
			if named.has(name) {
				return named.resolve(name, arguments, ctx)
			}
			return Styling(component.Style{Color: parseColor(name)}), nil
		},
	}
}

func withoutArguments(tag Tag) func(*Arguments, *Context) (Tag, error) {
	return func(arguments *Arguments, _ *Context) (Tag, error) {
		if arguments.HasNext() {
			return Tag{}, errors.New("the tag has no arguments")
		}
		return tag, nil
	}
}

func newlineTag(*Arguments, *Context) (Tag, error) {
	return SelfClosing(&component.Text{Content: "\n"}), nil
}

func decorationTag(decoration component.Decoration) func(*Arguments, *Context) (Tag, error) {
	return func(arguments *Arguments, _ *Context) (Tag, error) {
		if arguments.HasNext() && isFalse(arguments.peek()) {
			return decorated(decoration, component.False), nil
		}
		return decorated(decoration, component.True), nil
	}
}

func decorated(decoration component.Decoration, state component.State) Tag {
	var style component.Style
	style.SetDecoration(decoration, state)
	return Styling(style)
}

func isTrue(argument string) bool {
	return argument == "true" || argument == "on"
}

func isFalse(argument string) bool {
	return argument == "false" || argument == "off"
}

func colorTag(arguments *Arguments, _ *Context) (Tag, error) {
	name, err := arguments.Pop("expected a color name or #RRGGBB")
	if err != nil {
		return Tag{}, err
	}
	value := parseColor(strings.ToLower(name))
	if value == nil {
		return Tag{}, fmt.Errorf("unknown color %q", name)
	}
	return Styling(component.Style{Color: value}), nil
}

func insertionTag(arguments *Arguments, _ *Context) (Tag, error) {
	insertion, err := arguments.Pop("a value is required for an insertion")
	return Styling(component.Style{Insertion: &insertion}), err
}

func fontTag(arguments *Arguments, _ *Context) (Tag, error) {
	name, err := arguments.Pop("a font is required")
	if err != nil {
		return Tag{}, err
	}
	if arguments.HasNext() {
		value, _ := arguments.Pop("")
		name += ":" + value
	}
	font, err := parseKey(name)
	return Styling(component.Style{Font: font}), err
}

func keybindTag(arguments *Arguments, _ *Context) (Tag, error) {
	id, err := arguments.Pop("a keybind id is required")
	return Inserting(&component.Keybind{Key: id}), err
}

func translatableTag(arguments *Arguments, ctx *Context) (Tag, error) {
	id, err := arguments.Pop("a translation key is required")
	if err != nil {
		return Tag{}, err
	}
	with, err := translationArguments(arguments, ctx)
	return Inserting(&component.Translation{Key: id, With: with}), err
}

func translatableFallbackTag(arguments *Arguments, ctx *Context) (Tag, error) {
	id, err := arguments.Pop("a translation key is required")
	if err != nil {
		return Tag{}, err
	}
	fallback, err := arguments.Pop("a fallback message is required")
	if err != nil {
		return Tag{}, err
	}
	with, err := translationArguments(arguments, ctx)
	return Inserting(&component.Translation{Key: id, Fallback: fallback, With: with}), err
}

func translationArguments(arguments *Arguments, ctx *Context) ([]component.Component, error) {
	var with []component.Component
	for arguments.HasNext() {
		value, _ := arguments.Pop("")
		argument, err := ctx.Deserialize(value)
		if err != nil {
			return nil, err
		}
		with = append(with, argument)
	}
	return with, nil
}

func selectorTag(arguments *Arguments, ctx *Context) (Tag, error) {
	pattern, err := arguments.Pop("a selector is required")
	if err != nil {
		return Tag{}, err
	}
	selector := &component.Selector{Pattern: pattern}
	if arguments.HasNext() {
		value, _ := arguments.Pop("")
		if selector.Separator, err = ctx.Deserialize(value); err != nil {
			return Tag{}, err
		}
	}
	return Inserting(selector), nil
}

func scoreTag(arguments *Arguments, _ *Context) (Tag, error) {
	name, err := arguments.Pop("a scoreboard member is required")
	if err != nil {
		return Tag{}, err
	}
	objective, err := arguments.Pop("an objective is required")
	if err != nil {
		return Tag{}, err
	}
	score := &component.Score{Name: name, Objective: objective}
	if arguments.HasNext() {
		score.Value, _ = arguments.Pop("")
	}
	return Inserting(score), nil
}
