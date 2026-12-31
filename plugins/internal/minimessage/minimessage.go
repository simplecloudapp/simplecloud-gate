// Package minimessage turns MiniMessage text into components, with the same rules and tags as Adventure 5 in Java.
package minimessage

import (
	"strings"

	"go.minekube.com/common/minecraft/component"
)

// maxPlaceholderDepth limits how often placeholders inside of placeholders are replaced.
const maxPlaceholderDepth = 16

// Deserialize turns the message into a component. Later resolvers win over earlier ones and over the standard tags.
func Deserialize(message string, resolvers ...Resolver) (component.Component, error) {
	return newContext(append([]Resolver{standardTags}, resolvers...)).Deserialize(message)
}

// DeserializeWith is like Deserialize, but only knows the tags of the given resolvers.
func DeserializeWith(message string, resolvers ...Resolver) (component.Component, error) {
	return newContext(resolvers).Deserialize(message)
}

// Context is what a tag is resolved in.
type Context struct {
	resolvers []Resolver
}

func newContext(resolvers []Resolver) *Context {
	return &Context{resolvers: resolvers}
}

// Deserialize turns a tag's argument into a component. It knows the same tags as the whole message.
func (c *Context) Deserialize(message string) (component.Component, error) {
	message, err := c.replacePlaceholders(message)
	if err != nil {
		return nil, err
	}
	tokens, err := tokenize(message)
	if err != nil {
		return nil, err
	}
	return simplify(c.buildTree(message, tokens).component()), nil
}

func (c *Context) hasTag(name string) bool {
	name = strings.ToLower(name)
	for _, resolver := range c.resolvers {
		if resolver.has(name) {
			return true
		}
	}
	return false
}

// resolve returns false if the tag isn't known or was used wrongly. Then it stays text.
func (c *Context) resolve(name string, arguments []string) (Tag, bool) {
	name = strings.ToLower(name)
	for i := len(c.resolvers) - 1; i >= 0; i-- {
		if !c.resolvers[i].has(name) {
			continue
		}
		tag, err := c.resolvers[i].resolve(name, &Arguments{values: arguments}, c)
		if err == nil {
			return tag, true
		}
	}
	return Tag{}, false
}

// replacePlaceholders replaces the tags whose value may contain tags itself.
func (c *Context) replacePlaceholders(message string) (string, error) {
	for range maxPlaceholderDepth {
		var result strings.Builder
		tokens, err := tokenize(message)
		if err != nil {
			return "", err
		}
		for _, token := range tokens {
			raw := message[token.start:token.end]
			if token.kind == openTag && isTagName(tagName(message, token)) {
				if tag, found := c.resolve(tagName(message, token), c.arguments(message, token)); found && tag.kind == parsedTag {
					raw = tag.text
				}
			}
			result.WriteString(raw)
		}
		if result.String() == message {
			break
		}
		message = result.String()
	}
	return message, nil
}

func tagName(message string, tag token) string {
	return message[tag.parts[0].start:tag.parts[0].end]
}

func (c *Context) arguments(message string, tag token) []string {
	arguments := make([]string, 0, len(tag.parts)-1)
	for _, part := range tag.parts[1:] {
		arguments = append(arguments, c.partValue(message, part))
	}
	return arguments
}

func (c *Context) partValue(message string, part span) string {
	value := unquote(message[part.start:part.end])
	if replaced, err := c.replacePlaceholders(value); err == nil {
		return replaced
	}
	return value
}

func (c *Context) buildTree(message string, tokens []token) *node {
	root := &node{}
	current := root
	for _, token := range tokens {
		switch token.kind {
		case textToken:
			current.addText(message, token)
		case openTag, openCloseTag:
			name := tagName(message, token)
			if !isTagName(name) {
				current.addText(message, token)
				break
			}
			arguments := c.arguments(message, token)
			tag, found := c.resolve(name, arguments)
			switch {
			case !found:
				current.addText(message, token)
			case tag.kind == resetTag:
				current = root
			default:
				child := &node{parent: current, tag: &tag, name: name, arguments: arguments}
				current.children = append(current.children, child)
				if token.kind == openTag && tag.kind != selfClosingTag {
					current = child
				}
			}
		case closeTag:
			name := unquote(tagName(message, token))
			if !c.hasTag(name) {
				current.addText(message, token)
				break
			}
			if tag, found := c.resolve(name, nil); found && tag.kind == resetTag {
				break
			}
			arguments := make([]string, 0, len(token.parts)-1)
			for _, part := range token.parts[1:] {
				arguments = append(arguments, unquote(message[part.start:part.end]))
			}
			opened := current
			for opened != root && !opened.isClosedBy(name, arguments) {
				opened = opened.parent
			}
			if opened == root {
				current.addText(message, token)
			} else {
				current = opened.parent
			}
		}
	}
	return root
}

// node is the root, a text or a tag with what is inside of it.
type node struct {
	parent   *node
	children []*node

	text       string
	start, end int

	tag       *Tag
	name      string
	arguments []string
}

func (n *node) addText(message string, token token) {
	start := token.start
	if last := len(n.children) - 1; last >= 0 && n.children[last].tag == nil && n.children[last].end == start {
		start = n.children[last].start
		n.children = n.children[:last]
	}
	n.children = append(n.children, &node{
		parent: n,
		text:   unescape(message[start:token.end], '<'),
		start:  start,
		end:    token.end,
	})
}

func (n *node) isClosedBy(name string, arguments []string) bool {
	if !strings.EqualFold(n.name, name) || len(arguments) > len(n.arguments) {
		return false
	}
	for i, argument := range arguments {
		if argument != n.arguments[i] {
			return false
		}
	}
	return true
}

func (n *node) component() component.Component {
	var result component.Component = &component.Text{Content: n.text}
	if n.tag != nil && n.tag.component != nil {
		result = n.tag.component
	}
	if len(n.children) > 0 {
		children := append([]component.Component(nil), Children(result)...)
		for _, child := range n.children {
			children = append(children, child.component())
		}
		result = WithChildren(result, children)
	}
	switch {
	case n.tag != nil && n.tag.kind == colorChangingTag:
		return newColorChanger(n.tag.colors, n.length()).apply(result, 0)
	case n.tag != nil && n.tag.kind == modifyingTag:
		return modified(result, n.tag.modify)
	default:
		return result
	}
}

// length counts the characters that a color-changing tag spreads its colors over.
func (n *node) length() int {
	count := length(n.text)
	if n.tag != nil && n.tag.component != nil {
		count = componentLength(n.tag.component)
	}
	for _, child := range n.children {
		count += child.length()
	}
	return count
}
