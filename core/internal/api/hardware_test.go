package api

import (
	"strings"
	"testing"
	"time"

	"github.com/mengzhihua/monitor/core/internal/hub"
	"github.com/mengzhihua/monitor/core/internal/registry"
)

func TestHardwareNodeReadingsFollowRoomScope(t *testing.T) {
	const viewer = "hardware-test-viewer"
	s, _ := aiTestServer(t, Options{Users: []User{{Name: "reader", Token: viewer, Role: RoleViewer, Rooms: []string{"allowed"}}}})
	s.reg.Host.Hardware = &registry.Hardware{CPUModel: "Local CPU"}
	nodes, err := hub.Open(s.db, t.TempDir(), hub.Options{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	node, err := nodes.AcceptReplica(registry.Host{ID: s.reg.Host.ID, Hostname: "agent", UpdateEvery: 1,
		Hardware: &registry.Hardware{CPUModel: "Remote CPU", Modules: []registry.MemoryModule{{ConfiguredMT: 3133}}}},
		[]*registry.Chart{{ID: registry.FrequencyChart, Dimensions: []*registry.Dimension{{ID: "average"}}}},
		[]hub.ReplicaSample{{Chart: registry.FrequencyChart, T: now.Unix(), V: map[string]float64{"average": 2713.5}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	s.opt.Nodes = nodes
	for _, path := range []string{"/api/v1/nodes", "/api/v1/operations"} {
		viewRequest(t, s, "GET", path, "", "", 401)
		for _, room := range []string{"blocked", "allowed", "blocked"} {
			node.SetMembership("scope", room)
			body := viewRequest(t, s, "GET", path, viewer, "", 200).Body.String()
			if !strings.Contains(body, "Local CPU") {
				t.Fatalf("local hardware missing in %s", path)
			}
			for _, mark := range []string{"Remote CPU", `"configured_mt":3133`, `"average":2713.5`} {
				if strings.Contains(body, mark) != (room == "allowed") {
					t.Errorf("%s returned incorrect scope for %q in %q", path, mark, room)
				}
			}
		}
	}
	node.SetMembership("scope", "allowed")
	for _, tc := range []struct {
		q     string
		found bool
	}{{"ReMoTe+3133", true}, {"remote+3200", false}} {
		result := viewRequest(t, s, "GET", "/api/v1/operations?limit=1&q="+tc.q, viewer, "", 200).Body.String()
		if strings.Contains(result, "Remote CPU") != tc.found || strings.Contains(result, "Local CPU") {
			t.Fatalf("bad paged hardware search for %s", tc.q)
		}
	}
	node.SetMembership("scope", "blocked")
	body := viewRequest(t, s, "GET", "/api/v1/info", viewer, "", 200).Body.String()
	if !strings.Contains(body, "Local CPU") || strings.Contains(body, "Remote CPU") {
		t.Fatal("info did not isolate local host")
	}
	// The registry retains charts for history, even when an older peer reconnects.
	node, err = nodes.AcceptReplica(registry.Host{ID: s.reg.Host.ID, Hostname: "older", UpdateEvery: 1}, nil, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	node.SetMembership("scope", "allowed")
	result := viewRequest(t, s, "GET", "/api/v1/nodes", viewer, "", 200).Body.String()
	if strings.Contains(result, "2713.5") || !strings.Contains(result, "older") {
		t.Fatal("old agent inherited a previous live reading")
	}
}
