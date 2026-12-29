package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mengzhihua/monitor/core/internal/audit"
	"github.com/mengzhihua/monitor/core/internal/filetransfer"
	"github.com/mengzhihua/monitor/core/internal/hostfiles"
	"github.com/mengzhihua/monitor/core/internal/stream"
)

func TestDesktopTransferHubStreamMQTT(t *testing.T) {
	local := t.TempDir()
	log, err := audit.Open(t.TempDir(), 100)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { log.Close() })
	server, nodes := newHub(t, Options{Files: &hostfiles.Store{Dir: local}, Token: "shared", Audit: log, Users: []User{
		{Name: "alice", Token: "alice-test", Role: RoleAdmin, Rooms: []string{"team"}},
		{Name: "bob", Token: "bob-test", Role: RoleAdmin},
		{Name: "viewer", Token: "reader-test", Role: RoleViewer},
	}})
	run := func(action, token, body string, status int) string {
		t.Helper()
		return shellRequest(t, server, "/api/v1/files/"+action, token, body, server.URL, status)
	}
	const alice = "alice-test"
	for _, token := range []string{"shared", "reader-test", alice} {
		run("transfers", token, "{}", 403)
	}
	for _, token := range []string{alice, "bob-test"} {
		shellRequest(t, server, "/api/v1/plugins/cloud-desktop", token, `{"enabled":true}`, server.URL, 200)
	}
	for _, action := range []string{"transfers?node=", "transfer-start", "transfer-cancel", "transfer-resume", "transfer-remove", "transfer-clear"} {
		run(action, alice, `{"unknown":true}`, 400)
	}
	run("transfer-start", alice, `{"to":"agent-1"}`, 400)
	run("transfer-start", alice, `{"from":"agent-1"}`, 400)
	shellRequest(t, server, "/api/v1/files/transfers", alice, "{}", "https://untrusted.invalid", 403)
	hosts := map[string]string{"": local}
	for _, protocol := range []string{"stream", "mqtt"} {
		dir := t.TempDir()
		hosts[protocol] = dir
		reg, db, _ := newAgent(t, server.URL, nil)
		reg.Host.ID = protocol
		files := &hostfiles.Store{Dir: dir}
		client := stream.NewClient(reg, db, stream.ClientOptions{Files: files, Destinations: []string{server.URL}, APIKey: testKey, Protocol: protocol, Timeout: 10 * time.Second})
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { defer close(done); client.Run(ctx) }()
		t.Cleanup(func() { cancel(); <-done; files.Close() })
		waitNode(t, nodes, protocol)
	}
	body := func(i int, from, to string) string {
		return fmt.Sprintf(`{"id":"%032x","from":%q,"to":%q,"paths":["private-folder"],"directory":".","conflict":"rename"}`, i, from, to)
	}
	remote, _ := nodes.Get("mqtt")
	remote.SetMembership("space", "other")
	run("transfer-start", alice, body(1, "mqtt", "stream"), 403)
	run("transfer-start", alice, body(1, "stream", "mqtt"), 403)
	remote.SetMembership("space", "team")
	payload := bytes.Repeat([]byte("stream-mqtt-文件"), 38000)
	if err := os.MkdirAll(filepath.Join(local, "private-folder", "empty"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(local, "private-folder", "笔记.bin"), payload, 0600); err != nil {
		t.Fatal(err)
	}
	for i, pair := range [][2]string{{"", "stream"}, {"stream", "mqtt"}, {"mqtt", ""}} {
		input := body(i+1, pair[0], pair[1])
		run("transfer-start", alice, input, 200)
		run("transfer-start", alice, input, 200)
		var current filetransfer.Status
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			var jobs []filetransfer.Status
			if err := json.Unmarshal([]byte(run("transfers", alice, "{}", 200)), &jobs); err != nil || len(jobs) != i+1 {
				t.Fatalf("jobs: %+v (%v)", jobs, err)
			}
			current = jobs[0]
			if current.State == "done" || current.State == "failed" {
				break
			}
			time.Sleep(30 * time.Millisecond)
		}
		if current.State != "done" || current.Bytes != int64(len(payload)) || current.Completed != 3 || current.Total != 3 {
			t.Fatalf("%s → %s: %+v", pair[0], pair[1], current)
		}
		name := "private-folder"
		if i == 2 {
			name += " (2)"
		}
		if current.Output != name {
			t.Fatalf("output: %+v", current)
		}
		target := filepath.Join(hosts[pair[1]], name)
		if b, err := os.ReadFile(filepath.Join(target, "笔记.bin")); err != nil || !bytes.Equal(payload, b) {
			t.Fatalf("content mismatch in %s: %v", name, err)
		}
		if info, err := os.Stat(filepath.Join(target, "empty")); err != nil || !info.IsDir() {
			t.Fatal("lost empty directory")
		}
	}
	if got := run("transfers", "bob-test", "{}", 200); strings.TrimSpace(got) != "[]" {
		t.Fatal("second account saw jobs")
	}
	for _, action := range []string{"transfer-resume", "transfer-cancel", "transfer-details", "transfer-remove"} {
		run(action, "bob-test", `{"id":"00000000000000000000000000000001"}`, 404)
	}
	run("transfer-clear", "bob-test", "{}", 200)
	const last = `{"id":"00000000000000000000000000000003"}`
	if !strings.Contains(run("transfer-details", alice, last, 200), "private-folder (2)") {
		t.Error("missing final target")
	}
	remote.SetMembership("space", "other")
	run("transfer-details", alice, last, 403)
	got := run("transfers", alice, "{}", 200)
	if strings.Contains(got, "mqtt") || !strings.Contains(got, "stream") {
		t.Fatalf("scope change: %s", got)
	}
	for _, entry := range log.Query(0, 100, "") {
		if entry.Path == "/api/v1/files/transfers" || strings.Contains(entry.Target+entry.Note, "private-folder") {
			t.Fatalf("unexpected audit: %+v", entry)
		}
	}
	if got := run("transfer-clear", alice, "{}", 200); strings.TrimSpace(got) != "[]" {
		t.Fatal("history was not cleared")
	}
}

func TestDesktopTransferRevocation(t *testing.T) {
	s := newRoomFixture(t).s
	// Keep these test jobs at the first cancellable listing. Exercise the
	// actual HTTP guard, settings handler, queue and consent-change hook.
	entered := make(chan struct{}, 2)
	s.transfers = filetransfer.New(func(ctx context.Context, _ string, action string, _ map[string]string) (json.RawMessage, error) {
		if action != "list" {
			return nil, fmt.Errorf("unexpected action %s", action)
		}
		entered <- struct{}{}
		<-ctx.Done()
		return nil, ctx.Err()
	})
	defer s.Close()
	post := func(base, path, body string, code int) string {
		t.Helper()
		return fileRequest(t, s, base, base, "scoped-admin-token", path, body, code)
	}
	const list = "/api/v1/files/transfers"
	const start = "/api/v1/files/transfer-start"
	const first = `{"id":"00000000000000000000000000000001","from":"allowed-node","to":"unassigned-node","conflict":"rename","paths":["a"],"directory":"."}`
	next := strings.Replace(first, "0001", "0002", 1)
	post(fileTLS, filePlugin, desktopOn, 200)
	post(fileHTTP, start, first, 403)
	post(fileHTTP, filePlugin, desktopHTTPOn, 200)
	post(fileHTTP, start, first, 200)
	post(fileTLS, start, next, 200)
	check := func() {
		t.Helper()
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			t.Fatal("job did not enter preflight")
		}
	}
	check()
	post(fileTLS, filePlugin, desktopHTTPOff, 200)
	post(fileHTTP, list, "{}", 403)
	check()
	got := post(fileTLS, list, "{}", 200)
	if strings.Count(got, `"state":"canceled"`) != 1 || !strings.Contains(got, `"state":"checking"`) {
		t.Fatalf("HTTP opt-out stopped the wrong task: %s", got)
	}
	post(fileTLS, filePlugin, desktopOff, 200)
	post(fileTLS, list, "{}", 403)
	post(fileTLS, filePlugin, desktopOn, 200)
	waitFor(t, "disable cancels secure job", func() bool { return strings.Count(post(fileTLS, list, "{}", 200), `"state":"canceled"`) == 2 })
}
