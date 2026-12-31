package proxyessentials

import (
	"context"
	"testing"

	"go.minekube.com/gate/pkg/command"
)

type fakeSource struct {
	command.Source
	allows func(permission string) bool
}

func (s fakeSource) HasPermission(name string) bool { return s.allows(name) }

func TestCommandsNeedTheirPermission(t *testing.T) {
	root := (&application{}).rootCommand().Build()
	canUse := func(allows func(permission string) bool, words ...string) bool {
		ctx := command.ContextWithSource(context.Background(), fakeSource{allows: allows})
		node := root
		for _, word := range words {
			if !node.CanUse(ctx) {
				return false
			}
			node = node.Children()[word]
		}
		return node.CanUse(ctx)
	}
	for _, test := range []struct {
		permission string
		words      []string
	}{
		{permissionHelp, []string{"help"}},
		{permissionReload, []string{"reload"}},
		{permissionJoinStateHelp, []string{"joinstate", "help"}},
		{permissionJoinStateInfo, []string{"joinstate", "info"}},
		{permissionJoinStateInfo, []string{"joinstate", "list"}},
		{permissionJoinStateSet, []string{"joinstate", "set"}},
		{permissionLayoutHelp, []string{"layout", "help"}},
		{permissionLayoutInfo, []string{"layout", "info"}},
		{permissionLayoutSet, []string{"layout", "set"}},
	} {
		if !canUse(func(name string) bool { return name == test.permission }, test.words...) {
			t.Errorf("%v can't be used with %s", test.words, test.permission)
		}
		if canUse(func(name string) bool { return name != test.permission }, test.words...) {
			t.Errorf("%v can be used without %s", test.words, test.permission)
		}
	}
	if canUse(func(string) bool { return false }) {
		t.Error("/scproxy can be used without any permission")
	}
}
