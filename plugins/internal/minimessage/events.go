package minimessage

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/common/minecraft/nbt"
	"go.minekube.com/gate/pkg/edition/java/proto/nbtconv"
)

func clickTag(arguments *Arguments, _ *Context) (Tag, error) {
	name, err := arguments.Pop("a click action is required")
	if err != nil {
		return Tag{}, err
	}
	action, found := component.ClickActions[strings.ToLower(name)]
	if !found || action == component.ShowDialogAction {
		return Tag{}, fmt.Errorf("unknown click action %q", name)
	}
	value, err := arguments.Pop("a click event requires a value")
	if err != nil {
		return Tag{}, err
	}
	switch action {
	case component.OpenFileAction:
		return Styling(component.Style{}), nil // Clients ignore it when it comes from a server.
	case component.ChangePageAction:
		if _, err := strconv.Atoi(value); err != nil {
			return Tag{}, fmt.Errorf("%q is not a page number", value)
		}
	case component.CustomEventAction:
		id, err := parseKey(value)
		if err != nil {
			return Tag{}, err
		}
		payload := ""
		if arguments.HasNext() {
			payload, _ = arguments.Pop("")
		}
		return Styling(component.Style{ClickEvent: component.CustomEvent(id.String(), payload)}), nil
	}
	return Styling(component.Style{ClickEvent: component.NewClickEvent(action, value)}), nil
}

func hoverTag(arguments *Arguments, ctx *Context) (Tag, error) {
	action, err := arguments.Pop("a hover action is required")
	if err != nil {
		return Tag{}, err
	}
	var event component.HoverEvent
	switch action {
	case component.ShowTextAction.Name():
		event, err = showText(arguments, ctx)
	case component.ShowItemAction.Name():
		event, err = showItem(arguments)
	case component.ShowEntityAction.Name():
		event, err = showEntity(arguments, ctx)
	default:
		err = fmt.Errorf("unknown hover action %q", action)
	}
	return Styling(component.Style{HoverEvent: event}), err
}

func showText(arguments *Arguments, ctx *Context) (component.HoverEvent, error) {
	message, err := arguments.Pop("show_text requires a message")
	if err != nil {
		return nil, err
	}
	text, err := ctx.Deserialize(message)
	return component.ShowText(text), err
}

func showItem(arguments *Arguments) (component.HoverEvent, error) {
	id, err := arguments.Pop("show_item requires an item")
	if err != nil {
		return nil, err
	}
	item := &component.ShowItemHoverType{Count: 1}
	if item.Item, err = parseKey(id); err != nil {
		return nil, err
	}
	if arguments.HasNext() {
		count, _ := arguments.Pop("")
		if item.Count, err = strconv.Atoi(count); err != nil {
			return nil, fmt.Errorf("%q is not a number", count)
		}
	}
	if arguments.HasNext() && strings.HasPrefix(arguments.peek(), "{") {
		value, _ := arguments.Pop("")
		item.NBT = nbt.NewBinaryTagHolder(value)
		return component.ShowItem(item), nil
	}
	for arguments.HasNext() {
		name, _ := arguments.Pop("")
		id, err := parseKey(name)
		if err != nil {
			return nil, err
		}
		value, err := arguments.Pop("a value is required for " + name)
		if err != nil {
			return nil, err
		}
		if item.Components == nil {
			item.Components = map[string]any{}
		}
		if item.Components[id.String()], err = parseSNBT(value); err != nil {
			return nil, err
		}
	}
	return component.ShowItem(item), nil
}

func showEntity(arguments *Arguments, ctx *Context) (component.HoverEvent, error) {
	kind, err := arguments.Pop("show_entity requires an entity type")
	if err != nil {
		return nil, err
	}
	entity := &component.ShowEntityHoverType{Name: &component.Text{}}
	if entity.Type, err = parseKey(kind); err != nil {
		return nil, err
	}
	id, err := arguments.Pop("show_entity requires an entity UUID")
	if err != nil {
		return nil, err
	}
	var valid bool
	if entity.Id, valid = parseUUID(id); !valid {
		return nil, errors.New("show_entity requires a valid entity UUID")
	}
	if arguments.HasNext() {
		name, _ := arguments.Pop("")
		if entity.Name, err = ctx.Deserialize(name); err != nil {
			return nil, err
		}
	}
	return component.ShowEntity(entity), nil
}

// parseSNBT turns a data component's value into its JSON form.
func parseSNBT(text string) (any, error) {
	// The value is wrapped because only a compound can be the outermost value.
	data, err := nbtconv.SnbtToJSON("{value:" + text + "}")
	if err != nil {
		return nil, fmt.Errorf("invalid data component %q: %w", text, err)
	}
	var wrapper struct {
		Value any `json:"value"`
	}
	err = json.Unmarshal(data, &wrapper)
	return wrapper.Value, err
}
