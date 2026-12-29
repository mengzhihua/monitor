package containers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// Windows AF_UNIX paths are limited to 108 bytes, so mock sockets cannot live
// under the long per-test TempDir names.
func shortUnixSocket(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "c")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return filepath.Join(dir, "d.sock")
}

func TestUnavailableWithoutSocket(t *testing.T) {
	client := New([]string{filepath.Join(t.TempDir(), "missing.sock")})
	if err := client.Available(); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("missing socket: %v", err)
	}
	if _, err := client.List(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("list without socket: %v", err)
	}
}

func TestListAndActionsAgainstMockSocket(t *testing.T) {
	socket := shortUnixSocket(t)
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var mu sync.Mutex
	actions := []string{}
	mux := http.NewServeMux()
	mux.HandleFunc("/version", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"Version":"mock"}`))
	})
	mux.HandleFunc("/containers/json", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{
			"Id": "abcdef1234567890", "Names": []string{"/web"}, "Image": "nginx", "State": "running", "Status": "Up",
			"Created": 1710601234,
			"Labels":  map[string]string{"com.docker.compose.project": "warehouse", "com.docker.compose.service": "frontend", "private": "unrelated-label"},
			"Env":     []string{"DO_NOT_FORWARD=test"},
			"Ports": []map[string]any{
				{"IP": "::", "PrivatePort": 80, "PublicPort": 8181, "Type": "tcp"},
				{"PrivatePort": 3333, "Type": "udp"},
			},
			"Mounts": []map[string]any{
				{"Type": "bind", "Source": "/host-private/docs", "Destination": "/srv/docs", "RW": false},
				{"Type": "volume", "Source": "/host-private/data", "Destination": "/data", "RW": true},
			},
		}})
	})
	mux.HandleFunc("/containers/", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		actions = append(actions, r.URL.Path)
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	go http.Serve(ln, mux)
	client := New([]string{socket})
	list, err := client.List(context.Background())
	if err != nil || len(list) != 1 || list[0].Name != "web" || list[0].ID != "abcdef123456" {
		t.Fatalf("list: %+v %v", list, err)
	}
	item := list[0]
	if item.Project != "warehouse" || item.Service != "frontend" || item.Created != 1710601234 ||
		len(item.Ports) != 2 || item.Ports[0] != (Port{Address: "::", Host: 8181, Container: 80, Protocol: "tcp"}) ||
		item.Ports[1].Host != 0 || item.Ports[1].Protocol != "udp" ||
		len(item.Mounts) != 2 || item.Mounts[0].Source != "/host-private/docs" || !item.Mounts[0].ReadOnly ||
		item.Mounts[1].Target != "/data" || item.Mounts[1].ReadOnly {
		t.Fatalf("unexpected details: %+v", item)
	}
	payload, err := json.Marshal(item)
	if err != nil || bytes.Contains(payload, []byte("host-private")) || bytes.Contains(payload, []byte("unrelated-label")) || bytes.Contains(payload, []byte("DO_NOT_FORWARD")) {
		t.Fatalf("unexpected container payload: %s %v", payload, err)
	}
	for _, action := range []string{"start", "stop", "restart"} {
		if err := client.Act(context.Background(), list[0].ID, action); err != nil {
			t.Fatalf("%s: %v", action, err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(actions) != 3 {
		t.Fatalf("actions: %v", actions)
	}
}

func TestConcurrentListDoesNotPanicAfterTransportError(t *testing.T) {
	socket := shortUnixSocket(t)
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/version", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"Version":"mock"}`))
	})
	mux.HandleFunc("/containers/json", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{})
	})
	go http.Serve(ln, mux)
	client := New([]string{socket})
	if _, err := client.List(context.Background()); err != nil {
		t.Fatal(err)
	}
	ln.Close()
	done := make(chan struct{})
	for i := 0; i < 8; i++ {
		go func() {
			defer func() { done <- struct{}{} }()
			_, _ = client.List(context.Background())
		}()
	}
	for i := 0; i < 8; i++ {
		<-done
	}
}
