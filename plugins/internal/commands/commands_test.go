package commands

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/config"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/message"
	"go.minekube.com/brigodier"
	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/gate/pkg/command"
)

func suggestions(provider brigodier.SuggestionProvider, typed string) []string {
	suggestions := provider.Suggestions(&brigodier.CommandContext{Context: context.Background()}, &brigodier.SuggestionsBuilder{
		Input: typed, InputLowerCase: typed, Remaining: typed, RemainingLowerCase: typed,
	})
	var texts []string
	for _, suggestion := range suggestions.Suggestions {
		texts = append(texts, suggestion.Text)
	}
	return texts
}

func TestSuggest(t *testing.T) {
	provider := Suggest(func(*command.Context) []string { return []string{"10", "lobby", "9", "Bedwars", "Lab"} })
	for typed, want := range map[string][]string{"": {"9", "10", "Bedwars", "Lab", "lobby"}, "l": {"Lab", "lobby"}, "x": nil} {
		if got := suggestions(provider, typed); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %v, want %v", typed, got, want)
		}
	}
}

func TestSuggestNumbers(t *testing.T) {
	for typed, want := range map[string][]string{
		"":  {"1", "2", "3", "4", "5", "6", "7", "8", "9"},
		"1": {"10", "11", "12"}, "2": nil, "x": nil,
	} {
		got := suggestions(SuggestNumbers(12), typed)
		slices.Sort(got)
		slices.Sort(want)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %v, want %v", typed, got, want)
		}
	}
}

func TestHelpRows(t *testing.T) {
	var messages struct {
		message.Config
		Help Help
	}
	if err := config.Decode([]byte("help: {entry: '<subcommand>|<arguments>|<command>', hover: '<description>|<usage>', descriptions: {'group info <group>': Show it}}"), &messages); err != nil {
		t.Fatal(err)
	}
	rows := messages.Help.Rows(&messages.Config, "/cloud", []string{"group info <group>", "reload"})
	for i, want := range []struct{ row, hover, click string }{
		{"group info|<group>|/cloud group info <group>", "Show it|/cloud group info <group>", "/cloud group info "},
		{"reload||/cloud reload", "|/cloud reload", "/cloud reload "},
	} {
		hover, _ := rows[i].Style().HoverEvent.Value().(component.Component)
		if got := plain(rows[i]); got != want.row {
			t.Errorf("got the row %q, want %q", got, want.row)
		}
		if got := plain(hover); got != want.hover {
			t.Errorf("got the hover text %q, want %q", got, want.hover)
		}
		if got := rows[i].Style().ClickEvent.Value(); got != want.click {
			t.Errorf("got the click %q, want %q", got, want.click)
		}
	}
}

func plain(c component.Component) string {
	text, ok := c.(*component.Text)
	if !ok {
		return ""
	}
	all := text.Content
	for _, child := range text.Extra {
		all += plain(child)
	}
	return all
}
