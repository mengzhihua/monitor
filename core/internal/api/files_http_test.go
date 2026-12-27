package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mengzhihua/monitor/core/internal/audit"
	"github.com/mengzhihua/monitor/core/internal/hostfiles"
	"github.com/mengzhihua/monitor/core/internal/hostshell"
)

const (
	fileHTTP       = "http://monitor.test:19999"
	fileTLS        = "https://monitor.test"
	filePlugin     = "/api/v1/plugins/cloud-desktop"
	fileList       = "/api/v1/files/list"
	desktopOn      = `{"enabled":true}`
	desktopHTTPOn  = `{"enabled":true,"allow_http":true}`
	desktopHTTPOff = `{"enabled":true,"allow_http":false}`
	desktopOff     = `{"enabled":false}`
)

// Exercise the full HTTP middleware with a non-loopback peer. The fixture
// deliberately supplies no proxy headers that could be mistaken for TLS.
func fileRequest(t *testing.T, s *Server, base, origin, token, path, body string, want int) string {
	t.Helper()
	method := http.MethodPost
	if body == "" {
		method = http.MethodGet
	}
	req := httptest.NewRequest(method, base+path, strings.NewReader(body))
	req.RemoteAddr = "192.0.2.12:4567"
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	if w.Code != want {
		t.Fatalf("%s %s: status %d, want %d", method, path, w.Code, want)
	}
	return w.Body.String()
}

func TestCloudDesktopHTTPConsentAndRevocation(t *testing.T) {
	journal, err := audit.Open("", 100)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(journal.Close)
	root := t.TempDir()
	opt := Options{OperationsDir: t.TempDir(), Files: &hostfiles.Store{Dir: root}, Audit: journal, Token: "shared",
		Users: []User{{Name: "alice", Role: RoleAdmin, Token: "alice-fixture"}, {Name: "bob", Role: RoleAdmin, Token: "bob-fixture"},
			{Name: "reader", Role: RoleViewer, Token: "read-fixture"}, {Name: "ops", Role: RoleTroubleshooter, Token: "ops-fixture"}}}
	s, _ := aiTestServer(t, opt)
	post := func(base, path, body string, code int) string {
		t.Helper()
		return fileRequest(t, s, base, base, "alice-fixture", path, body, code)
	}
	platform := func(base string, enabled, allowed, required bool) {
		t.Helper()
		var got platformInfo
		body := post(base, "/api/v1/platform", "", 200)
		if json.Unmarshal([]byte(body), &got) != nil || got.CloudDesktopSettings == nil || got.Enabled != enabled || got.AllowHTTP != allowed || got.DesktopHTTPRequired != required {
			t.Fatalf("unexpected desktop state for %s: %s", base, body)
		}
	}
	platform(fileHTTP, false, false, true)
	platform(fileTLS, false, false, false)
	for _, token := range []string{"shared", "read-fixture", "ops-fixture"} {
		fileRequest(t, s, fileHTTP, fileHTTP, token, filePlugin, desktopHTTPOn, 403)
		meta := fileRequest(t, s, fileHTTP, fileHTTP, token, "/api/v1/platform", "", 200)
		if strings.Contains(meta, "cloud_desktop") {
			t.Fatal("private preference leaked")
		}
	}
	for _, origin := range []string{"", "null", fileTLS, "http://monitor.test:19998", fileHTTP + "/path", "http://other.test:19999"} {
		fileRequest(t, s, fileHTTP, origin, "alice-fixture", filePlugin, desktopHTTPOn, 403)
	}
	post(fileHTTP, filePlugin+"?token=not-accepted", desktopHTTPOn, 403)
	for _, body := range []string{`{"allow_http":true}`, `{"enabled":false,"allow_http":true}`, `{"enabled":true,"allow_http":"yes"}`, `{"enabled":true,"http":true}`, desktopHTTPOn + "{}"} {
		post(fileHTTP, filePlugin, body, 400)
	}
	for _, body := range []string{desktopOn, desktopOff, desktopHTTPOff, `{"enabled":true,"allow_http":null}`} {
		post(fileHTTP, filePlugin, body, 403)
	}
	platform(fileHTTP, false, false, true)
	const analyze = "/api/v1/files/analyze"
	post(fileTLS, analyze, "{}", 403)
	post(fileTLS, filePlugin, desktopOn, 200)
	post(fileHTTP, filePlugin, desktopOff, 403)
	platform(fileHTTP, true, false, true)
	post(fileTLS, fileList, `{"path":"."}`, 200)
	for _, route := range []string{fileList, analyze, "/api/v1/files/diagnose", "/api/v1/files/diagnostic-history", "/api/v1/files/mkdir", "/api/v1/files/read-chunk?node=remote"} {
		if !strings.Contains(post(fileHTTP, route, `{"path":"private"}`, 403), "HTTP") {
			t.Fatal("missing guidance")
		}
	}
	if _, err := os.Stat(filepath.Join(root, "private")); !os.IsNotExist(err) {
		t.Fatal("unapproved request touched host")
	}
	post(fileHTTP, filePlugin, desktopHTTPOn, 200)
	platform(fileHTTP, true, true, true)
	platform(fileTLS, true, true, false)
	post(fileHTTP, "/api/v1/files/mkdir", `{"path":"reports"}`, 200)
	post(fileHTTP, analyze, `{"path":"reports"}`, 200)
	post(fileHTTP, "/api/v1/files/diagnose", `{"mode":"directory"}`, 200)
	post(fileHTTP, "/api/v1/files/diagnostic-history", "{}", 200)
	post(fileHTTP, fileList+"?token=not-accepted", "{}", 403)
	for _, origin := range []string{"", "null", "http://other.test:19999", fileTLS} {
		fileRequest(t, s, fileHTTP, origin, "alice-fixture", fileList, "{}", 403)
		fileRequest(t, s, fileHTTP, origin, "alice-fixture", analyze, "{}", 403)
	}
	fileRequest(t, s, fileTLS, fileTLS, "bob-fixture", filePlugin, desktopOn, 200)
	for _, token := range []string{"shared", "read-fixture", "ops-fixture", "bob-fixture"} {
		fileRequest(t, s, fileHTTP, fileHTTP, token, fileList, "{}", 403)
	}
	post(fileHTTP, "/api/v1/shell/tickets", `{"target":"local"}`, 403)
	// Reopen from disk and revoke HTTP without taking the HTTPS desktop down.
	s, _ = aiTestServer(t, opt)
	platform(fileHTTP, true, true, true)
	if !strings.Contains(post(fileHTTP, fileList, `{"path":"."}`, 200), "reports") {
		t.Fatal("expected directory missing")
	}
	post(fileHTTP, filePlugin, desktopHTTPOff, 200)
	platform(fileHTTP, true, false, true)
	post(fileHTTP, analyze, "{}", 403)
	post(fileTLS, analyze, "{}", 200)
	post(fileHTTP, fileList, "{}", 403)
	post(fileTLS, fileList, `{"path":"."}`, 200)
	post(fileHTTP, filePlugin, desktopHTTPOn, 200)
	post(fileHTTP, filePlugin, desktopOff, 200)
	post(fileTLS, filePlugin, desktopOn, 200)
	platform(fileHTTP, true, false, true)
	post(fileHTTP, fileList, "{}", 403)
	notes := []string{}
	for _, entry := range journal.Query(0, 100, "alice") {
		if entry.Path == filePlugin && entry.Status == 200 && entry.Target == "cloud-desktop" {
			notes = append(notes, entry.Note)
		}
	}
	if !slices.Contains(notes, "enable-http") || !slices.Contains(notes, "disable-http") {
		t.Fatalf("missing consent audit %v", notes)
	}
}

func TestCloudDesktopHTTPKeepsProxyOrigin(t *testing.T) {
	s, _ := aiTestServer(t, Options{Files: &hostfiles.Store{Dir: t.TempDir()}, Users: []User{{Name: "admin", Role: RoleAdmin, Token: "admin-fixture"}},
		Shell: hostshell.Config{PublicOrigin: fileTLS}})
	fileRequest(t, s, fileHTTP, fileTLS, "admin-fixture", filePlugin, desktopOn, 200)
	fileRequest(t, s, fileHTTP, fileTLS, "admin-fixture", fileList, `{"path":"."}`, 200)
	fileRequest(t, s, fileHTTP, fileHTTP, "admin-fixture", filePlugin, desktopHTTPOn, 403)
	fileRequest(t, s, fileHTTP, fileHTTP, "admin-fixture", fileList, "{}", 403)
}

func TestCloudDesktopHTTPRequiresUnambiguousOriginAndActualPeer(t *testing.T) {
	s, _ := aiTestServer(t, Options{Files: &hostfiles.Store{Dir: t.TempDir()}, Users: []User{{Name: "admin", Role: RoleAdmin, Token: "admin-fixture"}}})
	fileRequest(t, s, fileTLS, fileTLS, "admin-fixture", filePlugin, desktopOn, 200)
	for _, tc := range []struct {
		base, path, body string
		duplicateOrigin  bool
	}{
		{fileHTTP, filePlugin, desktopHTTPOn, true},
		{fileHTTP, fileList, "{}", false},
		{"http://localhost:19999", fileList, "{}", false},
		{"http://127.0.0.1:19999", fileList, "{}", false},
	} {
		req := httptest.NewRequest(http.MethodPost, tc.base+tc.path, strings.NewReader(tc.body))
		req.RemoteAddr = "192.0.2.12:4567"
		req.Header.Set("Authorization", "Bearer admin-fixture")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", tc.base)
		if tc.duplicateOrigin {
			req.Header.Add("Origin", tc.base)
		}
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("X-Forwarded-For", "127.0.0.1")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("%s%s: status %d, want 403", tc.base, tc.path, w.Code)
		}
	}
}

func TestCloudDesktopHTTPUploadCleanup(t *testing.T) {
	dir := t.TempDir()
	s, _ := aiTestServer(t, Options{Files: &hostfiles.Store{Dir: dir}, Users: []User{{Name: "admin", Role: RoleAdmin, Token: "admin-fixture"}}})
	post := func(base, path, body string, code int) string {
		t.Helper()
		return fileRequest(t, s, base, base, "admin-fixture", path, body, code)
	}
	const cancel = "/api/v1/files/upload-cancel"
	for _, base := range []string{fileHTTP, fileTLS} {
		post(fileHTTP, filePlugin, desktopHTTPOn, 200)
		var task struct{ ID, Receipt string }
		resp := post(base, "/api/v1/files/upload-start", `{"path":"pending.bin","size":"700000","cleanup_receipt":"1"}`, 200)
		if json.Unmarshal([]byte(resp), &task) != nil || task.ID == "" || task.Receipt == "" {
			t.Fatal("missing upload receipt")
		}
		post(fileHTTP, filePlugin, desktopHTTPOff, 200)
		details := map[string]string{"path": "pending.bin", "id": task.ID}
		post(fileHTTP, cancel, aiJSON(t, details), 403)
		details["receipt"] = task.Receipt
		post(fileHTTP, "/api/v1/files/upload-finish", aiJSON(t, details), 403)
		if base == fileTLS {
			post(fileHTTP, cancel, aiJSON(t, details), 403)
		}
		post(base, cancel, aiJSON(t, details), 200)
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
			t.Fatal("staged file left after revocation")
		}
	}
}

func TestFileTrashSearchAndUsageRequireDesktopAdmin(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "docs"), 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "note.txt"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	s, _ := aiTestServer(t, Options{Files: &hostfiles.Store{Dir: dir}, Users: []User{
		{Name: "admin", Role: RoleAdmin, Token: "admin-fixture"},
		{Name: "reader", Role: RoleViewer, Token: "read-fixture"},
	}})
	fileRequest(t, s, fileTLS, fileTLS, "admin-fixture", filePlugin, desktopOn, 200)
	fileRequest(t, s, fileTLS, fileTLS, "read-fixture", "/api/v1/files/search", `{"path":".","query":"note"}`, 403)
	fileRequest(t, s, fileTLS, fileTLS, "admin-fixture", "/api/v1/files/delete", `{"path":"docs"}`, 200)
	listed := fileRequest(t, s, fileTLS, fileTLS, "admin-fixture", "/api/v1/files/trash-list", `{"path":"."}`, 200)
	if !strings.Contains(listed, `"original":"docs"`) {
		t.Fatalf("trash list: %s", listed)
	}
	found := fileRequest(t, s, fileTLS, fileTLS, "admin-fixture", "/api/v1/files/search", `{"path":".","query":"note"}`, 200)
	if strings.Contains(found, "note.txt") {
		t.Fatalf("trashed file still searchable: %s", found)
	}
	usage := fileRequest(t, s, fileTLS, fileTLS, "admin-fixture", "/api/v1/files/usage", `{"path":"."}`, 200)
	if !strings.Contains(usage, `"total":`) {
		t.Fatalf("usage: %s", usage)
	}
}
