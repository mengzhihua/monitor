package api

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mengzhihua/monitor/core/internal/audit"
	"github.com/mengzhihua/monitor/core/internal/hostfiles"
	"github.com/mengzhihua/monitor/core/internal/stream"
)

func TestHostFileRouting(t *testing.T) {
	for _, protocol := range []string{"stream", "mqtt"} {
		t.Run(protocol, func(t *testing.T) {
			local := t.TempDir()
			remote := t.TempDir()
			server, nodes := newHub(t, Options{Files: &hostfiles.Store{Dir: local}, Token: "shared", Users: []User{{Name: "alice", Token: "alice-test", Role: RoleAdmin}, {Name: "reader", Token: "reader-test", Role: RoleViewer}}})
			shellRequest(t, server, "/api/v1/plugins/cloud-desktop", "alice-test", `{"enabled":true}`, server.URL, 200)
			reg, db, _ := newAgent(t, server.URL, nil)
			client := stream.NewClient(reg, db, stream.ClientOptions{Files: &hostfiles.Store{Dir: remote}, Destinations: []string{server.URL}, APIKey: testKey, Protocol: protocol, Timeout: 5 * time.Second})
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() { defer close(done); client.Run(ctx) }()
			defer func() { cancel(); <-done }()
			waitNode(t, nodes, "agent-1")
			for _, mode := range []string{"connection", "directory", "transfer"} {
				shellRequest(t, server, "/api/v1/files/diagnose?node=agent-1", "alice-test", `{"mode":"`+mode+`"}`, server.URL, 200)
			}
			if err := os.Mkdir(filepath.Join(remote, "agent-only"), 0700); err != nil {
				t.Fatal(err)
			}
			diagnose := "/api/v1/files/diagnose?node=agent-1"
			for _, tc := range []struct {
				path, want string
				status     int
			}{
				{"agent-only", "指定目录可读取，共 0 项", 200},
				{"private-missing", "目录不存在", 400},
				{"../outside", "相对路径", 400},
			} {
				body, err := json.Marshal(map[string]string{"mode": "path", "path": tc.path})
				if err != nil {
					t.Fatal(err)
				}
				result := shellRequest(t, server, diagnose, "alice-test", string(body), server.URL, tc.status)
				if !strings.Contains(result, tc.want) || strings.Contains(result, tc.path) {
					t.Fatalf("directory diagnostic: %q", result)
				}
			}
			if err := os.WriteFile(filepath.Join(remote, "agent-only", "media.mkv"), []byte("sample data"), 0600); err != nil {
				t.Fatal(err)
			}
			const analyze = "/api/v1/files/analyze"
			const agentReport = analyze + "?node=agent-1"
			shellRequest(t, server, agentReport, "reader-test", "{}", server.URL, 403)
			shellRequest(t, server, agentReport, "alice-test", `{"path":".."}`, server.URL, 400)
			result := shellRequest(t, server, agentReport, "alice-test", `{"path":"agent-only","kind":"video"}`, server.URL, 200)
			var report hostfiles.FileReport
			if err := json.Unmarshal([]byte(result), &report); err != nil || report.Total.Count != 1 ||
				report.Total.Size != 11 || len(report.Files) != 1 || report.Files[0].Path != "agent-only/media.mkv" || strings.Contains(result, "sample data") {
				t.Fatalf("remote analysis: %s, %v", result, err)
			}
			if strings.Contains(shellRequest(t, server, analyze, "alice-test", "{}", server.URL, 200), "agent-only") {
				t.Fatal("remote file present in local report")
			}
			if err := os.WriteFile(filepath.Join(remote, "agent-only", "copy.txt"), []byte("sample data"), 0600); err != nil {
				t.Fatal(err)
			}
			const check = `{"path":"agent-only","duplicates":"1"}`
			shellRequest(t, server, agentReport, "reader-test", check, server.URL, 403)
			result = shellRequest(t, server, agentReport, "alice-test", check, server.URL, 200)
			if err := json.Unmarshal([]byte(result), &report); err != nil || report.Duplicates == nil || report.Duplicates.Count != 1 || report.Duplicates.Extra != 11 || strings.Contains(result, "sample data") {
				t.Fatalf("remote duplicate check: %s, %v", result, err)
			}
			url := "/api/v1/files/mkdir?node=agent-1"
			// A desktop launched from a remote directory must keep that Agent
			// throughout list, creation and restore, even on a name collision.
			backup := func(action, args string) string {
				return shellRequest(t, server, "/api/v1/files/backup-"+action+"?node=agent-1", "alice-test", args, server.URL, 200)
			}
			var item hostfiles.Backup
			raw := backup("create", `{"path":"agent-only"}`)
			if json.Unmarshal([]byte(raw), &item) != nil || item.ID == "" || item.Size == 0 || !strings.Contains(backup("list", "{}"), item.ID) {
				t.Fatalf("missing remote backup: %s", raw)
			}
			var restored struct{ Path string }
			raw = backup("restore", `{"id":"`+item.ID+`"}`)
			if json.Unmarshal([]byte(raw), &restored) != nil || restored.Path == "" || restored.Path == "agent-only" {
				t.Fatalf("missing restored copy: %s", raw)
			}
			if data, err := os.ReadFile(filepath.Join(remote, restored.Path, "media.mkv")); err != nil || string(data) != "sample data" {
				t.Fatalf("bad restored file: %v", err)
			}
			if entries, err := os.ReadDir(local); err != nil || len(entries) != 0 {
				t.Fatalf("remote backup touched Hub directory: %v %v", entries, err)
			}

			body := `{"path":"reports"}`
			for _, token := range []string{"shared", "reader-test"} {
				shellRequest(t, server, url, token, body, server.URL, 403)
			}
			shellRequest(t, server, url, "alice-test", body, "", 403)
			shellRequest(t, server, url, "alice-test", body, server.URL, 200)
			if _, err := os.Stat(filepath.Join(remote, "reports")); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(local, "reports")); !os.IsNotExist(err) {
				t.Fatal("operation reached hub directory")
			}
			shellRequest(t, server, "/api/v1/files/list?node=agent-1", "alice-test", `{"path":".."}`, server.URL, 400)
		})
	}
}

func TestFileDiagnosticHistory(t *testing.T) {
	dir := t.TempDir()
	journal, err := audit.Open(dir, 100)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(journal.Close)
	srv, _ := newHub(t, Options{Files: &hostfiles.Store{Dir: t.TempDir()}, Audit: journal,
		Users: []User{{Name: "alice", Token: "alice-test", Role: RoleAdmin}, {Name: "bob", Token: "bob-test", Role: RoleAdmin}, {Name: "viewer", Token: "read-test", Role: RoleViewer}}})
	const path = "/api/v1/files/diagnose"
	const history = "/api/v1/files/diagnostic-history"
	run := func(url, who, body string, code int) string {
		return shellRequest(t, srv, url, who, body, srv.URL, code)
	}
	for _, token := range []string{"alice-test", "bob-test"} {
		run("/api/v1/plugins/cloud-desktop", token, `{"enabled":true}`, 200)
	}
	run(path, "alice-test", `{"mode":"directory"}`, 200)
	run(path+"?node=unregistered", "alice-test", `{"mode":"transfer"}`, 409)
	run(path, "bob-test", `{"mode":"connection"}`, 200)
	run(path, "read-test", `{"mode":"transfer"}`, 403)
	run(history, "read-test", "{}", 403)
	var got struct{ Entries []audit.Entry }
	if err := json.Unmarshal([]byte(run(history, "alice-test", "{}", 200)), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Entries) != 2 || got.Entries[0].Target != "unregistered" || got.Entries[0].Status != 409 || !strings.Contains(got.Entries[0].Note, "接入的 Hub") || !strings.Contains(got.Entries[1].Note, "目录可读取") {
		t.Fatalf("history: %+v", got)
	}
	// Open a new reader on the persisted journal, independently of the in-memory ring.
	reader, err := audit.Open(dir, 100)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if entries := reader.QueryFiltered(0, 50, audit.Filter{User: "alice", Path: path}); len(entries) != 2 || entries[1].Target != "local" {
		t.Fatalf("persisted history: %+v", entries)
	}
	for _, target := range []struct{ query, label string }{{"", "local"}, {"?node=sample-agent", "sample-agent"}} {
		run(path+target.query, "alice-test", `{"mode":"path","path":"private-reports/"}`, 400)
		body := run(history+"?failed=1&target="+target.label, "alice-test", "{}", 200)
		var filtered struct{ Entries []audit.Entry }
		if err := json.Unmarshal([]byte(body), &filtered); err != nil {
			t.Fatal(err)
		}
		if len(filtered.Entries) != 1 || filtered.Entries[0].Target != target.label || filtered.Entries[0].Status != 400 ||
			filtered.Entries[0].Note != "path · 请输入管理根目录内的相对路径" || strings.Contains(body, "private-reports") {
			t.Errorf("invalid path diagnostic for %s: %s", target.label, body)
		}
	}
}

func TestFileHistoryFiltersBeforeLimit(t *testing.T) {
	journal, err := audit.Open("", 200)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(journal.Close)
	srv, _ := newHub(t, Options{Audit: journal, Users: []User{{Name: "alice", Token: "alice-test", Role: RoleAdmin}}})
	shellRequest(t, srv, "/api/v1/plugins/cloud-desktop", "alice-test", `{"enabled":true}`, srv.URL, 200)
	const route = "/api/v1/files/diagnose"
	appendEntry := func(user, path, target string, status int) {
		journal.Append(audit.Entry{TS: 1, User: user, Path: path, Target: target, Status: status})
	}
	appendEntry("alice", route, "offline-agent", 409)
	appendEntry("bob", route, "offline-agent", 400)
	appendEntry("alice", "/api/v1/files/list", "offline-agent", 400)
	for i := 0; i < 55; i++ {
		appendEntry("alice", route, "offline-agent", 200)
		appendEntry("alice", route, "local", 400)
	}
	for _, tc := range []struct {
		query         string
		count, status int
	}{
		{"", 50, 400}, {"?target=offline-agent", 50, 200},
		{"?failed=1", 50, 400}, {"?target=offline-agent&failed=1&user=bob", 1, 409},
		{"?target=absent", 0, 0},
	} {
		body := shellRequest(t, srv, "/api/v1/files/diagnostic-history"+tc.query, "alice-test", "{}", srv.URL, 200)
		var got struct{ Entries []audit.Entry }
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			t.Fatal(err)
		}
		if len(got.Entries) != tc.count || (tc.count > 0 && got.Entries[0].Status != tc.status) {
			t.Fatalf("%q: unexpected results: %+v", tc.query, got.Entries)
		}
	}
}

func TestCloudDesktopPersonalOptIn(t *testing.T) {
	opt := Options{OperationsDir: t.TempDir(), Files: &hostfiles.Store{Dir: t.TempDir()}, Token: "shared",
		Users: []User{{Name: "alice", Token: "alice-test", Role: RoleAdmin}, {Name: "bob", Token: "bob-test", Role: RoleAdmin}, {Name: "viewer", Token: "read-test", Role: RoleViewer}}}
	srv, _ := newHub(t, opt)
	const toggle = "/api/v1/plugins/cloud-desktop"
	const list = "/api/v1/files/list"
	const body = `{"path":"."}`
	const on = `{"enabled":true}`
	for _, token := range []string{"read-test", "shared"} {
		shellRequest(t, srv, toggle, token, on, srv.URL, 403)
	}
	shellRequest(t, srv, toggle, "alice-test", on, "", 403)
	shellRequest(t, srv, toggle, "alice-test", "{}", srv.URL, 400)
	shellRequest(t, srv, list, "alice-test", body, srv.URL, 403)
	shellRequest(t, srv, toggle, "alice-test", on, srv.URL, 200)
	restored, _ := newHub(t, opt)
	shellRequest(t, restored, list, "alice-test", body, restored.URL, 200)
	shellRequest(t, restored, list, "bob-test", body, restored.URL, 403)
	shellRequest(t, restored, toggle, "alice-test", `{"enabled":false}`, restored.URL, 200)
	shellRequest(t, restored, list, "alice-test", body, restored.URL, 403)
}

func TestDisabledDesktopCanReleaseItsOwnStagedUpload(t *testing.T) {
	dir := t.TempDir()
	srv, _ := newHub(t, Options{Files: &hostfiles.Store{Dir: dir}, Users: []User{
		{Name: "alice", Token: "alice-test", Role: RoleAdmin}, {Name: "bob", Token: "bob-test", Role: RoleAdmin},
	}})
	post := func(token, route string, args any, code int) string {
		t.Helper()
		body, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		return shellRequest(t, srv, route, token, string(body), srv.URL, code)
	}
	const plugin = "/api/v1/plugins/cloud-desktop"
	const files = "/api/v1/files/"
	for _, who := range []string{"alice-test", "bob-test"} {
		post(who, plugin, map[string]bool{"enabled": true}, 200)
	}
	args := map[string]string{"path": "first.bin", "size": "700000", "cleanup_receipt": "1", "transfer_key": strings.Repeat("a", 64)}
	var start struct{ ID, Receipt string }
	if err := json.Unmarshal([]byte(post("alice-test", files+"upload-start", args, 200)), &start); err != nil || start.ID == "" || start.Receipt == "" {
		t.Fatal("missing upload receipt")
	}
	// A browser cannot opt an ordinary upload into Hub stage replacement.
	post("bob-test", files+"upload-start", args, 400)
	cancel := map[string]string{"path": "first.bin", "id": start.ID, "receipt": start.Receipt}
	post("alice-test", plugin, map[string]bool{"enabled": false}, 200)
	post("alice-test", files+"upload-finish", cancel, 403)
	post("bob-test", files+"upload-cancel", cancel, 403)
	post("alice-test", files+"upload-cancel?node=other", cancel, 403)
	post("alice-test", files+"upload-cancel", map[string]string{"path": "other.bin", "id": start.ID, "receipt": start.Receipt}, 403)
	post("alice-test", files+"upload-cancel", map[string]string{"path": "first.bin", "id": start.ID}, 403)
	post("alice-test", files+"upload-cancel", cancel, 200)
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("staged file not cleaned up")
	}
	delete(args, "cleanup_receipt")
	var legacyID string
	if err := json.Unmarshal([]byte(post("bob-test", files+"upload-start", args, 200)), &legacyID); err != nil || legacyID == "" {
		t.Fatal("legacy upload start did not return an ID")
	}
	// A delayed duplicate cancellation for Alice's finished task cannot release Bob's slot.
	post("alice-test", files+"upload-cancel", cancel, 400)
	post("bob-test", files+"upload-cancel", map[string]string{"path": "first.bin", "id": legacyID}, 200)
}
