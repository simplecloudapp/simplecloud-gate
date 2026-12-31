package command

import (
	"reflect"
	"testing"
	"time"

	"github.com/simplecloudapp/simplecloud-gate/plugins/internal/config"
)

func TestMissingTextsAreLikeTheBundledFile(t *testing.T) {
	contents, err := embedded.ReadFile("defaults/" + messagesFile)
	if err != nil {
		t.Fatal(err)
	}
	var file, defaults MessageConfig
	if err := config.Decode(contents, &file); err != nil {
		t.Fatal(err)
	}
	if err := config.Decode(nil, &defaults); err != nil {
		t.Fatal(err)
	}
	// The parsed tags can't be compared.
	file.Config, defaults.Config = MessageConfig{}.Config, MessageConfig{}.Config
	if !reflect.DeepEqual(file, defaults) {
		t.Errorf("got  %+v\nwant %+v", defaults, file)
	}
}

func TestDurationTextLikeJava(t *testing.T) {
	for seconds, want := range map[int]string{
		0: "0s", 5: "5s", 60: "1m", 61: "1m 1s", 3600: "1h", 3605: "1h 0m 5s", 86400: "1d", 86405: "1d 0h 0m 5s",
		34560003: "400d 0h 0m 3s",
	} {
		if got := durationText(time.Duration(seconds) * time.Second); got != want {
			t.Errorf("%d: got %q, want %q", seconds, got, want)
		}
	}
}

func TestSentence(t *testing.T) {
	for name, want := range map[string]string{"SERVER_TYPE": "Server type", "available": "Available", "": ""} {
		if got := sentence(name); got != want {
			t.Errorf("%q: got %q, want %q", name, got, want)
		}
	}
}
