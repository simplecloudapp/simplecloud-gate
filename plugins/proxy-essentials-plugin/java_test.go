package proxyessentials

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/minimessage"
	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/common/minecraft/component/codec"
)

// javaResults is testdata/java.json, which holds what SimpleCloud's Java plugin makes of the same input.
type javaResults struct {
	Motd, Smallcaps []struct {
		Line      string
		Component json.RawMessage
	}
	Width []struct {
		Line  string
		Width float32
	}
	Legacy []struct{ Line, Text string }
	Random []struct {
		Seed          int64
		Limit, Number int
	}
	Time []struct {
		Time, Pattern, Text string
		Error               bool
	}
}

func loadJavaResults(t *testing.T) javaResults {
	t.Helper()
	contents, err := os.ReadFile("testdata/java.json")
	if err != nil {
		t.Fatal(err)
	}
	var results javaResults
	if err := json.Unmarshal(contents, &results); err != nil {
		t.Fatal(err)
	}
	return results
}

func parse(t *testing.T, line string) component.Component {
	t.Helper()
	parsed, err := minimessage.Deserialize(line, centerTag, minimessage.Parsed("ping", "<red>5"), smallCapsTag)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

// describe lists the texts with their style, in a form that only depends on what players see.
func describe(c component.Component) []string {
	var styles, texts []string
	var add func(c component.Component, inherited component.Style)
	add = func(c component.Component, inherited component.Style) {
		merged, style := inherited, c.Style()
		if style.Font != nil {
			merged.Font = style.Font
		}
		if style.Color != nil {
			merged.Color = style.Color
		}
		if style.Bold != component.NotSet {
			merged.Bold = style.Bold
		}
		if style.Insertion != nil {
			merged.Insertion = style.Insertion
		}
		if own := plainText(c); own != "" {
			insertion := ""
			if merged.Insertion != nil {
				insertion = *merged.Insertion
			}
			described := fmt.Sprintf("font=%v color=%v bold=%v insertion=%s", merged.Font, merged.Color, merged.Bold == component.True, insertion)
			if last := len(styles) - 1; last >= 0 && styles[last] == described {
				texts[last] += own
			} else {
				styles, texts = append(styles, described), append(texts, own)
			}
		}
		for _, child := range minimessage.Children(c) {
			add(child, merged)
		}
	}
	add(c, component.Style{})
	for i := range texts {
		texts[i] = styles[i] + ": " + texts[i]
	}
	return texts
}

func TestMotdLikeJava(t *testing.T) {
	for _, test := range loadJavaResults(t).Motd {
		want, err := codec.JsonUniversal.Unmarshal(test.Component)
		if err != nil {
			t.Fatal(err)
		}
		got := motdLines(parse(t, test.Line), parse(t, ""))
		if !slices.Equal(describe(got), describe(want)) {
			t.Errorf("%s:\n got %s\nwant %s", test.Line, describe(got), describe(want))
		}
	}
}

func TestSmallCapsLikeJava(t *testing.T) {
	for _, test := range loadJavaResults(t).Smallcaps {
		want, err := codec.JsonUniversal.Unmarshal(test.Component)
		if err != nil {
			t.Fatal(err)
		}
		if got := parse(t, test.Line); !slices.Equal(describe(got), describe(want)) {
			t.Errorf("%s:\n got %s\nwant %s", test.Line, describe(got), describe(want))
		}
	}
}

func TestTextWidthLikeJava(t *testing.T) {
	for _, test := range loadJavaResults(t).Width {
		if got := textWidth(parse(t, test.Line), textStyle{}); got != test.Width {
			t.Errorf("%s: got %v, want %v", test.Line, got, test.Width)
		}
	}
}

func TestLegacyTextLikeJava(t *testing.T) {
	for _, test := range loadJavaResults(t).Legacy {
		if got := legacyText(parse(t, test.Line)); got != test.Text {
			t.Errorf("%s: got %s, want %s", test.Line, got, test.Text)
		}
	}
	// Java writes the code again for every letter, even if the color stays the same.
	if got := legacyText(parse(t, "<gradient:red:blue>Hello World")); got != "§cHell§do W§9orld" {
		t.Errorf("gradient: got %s", got)
	}
}

func TestRandomLikeKotlin(t *testing.T) {
	for _, test := range loadJavaResults(t).Random {
		if got := kotlinRandom(test.Seed, test.Limit); got != test.Number {
			t.Errorf("%d below %d: got %d, want %d", test.Seed, test.Limit, got, test.Number)
		}
	}
}

func TestTimeLikeJava(t *testing.T) {
	for _, test := range loadJavaResults(t).Time {
		now, err := time.ParseInLocation("2006-01-02T15:04:05", test.Time, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		got, err := formatTime(now, test.Pattern)
		if (err != nil) != test.Error || err == nil && got != test.Text {
			t.Errorf("%s with %q: got %q %v, want %q", test.Time, test.Pattern, got, err, test.Text)
		}
	}
}
