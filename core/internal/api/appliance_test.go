package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mengzhihua/monitor/core/internal/hostfiles"
	"github.com/mengzhihua/monitor/core/internal/plugins"
	"github.com/mengzhihua/monitor/core/internal/registry"
)

func TestPluginInstallUninstallAndUIAuthorization(t *testing.T) {
	dir := t.TempDir()
	reg := registry.New(&registry.Host{ID: "id", Hostname: "test", OS: "linux", UpdateEvery: 1}, nil)
	manager := plugins.New(reg, nil, plugins.Options{Dir: dir})
	ctxDone := make(chan struct{})
	go func() { manager.Run(t.Context()); close(ctxDone) }()
	t.Cleanup(func() { <-ctxDone })
	for i := 0; i < 50 && !manager.Catalog().Running; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	ts, _ := newTestServer(t, Options{
		Plugins: manager,
		Users: []User{
			{Name: "alice", Token: "alice-admin", Role: RoleAdmin},
			{Name: "reader", Token: "reader-fixture", Role: RoleViewer},
		},
		Token: "shared-admin",
	})
	archive := pluginZip(t)
	if code, _ := pluginUpload(t, ts.URL+"/api/v1/plugins/install", "reader-fixture", archive); code != http.StatusForbidden {
		t.Fatalf("viewer install: %d", code)
	}
	if code, _ := pluginUpload(t, ts.URL+"/api/v1/plugins/install", "shared-admin", archive); code != http.StatusForbidden {
		t.Fatalf("shared admin install: %d", code)
	}
	if code, _ := pluginUpload(t, ts.URL+"/api/v1/plugins/install?node=remote", "alice-admin", archive); code != http.StatusBadRequest {
		t.Fatalf("remote install: %d", code)
	}
	code, body := pluginUpload(t, ts.URL+"/api/v1/plugins/install", "alice-admin", archive)
	if code != http.StatusOK {
		t.Fatalf("install: %d %s", code, body)
	}
	var catalog plugins.Catalog
	if json.Unmarshal([]byte(body), &catalog) != nil || len(catalog.Plugins) != 1 || catalog.Plugins[0].Name != "panel" {
		t.Fatalf("install catalog: %s", body)
	}
	if code, body := pluginRequest(t, ts.URL+"/api/v1/plugins/panel/ui/index.html", "reader-fixture", ""); code != http.StatusForbidden {
		t.Fatalf("viewer ui: %d %s", code, body)
	}
	if code, body := pluginRequest(t, ts.URL+"/api/v1/plugins/panel/ui/index.html", "alice-admin", ""); code != http.StatusOK || body == "" {
		t.Fatalf("admin ui: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/plugins/actions", "alice-admin", `{"name":"panel","action":"uninstall","if_revision":`+revisionJSON(catalog.Revision)+`}`)
	if code != http.StatusOK {
		t.Fatalf("uninstall: %d %s", code, body)
	}
	if _, err := os.Stat(filepath.Join(dir, "panel")); !os.IsNotExist(err) {
		t.Fatal("uninstall left package directory")
	}
}

func TestBackupSchedulerAndContainersAPI(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "docs"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "a.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	ts, reg := newTestServer(t, Options{
		Files:            &hostfiles.Store{Dir: root},
		FileRoot:         root,
		DataDir:          t.TempDir(),
		ContainerSockets: []string{filepath.Join(t.TempDir(), "missing.sock")},
		Commands:         []Command{{Name: "echo-ok", Argv: []string{"/bin/echo", "ok"}}},
		Users:            []User{{Name: "alice", Token: "alice-admin", Role: RoleAdmin}, {Name: "reader", Token: "reader-fixture", Role: RoleViewer}},
		OperationsDir:    t.TempDir(),
	})
	enableDesktop(t, ts.URL, "alice-admin")
	if code, _ := pluginRequest(t, ts.URL+"/api/v1/containers", "reader-fixture", ""); code != http.StatusForbidden {
		t.Fatalf("viewer containers: %d", code)
	}
	code, body := pluginRequest(t, ts.URL+"/api/v1/containers", "alice-admin", "")
	var containers struct {
		Available bool   `json:"available"`
		Reason    string `json:"reason"`
	}
	if code != 200 || json.Unmarshal([]byte(body), &containers) != nil || containers.Available || containers.Reason == "" {
		t.Fatalf("unavailable containers: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/scheduler/jobs", "alice-admin", `{"name":"bad","interval":10,"enabled":true,"action":{"kind":"command","name":"rm-rf"}}`)
	if code != http.StatusForbidden {
		t.Fatalf("unknown command: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/scheduler/jobs", "alice-admin", `{"name":"echo","interval":30,"enabled":true,"action":{"kind":"command","name":"echo-ok"}}`)
	if code != 200 {
		t.Fatalf("create job: %d %s", code, body)
	}
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/files/backup-create", bytes.NewReader([]byte(`{"path":"docs"}`)))
	req.Header.Set("Authorization", "Bearer alice-admin")
	req.Header.Set("Origin", ts.URL)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("backup: %d %s", resp.StatusCode, b)
	}
	if code, _ := pluginRequest(t, ts.URL+"/api/v1/storage", "reader-fixture", ""); code != http.StatusForbidden {
		t.Fatalf("viewer storage: %d", code)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/storage?node=remote", "alice-admin", "")
	if code != http.StatusBadRequest {
		t.Fatalf("remote storage: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/storage", "alice-admin", "")
	var storage struct {
		History struct {
			Tiers []struct {
				Tier int `json:"tier"`
			} `json:"tiers"`
			Persistence struct {
				WALBytes int64 `json:"wal_bytes"`
			} `json:"persistence"`
		} `json:"history"`
		Volumes []struct {
			Mount string `json:"mount"`
		} `json:"volumes"`
	}
	if code != 200 || json.Unmarshal([]byte(body), &storage) != nil || len(storage.Volumes) == 0 {
		t.Fatalf("storage: %d %s", code, body)
	}
	if len(storage.History.Tiers) != 3 || storage.History.Tiers[0].Tier != 0 || storage.History.Persistence.WALBytes < 5 {
		t.Fatal("local inventory lacks history storage totals")
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/shares", "alice-admin", "")
	var shares struct {
		FileRoot string `json:"file_root"`
		Services []struct {
			Name string `json:"name"`
		} `json:"services"`
		Users []struct {
			Name string `json:"name"`
		} `json:"users"`
	}
	if code != 200 || json.Unmarshal([]byte(body), &shares) != nil || shares.FileRoot != root || len(shares.Services) != 4 {
		t.Fatalf("shares: %d %s", code, body)
	}
	if code, _ := pluginRequest(t, ts.URL+"/api/v1/network", "reader-fixture", ""); code != http.StatusForbidden {
		t.Fatalf("viewer network: %d", code)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/network", "alice-admin", "")
	var network struct {
		Interfaces []struct {
			Name string `json:"name"`
		} `json:"interfaces"`
	}
	if code != 200 || json.Unmarshal([]byte(body), &network) != nil || len(network.Interfaces) == 0 {
		t.Fatalf("network: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/advisor", "alice-admin", "")
	var advisor struct {
		Checks []struct {
			Name string `json:"name"`
		} `json:"checks"`
	}
	if code != 200 || json.Unmarshal([]byte(body), &advisor) != nil || len(advisor.Checks) != 2 {
		t.Fatalf("advisor: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/downloads", "alice-admin", `{"url":"file:///etc/passwd","path":"x"}`)
	if code != http.StatusBadRequest {
		t.Fatalf("file download: %d %s", code, body)
	}
	if err := os.WriteFile(filepath.Join(root, "shot.jpg"), []byte("jpeg"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/library?kind=photo", "alice-admin", "")
	var library struct {
		Items []struct {
			Path string `json:"path"`
		} `json:"items"`
	}
	if code != 200 || json.Unmarshal([]byte(body), &library) != nil || len(library.Items) != 1 || library.Items[0].Path != "shot.jpg" {
		t.Fatalf("library: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/usb", "alice-admin", "")
	if code != 200 {
		t.Fatalf("usb: %d %s", code, body)
	}
	contentReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/library/content?path=shot.jpg", nil)
	contentReq.Header.Set("Authorization", "Bearer alice-admin")
	contentResp, err := http.DefaultClient.Do(contentReq)
	if err != nil {
		t.Fatal(err)
	}
	defer contentResp.Body.Close()
	payload, _ := io.ReadAll(contentResp.Body)
	if contentResp.StatusCode != 200 || string(payload) != "jpeg" {
		t.Fatalf("library content: %d %s", contentResp.StatusCode, payload)
	}
	if code, _ := pluginRequest(t, ts.URL+"/api/v1/library?kind=photo&node=remote", "alice-admin", ""); code != http.StatusBadRequest {
		t.Fatalf("remote library: %d", code)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/info-center", "alice-admin", "")
	var info struct {
		Hostname string `json:"hostname"`
		Now      int64  `json:"now"`
	}
	if code != 200 || json.Unmarshal([]byte(body), &info) != nil || info.Hostname == "" || info.Now == 0 {
		t.Fatalf("info center: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/ups", "alice-admin", "")
	if code != 200 {
		t.Fatalf("ups: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/snapshots", "alice-admin", "")
	if code != 200 {
		t.Fatalf("snapshots: %d %s", code, body)
	}
	if code, _ := pluginRequest(t, ts.URL+"/api/v1/info-center?node=remote", "alice-admin", ""); code != http.StatusBadRequest {
		t.Fatalf("remote info center: %d", code)
	}
	reg.Host.Hardware = &registry.Hardware{CPUModel: "local fixture", MemoryType: "DDR5"}
	reg.AddChart(&registry.Chart{ID: registry.FrequencyChart, UpdateEvery: 60, Dimensions: []*registry.Dimension{{ID: "average"}}})
	if err := reg.Ingest(registry.FrequencyChart, time.Now().Unix(), map[string]float64{"average": 2712.5}); err != nil {
		t.Fatal(err)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/resource-monitor", "alice-admin", "")
	var resources struct {
		Hardware registry.Hardware `json:"hardware"`
		Readings registry.Readings `json:"readings"`
	}
	if code != 200 || json.Unmarshal([]byte(body), &resources) != nil || resources.Hardware.CPUModel != "local fixture" ||
		resources.Readings[registry.FrequencyChart].Values["average"] != 2712.5 {
		t.Fatalf("resource monitor: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/accounts", "alice-admin", "")
	if code != 200 {
		t.Fatalf("accounts: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/ddns", "alice-admin", "")
	if code != 200 {
		t.Fatalf("ddns: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/reverse-proxy", "alice-admin", "")
	if code != 200 {
		t.Fatalf("reverse proxy: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/iscsi", "alice-admin", "")
	if code != 200 {
		t.Fatalf("iscsi: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/firewall", "alice-admin", "")
	if code != 200 {
		t.Fatalf("firewall: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/snmp", "alice-admin", "")
	if code != 200 {
		t.Fatalf("snmp: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/rsync", "alice-admin", "")
	if code != 200 {
		t.Fatalf("rsync: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/vpn", "alice-admin", "")
	if code != 200 {
		t.Fatalf("vpn: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/dhcp", "alice-admin", "")
	if code != 200 {
		t.Fatalf("dhcp: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/dns-server", "alice-admin", "")
	if code != 200 {
		t.Fatalf("dns server: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/bonjour", "alice-admin", "")
	if code != 200 {
		t.Fatalf("bonjour: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/ldap", "alice-admin", "")
	if code != 200 {
		t.Fatalf("ldap: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/quotas", "alice-admin", "")
	if code != 200 {
		t.Fatalf("quotas: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/afp", "alice-admin", "")
	if code != 200 {
		t.Fatalf("afp: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/printers", "alice-admin", "")
	if code != 200 {
		t.Fatalf("printers: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/dlna", "alice-admin", "")
	if code != 200 {
		t.Fatalf("dlna: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/autoblock", "alice-admin", "")
	if code != 200 {
		t.Fatalf("autoblock: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/mail", "alice-admin", "")
	if code != 200 {
		t.Fatalf("mail: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/ntp-server", "alice-admin", "")
	if code != 200 {
		t.Fatalf("ntp server: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/syslog", "alice-admin", "")
	if code != 200 {
		t.Fatalf("syslog: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/ftp", "alice-admin", "")
	if code != 200 {
		t.Fatalf("ftp: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/radius", "alice-admin", "")
	if code != 200 {
		t.Fatalf("radius: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/tftp", "alice-admin", "")
	if code != 200 {
		t.Fatalf("tftp: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/webdav", "alice-admin", "")
	if code != 200 {
		t.Fatalf("webdav: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/ssh", "alice-admin", "")
	if code != 200 {
		t.Fatalf("ssh: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/telnet", "alice-admin", "")
	if code != 200 {
		t.Fatalf("telnet: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/antivirus", "alice-admin", "")
	if code != 200 {
		t.Fatalf("antivirus: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/certificates", "alice-admin", "")
	if code != 200 {
		t.Fatalf("certificates: %d %s", code, body)
	}
	code, body = pluginRequest(t, ts.URL+"/api/v1/lockout", "alice-admin", "")
	if code != 200 {
		t.Fatalf("lockout: %d %s", code, body)
	}
}

func pluginZip(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string]string{
		"plugin.json":   `{"api_version":1,"id":"panel","name":"Panel","version":"1.0.0","protocol":"plugins.d/v1","capabilities":["ui"],"ui":{"entry":"ui/index.html"}}`,
		"ui/index.html": "<!doctype html><title>panel</title>",
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func pluginUpload(t *testing.T, url, token string, archive []byte) (int, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("package", "panel.zip")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(archive); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, url, &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func revisionJSON(v uint64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func enableDesktop(t *testing.T, base, token string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, base+"/api/v1/plugins/cloud-desktop", bytes.NewReader([]byte(`{"enabled":true}`)))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Origin", base)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}
