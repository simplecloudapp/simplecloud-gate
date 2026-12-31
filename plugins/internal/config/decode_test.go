package config

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

type color string

func (color) Values() []string { return []string{"RED", "GREEN"} }

type texts struct {
	Header string
	Entry  string `default:"<entry>"`
}

type shared struct {
	Variables map[string]string
}

func (s *shared) SetDefaults() { s.Variables = map[string]string{"prefix": "x"} }

func (s *shared) Validate() error {
	if s.Variables["prefix"] == "bad" {
		return errors.New("bad prefix")
	}
	return nil
}

type options struct {
	shared
	Version     int   `default:"2"`
	Enabled     bool  `default:"true"`
	UpdateTime  int64 `default:"20"`
	Limit       *int64
	ForcedColor color `default:"RED"`
	Names       []string
	Help        texts
	Entries     []texts
}

func (o *options) SetDefaults() {
	o.shared.SetDefaults()
	o.Names = []string{"a"}
	o.Help.Header = "help"
	o.Entries = []texts{{Header: "first"}}
}

func decoded(t *testing.T, contents string) options {
	t.Helper()
	var target options
	if err := Decode([]byte(contents), &target); err != nil {
		t.Fatal(err)
	}
	return target
}

func TestDefaults(t *testing.T) {
	want := options{
		shared: shared{Variables: map[string]string{"prefix": "x"}}, Version: 2, Enabled: true, UpdateTime: 20,
		ForcedColor: "RED", Names: []string{"a"}, Help: texts{"help", "<entry>"}, Entries: []texts{{Header: "first"}},
	}
	for _, contents := range []string{"", "# only a comment", "{}", "help:\nnames: ~\nunknown: 1"} {
		if got := decoded(t, contents); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %+v", contents, got)
		}
	}
}

func TestGivenSectionsUseTheirOwnDefaults(t *testing.T) {
	got := decoded(t, "help: {}\nnames: []\nentries: [{header: h}]\nvariables: {}")
	if got.Help != (texts{"", "<entry>"}) || len(got.Names) != 0 || got.Entries[0] != (texts{"h", "<entry>"}) || len(got.Variables) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestValues(t *testing.T) {
	got := decoded(t, `
version: "3"
enabled: no
updateTime: 40
limit: 0x10
forced-color: GREEN
names: single
help: {header: [one]}
`)
	if got.Version != 3 || got.Enabled || got.UpdateTime != 40 || *got.Limit != 16 || got.ForcedColor != "GREEN" ||
		!reflect.DeepEqual(got.Names, []string{"single"}) || got.Help.Header != "one" {
		t.Fatalf("got %+v", got)
	}
}

func TestScalarsReadLikeJava(t *testing.T) {
	got := decoded(t, `
variables:
  a: 1.20
  b: yes
  c: 010
  d: 1_000
  e: 1:30
  f: "1.20"
  g: 1e10
  h:
  i: ''
  j: 0.0001
  k: 1.0
  l: -5
  m: Off
  n: hello world
  o: 0x1F
  p: 12345678901234567890
  q: +7
  r: .5
  s: 0b101
  t: 1.0E+3
  u: 12:30:45
  v: 089
  w: 0o17
  x: -0
  y: 100000000.0
  z: y
`)
	want := map[string]string{
		"a": "1.2", "b": "true", "c": "8", "d": "1000", "e": "90", "f": "1.20", "g": "1.0E10", "i": "", "j": "1.0E-4",
		"k": "1.0", "l": "-5", "m": "false", "n": "hello world", "o": "31", "p": "12345678901234567890", "q": "7", "r": "0.5",
		"s": "5", "t": "1000.0", "u": "45045", "v": "089", "w": "0o17", "x": "0", "y": "1.0E8", "z": "y",
	}
	if !reflect.DeepEqual(got.Variables, want) {
		t.Fatalf("got %v", got.Variables)
	}
}

func TestMergesAndDuplicates(t *testing.T) {
	got := decoded(t, `
base: &base {header: base, entry: base}
other: &other {header: other}
help:
  <<: [*other, *base]
  entry: own
entries: [*base]
version: 1
version: 2
update-time: 1
updateTime: 2
`)
	if got.Help != (texts{"other", "own"}) || got.Entries[0] != (texts{"base", "base"}) || got.Version != 2 || got.UpdateTime != 2 {
		t.Fatalf("got %+v", got)
	}
}

func TestErrors(t *testing.T) {
	for contents, message := range map[string]string{
		"- a":                             "keys and values",
		"a: [":                            "yaml",
		"version: broken":                 "version: line 1",
		"version: 2147483648000000000000": "whole number",
		"enabled: maybe":                  "true or false",
		"forced-color: red":               "one of RED, GREEN",
		"names: [{a: b}]":                 "entry 1",
		"help: {header: [a, b]}":          "help: header",
		"variables: {prefix: bad}":        "bad prefix",
	} {
		var target options
		if err := Decode([]byte(contents), &target); err == nil || !strings.Contains(err.Error(), message) {
			t.Errorf("%q: got %v", contents, err)
		}
	}
}
