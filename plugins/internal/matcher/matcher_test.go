package matcher

import "testing"

func TestMatches(t *testing.T) {
	for _, test := range []struct {
		operation   Operation
		name, value string
		want        bool
	}{
		{Regex, "lobby-12", `lobby-\d+`, true},
		{Regex, "my-lobby-12", `lobby-\d+`, false},
		{Regex, "lobby-12x", `lobby-\d+`, false},
		{Regex, "Lobby", "lobby", false},
		{Regex, "Lobby", "(?i)lobby", true},
		{Regex, "vip", "lobby|vip", true},
		{Regex, "game-1", "(?!lobby).*", true},
		{Regex, "lobby-1", "(?!lobby).*", false},
		{Regex, "lobby\n", "lobby", false},
		{Pattern, "lobby-1", `lobby-\d`, true},
		{Equals, "LOBBY", "lobby", true},
		{Equals, "lobby-1", "lobby", false},
		{Contains, "my-LOBBY-1", "lobby", true},
		{StartsWith, "Lobby-1", "lobby", true},
		{StartsWith, "my-lobby", "lobby", false},
		{StartsWith, "anything", "", true},
		{EndsWith, "my-Lobby", "lobby", true},
		{GreaterThan, "10", "9", true},
		{GreaterThan, "9", "9", false},
		{GreaterThan, "lobby", "9", false},
		{GreaterThan, "10", "lobby", false},
		{GreaterThan, "3000000000", "9", false},
	} {
		if got := (Matcher{test.operation, test.value, false}).Matches(test.name); got != test.want {
			t.Errorf("%+v: got %v", test, got)
		}
		if got := (Matcher{test.operation, test.value, true}).Matches(test.name); got == test.want {
			t.Errorf("negated %+v: got %v", test, got)
		}
	}
}

func TestValidate(t *testing.T) {
	if err := (&Matcher{Operation: Regex, Value: "("}).Validate(); err == nil {
		t.Error("accepted a broken expression")
	}
	if err := (&Matcher{Operation: Equals, Value: "("}).Validate(); err != nil {
		t.Error(err)
	}
}
