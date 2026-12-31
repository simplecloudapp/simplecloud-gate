package command

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.minekube.com/brigodier"
	"go.minekube.com/gate/pkg/command"
)

type fakeSource struct {
	command.Source
	allows func(permission string) bool
}

func (s fakeSource) HasPermission(name string) bool { return s.allows(name) }

var argument = regexp.MustCompile(` [<\[].*`)

// canUse reports whether the source sees the words of the usage, such as "group info <group>".
func canUse(root brigodier.CommandNode, source fakeSource, usage string) bool {
	ctx := command.ContextWithSource(context.Background(), source)
	node := root
	for _, word := range strings.Fields(argument.ReplaceAllString(usage, "")) {
		if !node.CanUse(ctx) {
			return false
		}
		node = node.Children()[word]
		if node == nil {
			return false
		}
	}
	return node.CanUse(ctx)
}

func TestCommandsNeedTheirPermission(t *testing.T) {
	root := (&application{}).rootCommand().Build()
	for _, usage := range usages {
		only := fakeSource{allows: func(name string) bool { return name == usage.permission }}
		if !canUse(root, only, usage.text) {
			t.Errorf("%s: can't be used with %s", usage.text, usage.permission)
		}
		others := fakeSource{allows: func(name string) bool { return name != usage.permission }}
		if canUse(root, others, usage.text) {
			t.Errorf("%s: can be used without %s", usage.text, usage.permission)
		}
	}
	nothing := fakeSource{allows: func(string) bool { return false }}
	if canUse(root, nothing, "") {
		t.Error("/cloud can be used without any permission")
	}
	// All commands are in the usages, so that none is left out above.
	var known []string
	for _, usage := range usages {
		known = append(known, argument.ReplaceAllString(usage.text, ""))
	}
	for name, node := range root.Children() {
		if len(node.Children()) == 0 && !slices.Contains(known, name) {
			t.Errorf("%s has no usage", name)
		}
		for child, childNode := range node.Children() {
			if _, literal := childNode.(*brigodier.LiteralCommandNode); literal && !slices.Contains(known, name+" "+child) {
				t.Errorf("%s %s has no usage", name, child)
			}
		}
	}
}
