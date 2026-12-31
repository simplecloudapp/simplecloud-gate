// Package config reads the YAML files of the plugins the same way as SimpleCloud's Java plugins do, so that the same
// files work with both.
package config

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
)

// Defaulter sets defaults that don't fit into a `default` tag, such as lists or the texts of a shared struct.
type Defaulter interface{ SetDefaults() }

// Validator checks a struct after all of its fields were read.
type Validator interface{ Validate() error }

// Enum is a string that only allows some values.
type Enum interface{ Values() []string }

// Decode reads the YAML into the struct that target points to.
//
// A field's key is its name in kebab-case, or in camelCase for older files. A missing key gets the default, which is the
// field's `default` tag or what SetDefaults sets. A section that is there only gets the defaults of its own type.
func Decode(contents []byte, target any) error {
	var document yaml.Node
	if err := yaml.Unmarshal(contents, &document); err != nil {
		return err
	}
	root := &document
	if len(document.Content) > 0 {
		root = document.Content[0]
		if root.Kind != yaml.MappingNode && !isNull(root) {
			return errors.New("the file must consist of keys and values")
		}
	}
	return decodeStruct(root, reflect.ValueOf(target).Elem())
}

func decode(node *yaml.Node, target reflect.Value) error {
	if target.Kind() == reflect.Pointer {
		target.Set(reflect.New(target.Type().Elem()))
		return decode(node, target.Elem())
	}
	switch target.Kind() {
	case reflect.Struct:
		return decodeStruct(node, target)
	case reflect.Slice:
		return decodeList(node, target)
	case reflect.Map:
		return decodeMap(node, target)
	default:
		return decodeScalar(node, target)
	}
}

func decodeStruct(node *yaml.Node, target reflect.Value) error {
	if err := setDefaults(target); err != nil {
		return err
	}
	if err := decodeFields(entries(node), target); err != nil {
		return err
	}
	return validate(target)
}

func decodeFields(values []entry, target reflect.Value) error {
	for i := range target.NumField() {
		field := target.Type().Field(i)
		if field.Anonymous {
			if err := decodeFields(values, target.Field(i)); err != nil {
				return err
			}
			continue
		}
		if !field.IsExported() {
			continue
		}
		key := fieldKey(field.Name)
		value := find(values, key, camelCase(key))
		if value == nil || isNull(value) {
			continue
		}
		if err := decode(value, target.Field(i)); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
	}
	return nil
}

func decodeList(node *yaml.Node, target reflect.Value) error {
	values := []*yaml.Node{node}
	if node.Kind == yaml.SequenceNode {
		values = node.Content
	}
	target.Set(reflect.MakeSlice(target.Type(), len(values), len(values)))
	for i, value := range values {
		if err := decode(resolve(value), target.Index(i)); err != nil {
			return fmt.Errorf("entry %d: %w", i+1, err)
		}
	}
	return nil
}

func decodeMap(node *yaml.Node, target reflect.Value) error {
	target.Set(reflect.MakeMap(target.Type()))
	for _, entry := range entries(node) {
		if isNull(entry.value) {
			continue
		}
		value := reflect.New(target.Type().Elem()).Elem()
		if err := decode(entry.value, value); err != nil {
			return fmt.Errorf("%s: %w", entry.key, err)
		}
		target.SetMapIndex(reflect.ValueOf(entry.key), value)
	}
	return nil
}

func decodeScalar(node *yaml.Node, target reflect.Value) error {
	if node.Kind == yaml.SequenceNode && len(node.Content) == 1 {
		node = resolve(node.Content[0])
	}
	if node.Kind != yaml.ScalarNode {
		return fmt.Errorf("line %d: expected a single value", node.Line)
	}
	if err := setText(scalarText(node), target); err != nil {
		return fmt.Errorf("line %d: %w", node.Line, err)
	}
	return nil
}

func setText(text string, target reflect.Value) error {
	switch target.Kind() {
	case reflect.String:
		target.SetString(text)
		if enum, ok := target.Interface().(Enum); ok && !slices.Contains(enum.Values(), text) {
			return fmt.Errorf("%q must be one of %s", text, strings.Join(enum.Values(), ", "))
		}
	case reflect.Bool:
		value, ok := parseBool(text)
		if !ok {
			return fmt.Errorf("%q must be true or false", text)
		}
		target.SetBool(value)
	case reflect.Int, reflect.Int64:
		value, err := strconv.ParseInt(strings.TrimSuffix(text, ".0"), 10, target.Type().Bits())
		if err != nil {
			return fmt.Errorf("%q must be a whole number", text)
		}
		target.SetInt(value)
	default:
		return fmt.Errorf("unsupported type %s", target.Type())
	}
	return nil
}

func setDefaults(target reflect.Value) error {
	target.SetZero()
	for i := range target.NumField() {
		field := target.Type().Field(i)
		if !field.IsExported() {
			continue
		}
		if field.Type.Kind() == reflect.Struct {
			if err := setDefaults(target.Field(i)); err != nil {
				return err
			}
			continue
		}
		if text, ok := field.Tag.Lookup("default"); ok {
			if err := setText(text, target.Field(i)); err != nil {
				return fmt.Errorf("default of %s: %w", field.Name, err)
			}
		}
	}
	if defaulter, ok := target.Addr().Interface().(Defaulter); ok {
		defaulter.SetDefaults()
	}
	return nil
}

func validate(target reflect.Value) error {
	if validator, ok := target.Addr().Interface().(Validator); ok {
		return validator.Validate()
	}
	return nil
}

type entry struct {
	key   string
	value *yaml.Node
}

// entries returns the keys and values of the node, with those of merged nodes (<<) first.
func entries(node *yaml.Node) []entry {
	if node.Kind != yaml.MappingNode {
		return nil
	}
	var merged, own []entry
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := resolve(node.Content[i]), resolve(node.Content[i+1])
		if key.Tag != "!!merge" {
			own = append(own, entry{key: scalarText(key), value: value})
			continue
		}
		sources := []*yaml.Node{value}
		if value.Kind == yaml.SequenceNode {
			sources = value.Content
		}
		// The first source wins, so it has to come last.
		for _, source := range slices.Backward(sources) {
			merged = append(merged, entries(resolve(source))...)
		}
	}
	return append(merged, own...)
}

// find returns the last value with one of the keys, or nil.
func find(values []entry, keys ...string) *yaml.Node {
	for _, entry := range slices.Backward(values) {
		if slices.Contains(keys, entry.key) {
			return entry.value
		}
	}
	return nil
}

func resolve(node *yaml.Node) *yaml.Node {
	for node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	return node
}

// fieldKey turns ForcedMotdLayout into forced-motd-layout.
func fieldKey(name string) string {
	var key strings.Builder
	for i, r := range name {
		if i > 0 && unicode.IsUpper(r) {
			key.WriteByte('-')
		}
		key.WriteRune(unicode.ToLower(r))
	}
	return key.String()
}

func camelCase(key string) string {
	parts := strings.Split(key, "-")
	for i, part := range parts[1:] {
		parts[i+1] = strings.ToUpper(part[:1]) + part[1:]
	}
	return strings.Join(parts, "")
}
