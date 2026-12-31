// Package commands is what the commands of all plugins have in common.
package commands

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/go-logr/logr"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/cloud"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/message"
	"go.minekube.com/brigodier"
	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/gate/pkg/command"
)

// Exceptions are the texts for commands that were used wrong or failed.
type Exceptions struct {
	Syntax     string `default:"<prefix> <error>Use <command> instead."`
	Permission string `default:"<prefix> <error>You don't have permission to use this command."`
	Failed     string `default:"<prefix> <error>The command failed because <reason>."`
}

// Handler runs a command. If it returns an error, the sender gets the text for failed commands.
type Handler func(c *command.Context) error

// Run turns the handler into a command. Texts returns the current texts, because they can change at any time.
func Run(log logr.Logger, texts func() (*message.Config, Exceptions), handler Handler) brigodier.Command {
	return command.Command(func(c *command.Context) error {
		err := handler(c)
		if err == nil {
			return nil
		}
		log.Info("a command failed", "command", c.Input, "error", err.Error())
		config, exceptions := texts()
		config.Send(c, exceptions.Failed, message.Tag("reason", cloud.Reason(err)))
		return nil
	})
}

// Permission lets only senders with one of the permissions use a command.
func Permission(names ...string) func(context.Context) bool {
	return command.Requires(func(c *command.RequiresContext) bool { return slices.ContainsFunc(names, c.HasPermission) })
}

// Suggest offers the values that start with what the sender already typed.
func Suggest(values func(c *command.Context) []string) brigodier.SuggestionProvider {
	return command.SuggestFunc(func(c *command.Context, builder *brigodier.SuggestionsBuilder) *brigodier.Suggestions {
		var matching []string
		for _, value := range values(c) {
			if strings.HasPrefix(strings.ToLower(value), builder.RemainingLowerCase) {
				matching = append(matching, value)
			}
		}
		slices.SortFunc(matching, compareSuggestions)
		for _, value := range matching {
			builder.Suggest(value)
		}
		return builder.Build()
	})
}

// compareSuggestions sorts like other Minecraft servers: numbers by their value and texts without regard to the case.
func compareSuggestions(a, b string) int {
	first, firstErr := strconv.Atoi(a)
	second, secondErr := strconv.Atoi(b)
	if firstErr == nil && secondErr == nil {
		return cmp.Compare(first, second)
	}
	return strings.Compare(strings.ToLower(a), strings.ToLower(b))
}

// SuggestNumbers offers the numbers up to the limit that start with what the sender already typed.
func SuggestNumbers(limit int) brigodier.SuggestionProvider {
	return command.SuggestFunc(func(_ *command.Context, builder *brigodier.SuggestionsBuilder) *brigodier.Suggestions {
		typed, err := strconv.Atoi(builder.Remaining)
		if err != nil && builder.Remaining != "" {
			return builder.Build()
		}
		for digit := range 10 {
			if number := typed*10 + digit; number > 0 && number <= limit {
				builder.Suggest(strconv.Itoa(number))
			}
		}
		return builder.Build()
	})
}

// Help is the texts of a list of commands.
type Help struct {
	Entry string `default:"   <interactive><subcommand></interactive> <muted><arguments>"`
	Hover string `default:"<highlight><description><br><muted>Usage: <highlight><usage><br><br><interactive>Click to type this command"`
	// Descriptions belong to the usages without the root command.
	Descriptions map[string]string
}

var argumentStart = regexp.MustCompile(` [<\[]`)

// Rows returns one row for each usage, such as "group info <group>" of /cloud. A click on a row types the command.
func (h Help) Rows(config *message.Config, root string, usages []string) []component.Component {
	rows := make([]component.Component, len(usages))
	for i, usage := range usages {
		subcommand, arguments := usage, ""
		if start := argumentStart.FindStringIndex(usage); start != nil {
			subcommand, arguments = usage[:start[0]], usage[start[0]+1:]
		}
		row := config.Text(h.Entry,
			message.Tag("subcommand", subcommand),
			message.Tag("command", root+" "+usage),
			message.Tag("arguments", arguments),
		)
		hover := config.Text(h.Hover,
			message.Tag("description", h.Descriptions[usage]),
			message.Tag("usage", root+" "+usage),
		)
		style := row.Style()
		style.HoverEvent = component.ShowText(hover)
		style.ClickEvent = component.SuggestCommand(root + " " + subcommand + " ")
		rows[i] = row
	}
	return rows
}
