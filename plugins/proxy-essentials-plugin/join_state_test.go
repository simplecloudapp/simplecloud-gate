package proxyessentials

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	cloudapi "github.com/simplecloudapp/cloud-api/go"
)

// fakeController has this proxy and its group.
type fakeController struct {
	proxyState, groupState string
	failChanges            bool
}

func (c *fakeController) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	properties := func(state string) map[string]any { return map[string]any{joinStateProperty: state} }
	var answer any
	switch r.Method + " " + r.URL.Path {
	case "GET /v0/servers":
		answer = map[string]any{"servers": []any{map[string]any{
			"server_id": testProxyID, "state": "AVAILABLE", "properties": properties(c.proxyState),
			"server_group_id": "g1", "server_group": map[string]any{"id": "g1", "name": "proxy"},
		}}}
	case "GET /v0/server-groups":
		answer = map[string]any{"server_groups": []any{map[string]any{
			"server_group_id": "g1", "name": "proxy", "properties": properties(c.groupState),
		}}}
	case "PATCH /v0/servers/properties":
		if c.failChanges {
			http.Error(w, "{}", http.StatusServiceUnavailable)
			return
		}
		var change struct{ Properties map[string]string }
		_ = json.NewDecoder(r.Body).Decode(&change)
		c.proxyState = change.Properties[joinStateProperty]
		answer = map[string]any{"properties": change.Properties}
	default:
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(answer)
}

func TestGroupChangesWithoutConnection(t *testing.T) {
	for name, test := range map[string]struct {
		proxyState  string
		failChanges bool
		want        string
	}{
		"same as the group": {proxyState: "public", want: "maintenance"},
		"tries again":       {proxyState: "public", failChanges: true, want: "maintenance"},
		"its own":           {proxyState: "staff", want: "staff"},
	} {
		app := testApplication(t)
		controller := &fakeController{proxyState: test.proxyState, groupState: "public"}
		server := httptest.NewServer(controller)
		defer server.Close()
		client, err := cloudapi.NewClient(cloudapi.Options{ControllerURL: server.URL, NetworkID: "network", NetworkSecret: "secret"})
		if err != nil {
			t.Fatal(err)
		}
		app.cloud.Client = client
		if err := app.joinStates.load(t.Context()); err != nil {
			t.Fatal(err)
		}

		controller.groupState = "maintenance"
		if test.failChanges {
			controller.failChanges = true
			if err := app.joinStates.load(t.Context()); err == nil {
				t.Errorf("%s: a failed change isn't reported", name)
			}
			controller.failChanges = false
		}
		if err := app.joinStates.load(t.Context()); err != nil {
			t.Fatal(err)
		}
		if controller.proxyState != test.want {
			t.Errorf("%s: got %q, want %q", name, controller.proxyState, test.want)
		}
	}
}
