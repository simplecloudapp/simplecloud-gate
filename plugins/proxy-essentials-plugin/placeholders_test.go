package proxyessentials

import "testing"

func TestPingColor(t *testing.T) {
	format := FormatConfig{PingColors: []PingColor{{100, "yellow"}, {-1, "gray"}, {0, "green"}}}
	for ping, want := range map[int64]string{-5: "<dark_red>", -1: "gray", 0: "green", 99: "green", 100: "yellow", 5000: "yellow"} {
		if got := format.pingColor(ping); got != want {
			t.Errorf("%d: got %q, want %q", ping, got, want)
		}
	}
}
