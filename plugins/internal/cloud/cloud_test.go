package cloud

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	controllerv2 "buf.build/gen/go/simplecloud/controller/protocolbuffers/go"
	cloudapi "github.com/simplecloudapp/cloud-api/go"
)

func TestAddressHashLikeJava(t *testing.T) {
	for address, want := range map[string]string{
		"127.0.0.1:25565":                "2130731998",
		"203.0.113.200:1":                "-889163319",
		"[::ffff:203.0.113.200]:1":       "-889163319",
		"[2001:db8::ff00:42:8329]:65535": "541298400",
		"[::1]:0":                        "1",
		"not an address":                 "0",
	} {
		if got := addressHash(address); got != want {
			t.Errorf("%s: got %s, want %s", address, got, want)
		}
	}
}

func TestPresenceHash(t *testing.T) {
	if got := presenceHash(nil); got != 0 {
		t.Errorf("nobody is online: got %d", got)
	}
	players := []*controllerv2.ProxyPresencePlayerSnapshot{
		{PlayerId: "id-1", ConnectedServerName: "lobby-1"}, {PlayerId: "id-2"},
	}
	if got, want := presenceHash(players), uint32(2974471906); got != want {
		t.Errorf("got %d, want %d", got, want)
	}
}

func TestReason(t *testing.T) {
	answered := func(status int, message string) error {
		return fmt.Errorf("request: %w", &Error{Status: status, Message: message, Err: errors.New("cause")})
	}
	for _, test := range []struct {
		err  error
		want string
	}{
		{errors.New("broken"), "an internal error occurred"},
		{answered(0, ""), "the controller is not reachable"},
		{answered(http.StatusServiceUnavailable, "Down"), "the controller is currently unavailable"},
		{answered(http.StatusBadRequest, "The group is full. (400)"), "the group is full"},
		{answered(http.StatusBadRequest, "UUID is missing"), "UUID is missing"},
		{answered(http.StatusBadRequest, "Äpfel fehlen"), "äpfel fehlen"},
		{answered(http.StatusBadRequest, " (400)"), "an unknown error occurred"},
	} {
		if got := Reason(test.err); got != test.want {
			t.Errorf("%v: got %q, want %q", test.err, got, test.want)
		}
	}
}

func TestResult(t *testing.T) {
	if value, err := Result(1, nil, nil); value != 1 || err != nil {
		t.Errorf("got %d %v", value, err)
	}
	if _, err := Result(0, nil, cloudapi.ErrNotFound); !IsNotFound(err) {
		t.Errorf("got %v", err)
	}
	if _, err := Result(0, &http.Response{StatusCode: http.StatusNotFound}, errors.New("404")); !IsNotFound(err) {
		t.Errorf("got %v", err)
	}
	if _, err := Result(0, nil, errors.New("connection refused")); IsNotFound(err) || err.Error() != "connection refused" {
		t.Errorf("got %v", err)
	}
}

func TestAnswerMessage(t *testing.T) {
	for body, want := range map[string]string{
		`{"error": "group not found"}`: "group not found",
		" plain text \n":               "plain text",
		`{"error": ""}`:                `{"error": ""}`,
		"":                             "Controller request failed",
		strings.Repeat("a", 300):       strings.Repeat("a", 200),
	} {
		if got := answerMessage([]byte(body)); got != want {
			t.Errorf("%q: got %q, want %q", body, got, want)
		}
	}
}

func TestServerFromEvent(t *testing.T) {
	event := &cloudapi.ServerStartedEvent{
		ServerId:      "id",
		ServerGroupId: "group-id",
		State:         controllerv2.ServerState_SERVER_STATE_AVAILABLE,
		Config:        &controllerv2.BaseServerConfig{MaxPlayers: 50, Properties: map[string]string{"own": "1"}},
		RuntimeInfo:   &controllerv2.ServerRuntimeInfo{NumericalId: 3, Ip: "192.0.2.1", Port: 25565, PlayerCount: 4},
		GroupConfig: &controllerv2.ServerGroupConfig{BaseConfig: &controllerv2.BaseServerConfig{
			Name: "lobby", Type: controllerv2.ServerType_SERVER_TYPE_SERVER, Properties: map[string]string{"own": "2", "shared": "3"},
		}},
	}
	server := serverFromEvent(event, stateName(event.GetState().String()))
	if server.Name() != "lobby-3" || server.BaseName() != "lobby" || server.Type != TypeServer || !server.Online() ||
		server.MaxPlayers != 50 || server.PlayerCount != 4 || server.GroupID != "group-id" {
		t.Errorf("got %+v", server)
	}
	if got, want := server.AllProperties(), map[string]any{"own": "1", "shared": "3"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got the properties %v, want %v", got, want)
	}
}

func TestProxyName(t *testing.T) {
	for _, test := range []struct{ group, number, want string }{
		{"proxy", "2", "proxy-2"}, {"proxy", "", "proxy"}, {"", "2", "id"},
	} {
		t.Setenv("SIMPLECLOUD_UNIQUE_ID", "id")
		t.Setenv("SIMPLECLOUD_GROUP", test.group)
		t.Setenv("SIMPLECLOUD_NUMERICAL_ID", test.number)
		if got := proxyName(); got != test.want {
			t.Errorf("%+v: got %q", test, got)
		}
	}
}
