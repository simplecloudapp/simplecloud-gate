package minimessage

import (
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/common/minecraft/key"
)

func headTag(arguments *Arguments, _ *Context) (Tag, error) {
	if !arguments.HasNext() {
		return head(&component.PlayerProfile{}, true), nil
	}
	player, _ := arguments.Pop("")
	outerLayer := true
	if arguments.HasNext() {
		argument, _ := arguments.Pop("")
		outerLayer = !isFalse(argument)
	} else if isTrue(player) || isFalse(player) {
		return head(&component.PlayerProfile{}, isTrue(player)), nil
	}
	if arguments.HasNext() {
		return Tag{}, errors.New("too many arguments")
	}
	if id, valid := parseUUID(player); valid {
		return head(&component.PlayerProfile{Id: id}, outerLayer), nil
	}
	if strings.Contains(player, "/") {
		if texture, err := parseKey(player); err == nil {
			return head(&component.PlayerProfile{Texture: texture}, outerLayer), nil
		}
	}
	name := strings.TrimSpace(player)
	if !isPlayerName(name) {
		return Tag{}, fmt.Errorf("invalid player name %q", name)
	}
	return head(&component.PlayerProfile{Name: name}, outerLayer), nil
}

func head(profile *component.PlayerProfile, outerLayer bool) Tag {
	return SelfClosing(component.PlayerHead(profile, outerLayer))
}

func isPlayerName(name string) bool {
	if len(name) > 16 {
		return false
	}
	for _, char := range name {
		if char <= ' ' || char >= '~' {
			return false
		}
	}
	return true
}

func spriteTag(arguments *Arguments, _ *Context) (Tag, error) {
	name, err := arguments.Pop("a sprite is required")
	if err != nil {
		return Tag{}, err
	}
	sprite, err := parseKey(name)
	if err != nil {
		return Tag{}, err
	}
	var atlas key.Key
	if arguments.HasNext() {
		atlas = sprite
		name, _ := arguments.Pop("")
		if sprite, err = parseKey(name); err != nil {
			return Tag{}, err
		}
	}
	return SelfClosing(component.AtlasSprite(atlas, sprite)), nil
}

var (
	localPosition = regexp.MustCompile(`^\^(-?\d+(\.\d+)?) \^(-?\d+(\.\d+)?) \^(-?\d+(\.\d+)?)$`)
	worldPosition = regexp.MustCompile(`^(~?)(-?\d+) (~?)(-?\d+) (~?)(-?\d+)$`)
)

func nbtTag(arguments *Arguments, ctx *Context) (Tag, error) {
	kind, err := arguments.Pop("block, entity or storage is required")
	if err != nil {
		return Tag{}, err
	}
	source, err := arguments.Pop("a source is required")
	if err != nil {
		return Tag{}, err
	}
	data := component.NBT{}
	if data.Path, err = arguments.Pop("an NBT path is required"); err != nil {
		return Tag{}, err
	}
	if arguments.HasNext() {
		argument, _ := arguments.Pop("")
		if strings.EqualFold(argument, "interpret") {
			data.Interpret = true
		} else {
			if data.Separator, err = ctx.Deserialize(argument); err != nil {
				return Tag{}, err
			}
			data.Interpret = arguments.HasNext() && strings.EqualFold(arguments.peek(), "interpret")
		}
	}
	switch strings.ToLower(kind) {
	case "block":
		if !localPosition.MatchString(source) && !worldPosition.MatchString(source) {
			return Tag{}, fmt.Errorf("invalid position %q", source)
		}
		return Inserting(&component.BlockNBT{NBT: data, Block: source}), nil
	case "entity":
		return Inserting(&component.EntityNBT{NBT: data, Entity: source}), nil
	case "storage":
		storage, err := parseKey(source)
		return Inserting(&component.StorageNBT{NBT: data, Storage: storage}), err
	default:
		return Tag{}, fmt.Errorf("unknown nbt source %q", kind)
	}
}

func parseKey(text string) (key.Key, error) {
	namespace, value, found := strings.Cut(text, ":")
	if !found {
		namespace, value = "", text
	}
	if namespace == "" {
		namespace = key.MinecraftNamespace
	}
	return key.Make(namespace, value)
}

// parseUUID also accepts groups without leading zeros, as Java does.
func parseUUID(text string) (uuid.UUID, bool) {
	groups := strings.Split(text, "-")
	if len(groups) != 5 || len(text) > 36 {
		return uuid.Nil, false
	}
	var values [5]uint64
	for i, group := range groups {
		value, err := strconv.ParseUint(group, 16, 64)
		if err != nil {
			return uuid.Nil, false
		}
		values[i] = value
	}
	var id uuid.UUID
	binary.BigEndian.PutUint32(id[0:], uint32(values[0]))
	binary.BigEndian.PutUint16(id[4:], uint16(values[1]))
	binary.BigEndian.PutUint16(id[6:], uint16(values[2]))
	binary.BigEndian.PutUint64(id[8:], values[3]<<48|values[4]&0xffffffffffff)
	return id, true
}
