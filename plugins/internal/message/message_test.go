package message

import (
	"strings"
	"testing"

	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/config"
	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/minimessage"
	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/gate/pkg/edition/java/proto/util"
)

func text(t *testing.T, contents, line string, tags ...minimessage.Resolver) string {
	t.Helper()
	var texts struct{ Config }
	if err := config.Decode([]byte(contents), &texts); err != nil {
		t.Fatal(err)
	}
	var json strings.Builder
	if err := util.LatestJsonCodec().Marshal(&json, texts.Text(line, tags...)); err != nil {
		t.Fatal(err)
	}
	return json.String()
}

func TestText(t *testing.T) {
	const custom = "palette: {brand: '#010203', own: '#040506'}\nvariables: {name: '<own>Net', prefix: '<brand>x'}"
	for _, test := range []struct {
		name, contents, line, same string
		tags                       []minimessage.Resolver
	}{
		{"default palette", "", "<brand>a", "<#3B95FF>a", nil},
		{"default prefix", "", "<prefix> a", "<#3B95FF><b>⚡</b></#3B95FF> a", nil},
		{"changed palette", custom, "<brand>a<own>b<error>c", "<#010203>a<#040506>b<#FF3B30>c", nil},
		{"variables with palette", custom, "<prefix> <name>", "<#010203>x</#010203> <#040506>Net", nil},
		{"values aren't parsed", "", "<group>", `\<red>a`, []minimessage.Resolver{Tag("group", "<red>a")}},
		{"variables win over values", custom, "<name>", "<#040506>Net", []minimessage.Resolver{Tag("name", "value")}},
		{"player name inside of another tag", "", "<hover:show_text:'<playername>'>a", "<hover:show_text:'Alex'>a",
			[]minimessage.Resolver{Tag("playername", "Alex")}},
		{"unsafe player name", "", "<playername>", `\<red>a`, []minimessage.Resolver{Tag("playername", "<red>a")}},
	} {
		if got, want := text(t, test.contents, test.line, test.tags...), text(t, "palette: {}\nvariables: {}", test.same); got != want {
			t.Errorf("%s:\n got %s\nwant %s", test.name, got, want)
		}
	}
}

func TestLegacyCodesAreShown(t *testing.T) {
	texts := &Config{}
	shown, ok := texts.Text("§ca <brand>").(*component.Text)
	if !ok || shown.Content != "§ca <brand>" {
		t.Errorf("got %+v", shown)
	}
}

func TestInvalidPalette(t *testing.T) {
	var texts struct{ Config }
	if err := config.Decode([]byte("palette: {brand: blue}"), &texts); err == nil || !strings.Contains(err.Error(), "brand") {
		t.Errorf("got %v", err)
	}
}
