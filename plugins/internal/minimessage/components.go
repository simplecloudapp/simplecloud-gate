package minimessage

import (
	"reflect"

	"go.minekube.com/common/minecraft/component"
)

// Children returns what is appended to the component. For a translation, Children returns its arguments instead.
func Children(c component.Component) []component.Component {
	if _, ok := c.(*component.Translation); ok {
		return nil
	}
	return c.Children()
}

// WithChildren returns a copy of the component with the given children.
func WithChildren(c component.Component, children []component.Component) component.Component {
	if _, ok := c.(*component.Translation); ok {
		if len(children) == 0 {
			return clone(c)
		}
		return &component.Text{Extra: append([]component.Component{c}, children...)}
	}
	c = clone(c)
	c.SetChildren(children)
	return c
}

// modified applies modify to the component and everything inside of it.
func modified(c component.Component, modify func(component.Component) component.Component) component.Component {
	result := modify(WithChildren(c, nil))
	children := append([]component.Component(nil), Children(result)...)
	for _, child := range Children(c) {
		children = append(children, modified(child, modify))
	}
	return WithChildren(result, children)
}

func clone(c component.Component) component.Component {
	original := reflect.ValueOf(c).Elem()
	copied := reflect.New(original.Type())
	copied.Elem().Set(original)
	return copied.Interface().(component.Component)
}

func componentLength(c component.Component) int {
	count := 1 // Everything that isn't text counts as one character.
	if text, ok := c.(*component.Text); ok {
		count = length(text.Content)
	}
	for _, child := range Children(c) {
		count += componentLength(child)
	}
	return count
}

// simplify removes the wrappers around a single component that only exist because of how the text was parsed.
func simplify(c component.Component) component.Component {
	text, ok := c.(*component.Text)
	if !ok || text.Content != "" || !text.S.IsZero() || len(text.Extra) != 1 {
		return c
	}
	return simplify(text.Extra[0])
}
