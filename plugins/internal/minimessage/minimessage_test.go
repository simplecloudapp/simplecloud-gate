package minimessage

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/common/minecraft/component/codec"
)

// testdata/adventure.json holds what Adventure's own MiniMessage makes of each message.
func TestDeserializeLikeAdventure(t *testing.T) {
	data, err := os.ReadFile("testdata/adventure.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Message   string
		Parsed    map[string]string
		Unparsed  map[string]string
		Component json.RawMessage
		Error     string
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, test := range cases {
		t.Run(test.Message, func(t *testing.T) {
			var resolvers []Resolver
			for name, value := range test.Parsed {
				resolvers = append(resolvers, Parsed(name, value))
			}
			for name, value := range test.Unparsed {
				resolvers = append(resolvers, Unparsed(name, value))
			}
			got, err := Deserialize(test.Message, resolvers...)
			if test.Error != "" {
				if err == nil {
					t.Fatalf("expected an error, got %v", flatten(got))
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want, err := codec.JsonUniversal.Unmarshal(wrapTranslations(t, test.Component))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(flatten(got), flatten(want)) {
				t.Errorf("\n got %v\nwant %v", flatten(got), flatten(want))
			}
			if err := codec.JsonModern.Marshal(new(strings.Builder), got); err != nil {
				t.Errorf("Gate can't send it: %v", err)
			}
		})
	}
}

func TestDeserializeWithOnlyKnowsTheGivenTags(t *testing.T) {
	got, err := DeserializeWith("<b><name>", Unparsed("name", "x"))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"text(<b>x)"}; !reflect.DeepEqual(flatten(got), want) {
		t.Errorf("got %v, want %v", flatten(got), want)
	}
}

func TestDeserializeDoesNotChangeInsertedComponents(t *testing.T) {
	inserted := &component.Text{Content: "ab", Extra: []component.Component{&component.Text{Content: "c"}}}
	for range 2 {
		if _, err := Deserialize("<gradient:red:blue><x>d", Component("x", inserted)); err != nil {
			t.Fatal(err)
		}
	}
	if inserted.Content != "ab" || len(inserted.Extra) != 1 || !inserted.S.IsZero() {
		t.Errorf("the inserted component changed: %+v", inserted)
	}
}

// wrapTranslations moves what is appended to a translation behind it, because Gate reads it as the translation's arguments.
func wrapTranslations(t *testing.T, data []byte) []byte {
	var wrap func(value any) any
	wrap = func(value any) any {
		switch value := value.(type) {
		case []any:
			for i := range value {
				value[i] = wrap(value[i])
			}
		case map[string]any:
			for key := range value {
				value[key] = wrap(value[key])
			}
			if extra, found := value["extra"].([]any); found && value["translate"] != nil {
				delete(value, "extra")
				return map[string]any{"text": "", "extra": append([]any{value}, extra...)}
			}
		}
		return value
	}
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatal(err)
	}
	result, err := json.Marshal(wrap(value))
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// flatten lists what a player sees: each part of the text with everything that applies to it.
// Two components that look the same can be nested differently.
func flatten(c component.Component) []string {
	type run struct{ content, style string }
	var runs []run
	var visit func(c component.Component, parent component.Style)
	visit = func(c component.Component, parent component.Style) {
		style := inherit(*c.Style(), parent)
		content := describe(c)
		if content != "text()" {
			last := len(runs) - 1
			if text, ok := c.(*component.Text); ok && last >= 0 && runs[last].style == describeStyle(style) && strings.HasPrefix(runs[last].content, "text(") {
				runs[last].content = strings.TrimSuffix(runs[last].content, ")") + text.Content + ")"
			} else {
				runs = append(runs, run{content, describeStyle(style)})
			}
		}
		for _, child := range childrenOf(c) {
			visit(child, style)
		}
	}
	visit(c, component.Style{})
	result := make([]string, 0, len(runs))
	for _, run := range runs {
		result = append(result, run.content+run.style)
	}
	return result
}

func inherit(style, parent component.Style) component.Style {
	child, from := reflect.ValueOf(&style).Elem(), reflect.ValueOf(parent)
	for i := range child.NumField() {
		if child.Field(i).IsZero() {
			child.Field(i).Set(from.Field(i))
		}
	}
	return style
}

func describe(c component.Component) string {
	switch c := c.(type) {
	case *component.Text:
		return "text(" + c.Content + ")"
	case *component.Translation:
		var with []string
		for _, argument := range c.With {
			with = append(with, fmt.Sprint(flatten(argument)))
		}
		return fmt.Sprintf("translation(%s|%s|%v)", c.Key, c.Fallback, with)
	case *component.Keybind:
		return "keybind(" + c.Key + ")"
	case *component.Score:
		return fmt.Sprintf("score(%s|%s|%s)", c.Name, c.Objective, c.Value)
	case *component.Selector:
		return fmt.Sprintf("selector(%s|%v)", c.Pattern, describeOptional(c.Separator))
	case *component.EntityNBT:
		return fmt.Sprintf("entity(%s|%s|%v|%s)", c.Entity, c.Path, c.Interpret, describeOptional(c.Separator))
	case *component.BlockNBT:
		return fmt.Sprintf("block(%s|%s|%v|%s)", c.Block, c.Path, c.Interpret, describeOptional(c.Separator))
	case *component.StorageNBT:
		return fmt.Sprintf("storage(%s|%s|%v|%s)", c.Storage, c.Path, c.Interpret, describeOptional(c.Separator))
	case *component.Object:
		switch contents := c.Contents.(type) {
		case *component.SpriteObjectContents:
			return fmt.Sprintf("sprite(%s|%s)", contents.Atlas, contents.Sprite)
		case *component.PlayerHeadObjectContents:
			return fmt.Sprintf("head(%+v|%v)", *contents.Profile, contents.Hat)
		}
	}
	panic(fmt.Sprintf("unexpected component %T", c))
}

func describeOptional(c component.Component) string {
	if c == nil {
		return ""
	}
	return fmt.Sprint(flatten(c))
}

func describeStyle(style component.Style) string {
	var result strings.Builder
	add := func(name string, value any) {
		fmt.Fprintf(&result, " %s=%v", name, value)
	}
	if style.Color != nil {
		add("color", style.Color.Hex())
	}
	for _, decoration := range component.DecorationsOrder {
		if state := style.Decoration(decoration); state != component.NotSet {
			add(string(decoration), state)
		}
	}
	if style.Font != nil {
		add("font", style.Font)
	}
	if style.ShadowColor != nil {
		add("shadow", style.ShadowColor.ARGB)
	}
	if style.Insertion != nil {
		add("insertion", *style.Insertion)
	}
	if event := style.ClickEvent; event != nil {
		add("click", event.Action().Name()+":"+event.Value())
	}
	if event := style.HoverEvent; event != nil {
		switch value := event.Value().(type) {
		case component.Component:
			add("hover", flatten(value))
		case *component.ShowItemHoverType:
			add("hover", fmt.Sprint(value.Item, value.Count, value.NBT, value.Components))
		case *component.ShowEntityHoverType:
			add("hover", fmt.Sprint(value.Type, value.Id, flatten(value.Name)))
		}
	}
	return result.String()
}
