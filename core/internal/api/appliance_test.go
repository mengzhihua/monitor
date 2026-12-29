package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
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
		resourceReadings
		OS string `json:"os"`
	}
	if code != 200 || json.Unmarshal([]byte(body), &resources) != nil || resources.Hardware.CPUModel != "local fixture" ||
		resources.CapturedAt == 0 || resources.OS != reg.Host.OS || resources.UpdateEvery != reg.Host.UpdateEvery ||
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

func TestResourceReadingsDeviceRates(t *testing.T) {
	const path = "/api/v1/resource-monitor/live"
	s, _ := aiTestServer(t, Options{Token: "shared", Users: []User{
		{Name: "alice", Token: "alice-admin", Role: RoleAdmin},
		{Name: "reader", Token: "reader-fixture", Role: RoleViewer},
	}})
	viewRequest(t, s, "GET", path+"?io=both", "", "", 401)
	viewRequest(t, s, "GET", path+"?io=both", "shared", "", 403)
	viewRequest(t, s, "GET", path+"?io=both", "reader-fixture", "", 403)
	viewRequest(t, s, "GET", path+"?io=both&node=remote", "alice-admin", "", 400)
	viewRequest(t, s, "GET", path+"?io=processes", "alice-admin", "", 400)
	read := func(query string, count int) registry.Readings {
		t.Helper()
		w := viewRequest(t, s, "GET", path+query, "alice-admin", "", 200)
		var got resourceReadings
		if json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Readings) != count ||
			w.Header().Get("Cache-Control") != "no-store" || (count > 0 && got.UpdateEvery != 1) {
			t.Fatalf("%s: %s", query, w.Body)
		}
		return got.Readings
	}
	now := time.Now().Unix()
	for _, device := range []struct{ name, plugin, units string }{
		{"sda", "system", "KiB/s"}, {"other", "external", "KiB/s"}, {"wrong", "system", "B/s"},
	} {
		id := "disk." + device.name
		s.reg.AddChart(&registry.Chart{ID: id, Plugin: device.plugin, Module: "disk", Family: device.name,
			Context: "disk.io", Units: device.units, Dimensions: []*registry.Dimension{
				{ID: "reads", Algorithm: registry.Incremental, Divisor: 1024},
				{ID: "writes", Algorithm: registry.Incremental, Multiplier: -1, Divisor: 1024},
			}})
		if err := s.reg.Collect(id, time.Unix(now-3, 0), map[string]float64{"reads": 100, "writes": 100}); err != nil {
			t.Fatal(err)
		}
		if s.reg.HasResourceRate(id) != (device.name == "sda") {
			t.Fatalf("incorrect rate capability for %s", id)
		}
	}
	s.reg.AddChart(&registry.Chart{ID: "net.en0", Plugin: "system", Module: "net", Family: "en0",
		Context: "net.net", Units: "kilobits/s", UpdateEvery: 30,
		Dimensions: []*registry.Dimension{{ID: "received"}, {ID: "sent"}}})
	if err := s.reg.Ingest("net.en0", now-40, map[string]float64{"received": 8, "sent": -16}); err != nil {
		t.Fatal(err)
	}
	read("", 0)
	if d := read("?io=disk", 1)["disk.sda"]; d.At == 0 || d.Values != nil || d.Stale {
		t.Fatalf("first counter baseline became a rate: %+v", d)
	}
	if n := read("?io=net", 1)["net.en0"]; n.Stale || n.UpdateEvery != 30 || n.Values["sent"] != -16 {
		t.Fatalf("incorrect network reading: %+v", n)
	}
	if err := s.reg.Collect("disk.sda", time.Unix(now-1, 0), map[string]float64{"reads": 2148, "writes": 4196}); err != nil {
		t.Fatal(err)
	}
	if d := read("?io=both", 2)["disk.sda"]; d.Values["reads"] != 1 || d.Values["writes"] != -2 {
		t.Fatalf("unexpected disk rates: %+v", d)
	}
	if err := s.reg.Collect("disk.sda", time.Unix(now, 0), map[string]float64{"reads": 2148, "writes": 0}); err != nil {
		t.Fatal(err)
	}
	reset := read("?io=disk", 1)["disk.sda"].Values
	if v, ok := reset["reads"]; !ok || v != 0 || len(reset) != 1 {
		t.Fatalf("lost zero or reused write rate after reset: %+v", reset)
	}
	later, _ := s.reg.ResourceReadings(now+16, true, false)
	if d := later["disk.sda"]; !d.Stale || d.Values != nil {
		t.Fatalf("stale rate: %+v", d)
	}
	s.reg.RemoveChart("disk.sda")
	if got := s.resourceReadings("disk"); got.UpdateEvery != 0 || got.Readings != nil {
		t.Fatalf("removed collector still polling: %+v", got)
	}
	if len(s.reg.HardwareReadings(now, true)) != 0 {
		t.Fatal("device readings leaked into node lists")
	}
}

func TestResourceReadingsLocalScopeAndFreshness(t *testing.T) {
	const path = "/api/v1/resource-monitor/live"
	s, _ := aiTestServer(t, Options{Users: []User{
		{Name: "alice", Token: "alice-admin", Role: RoleAdmin},
		{Name: "reader", Token: "reader-fixture", Role: RoleViewer},
	}})
	viewRequest(t, s, "GET", path, "", "", 401)
	viewRequest(t, s, "GET", path, "reader-fixture", "", 403)
	viewRequest(t, s, "GET", path+"?node=remote", "alice-admin", "", 400)
	empty := viewRequest(t, s, "GET", path, "alice-admin", "", 200)
	var disabled resourceReadings
	if json.Unmarshal(empty.Body.Bytes(), &disabled) != nil || disabled.UpdateEvery != 0 || disabled.Readings != nil {
		t.Fatalf("no collectors: %s", empty.Body)
	}
	now := time.Now().Unix()
	sample := func(id, dim string, every int, at int64, value float64) {
		t.Helper()
		s.reg.AddChart(&registry.Chart{ID: id, UpdateEvery: every, Dimensions: []*registry.Dimension{{ID: dim}}})
		if err := s.reg.Ingest(id, at, map[string]float64{dim: value}); err != nil {
			t.Fatal(err)
		}
	}
	s.reg.AddChart(&registry.Chart{ID: "system.cpu", Dimensions: []*registry.Dimension{{ID: "idle"}, {ID: "user"}}})
	if s.resourceReadings("").UpdateEvery != 1 {
		t.Fatal("a collector awaiting its first row must keep updating")
	}
	if err := s.reg.Ingest("system.cpu", now, map[string]float64{"idle": 83, "user": 17}); err != nil {
		t.Fatal(err)
	}
	sample("system.ram", "used", 1, now, 1536)
	sample(registry.FrequencyChart, "average", 60, now-30, 2720)
	sample(registry.TemperatureChart, "cpu", 1, now-60, 77)
	sample(registry.PowerChart, "system", 1, now+120, 19)
	sample(registry.CoreFrequencyChart, "cpu0", 1, now, 3100)
	w := viewRequest(t, s, "GET", path+"?node=local", "alice-admin", "", 200)
	var result resourceReadings
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	r := result.Readings
	if w.Header().Get("Cache-Control") != "no-store" || result.CapturedAt < now || result.UpdateEvery != 1 || len(r) != 5 ||
		len(r["system.cpu"].Values) != 1 || r["system.cpu"].Values["idle"] != 83 || r["system.ram"].Values["used"] != 1536 ||
		r[registry.FrequencyChart].Values["average"] != 2720 || r[registry.FrequencyChart].UpdateEvery != 60 {
		t.Fatalf("invalid live readings: %s", w.Body)
	}
	for _, id := range []string{registry.TemperatureChart, registry.PowerChart} {
		if !r[id].Stale || r[id].Values != nil {
			t.Errorf("unexpected reading for %s: %+v", id, r[id])
		}
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &fields); err != nil || len(fields) != 3 {
		t.Fatalf("unexpected inventory or process data in refresh: %s", w.Body)
	}
	if len(s.reg.HardwareReadings(now, true)) != 3 {
		t.Fatal("resource charts leaked into hardware inventory")
	}
	full := viewRequest(t, s, "GET", "/api/v1/resource-monitor", "alice-admin", "", 200)
	var snapshot struct {
		CPU float64 `json:"cpu_percent"`
	}
	if json.Unmarshal(full.Body.Bytes(), &snapshot) != nil || snapshot.CPU != 17 {
		t.Fatalf("snapshot did not reuse the current CPU sample: %v", snapshot.CPU)
	}
	if err := s.reg.Ingest("system.cpu", now+1, map[string]float64{"idle": 0, "user": 100}); err != nil {
		t.Fatal(err)
	}
	w = viewRequest(t, s, "GET", path, "alice-admin", "", 200)
	var next resourceReadings
	if err := json.Unmarshal(w.Body.Bytes(), &next); err != nil {
		t.Fatal(err)
	}
	if idle, ok := next.Readings["system.cpu"].Values["idle"]; !ok || idle != 0 {
		t.Fatalf("zero sample not preserved: %s", w.Body)
	}
	for i, row := range []map[string]float64{{"idle": 60}, {"idle": 0, "user": 0}} {
		if err := s.reg.Ingest("system.cpu", now+2+int64(i), row); err != nil {
			t.Fatal(err)
		}
		if got := s.resourceReadings("").Readings["system.cpu"]; got.Values != nil || got.Stale {
			t.Fatalf("incomplete CPU row reported a percentage: %+v", got)
		}
	}
}

func TestContainerDesktopLinks(t *testing.T) {
	dir, err := os.MkdirTemp("", "c")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "d.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	engine := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/version":
			_, _ = w.Write([]byte("{}"))
		case "/containers/json":
			_ = json.NewEncoder(w).Encode([]map[string]any{{
				"Id": "123456789abc", "Names": []string{"/test"},
				"Mounts": []map[string]any{
					{"Type": "bind", "Source": filepath.Join(root, "inside", "data"), "Destination": "/data"},
					{"Type": "bind", "Source": filepath.Join(root+"-private", "outside"), "Destination": "/logs"},
					{"Type": "volume", "Source": filepath.Join(root, "volume-only"), "Destination": "/vol"},
					{"Type": "bind", "Source": filepath.Join(root, ".monitor-backups"), "Destination": "/archive"},
				},
			}})
		case "/containers/123456789abc/start", "/containers/123456789abc/stop", "/containers/123456789abc/restart":
			if r.Method != http.MethodPost {
				t.Errorf("unexpected engine method: %s", r.Method)
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	})}
	go engine.Serve(listener)
	t.Cleanup(func() { _ = engine.Close() })
	s, _ := aiTestServer(t, Options{
		OperationsDir: t.TempDir(), ContainerSockets: []string{socket}, Files: &hostfiles.Store{Dir: root},
		Users: []User{{Name: "alice", Token: "alice-admin", Role: RoleAdmin}, {Name: "bob", Token: "bob-admin", Role: RoleAdmin}, {Name: "reader", Token: "reader-fixture", Role: RoleViewer}},
	})
	check := func(base, token, suffix string, status int, link bool) {
		t.Helper()
		body := fileRequest(t, s, base, "", token, "/api/v1/containers"+suffix, "", status)
		if strings.Contains(body, "outside") || strings.Contains(body, "volume-only") ||
			strings.Contains(body, ".monitor-backups") || strings.Contains(body, "Source") ||
			strings.Count(body, "file_path") > 1 || strings.Contains(body, "file_path") != link ||
			strings.Contains(body, "inside/data") != link || (status == 200 && !strings.Contains(body, "/data")) {
			t.Fatalf("container list: %s", body)
		}
	}
	const target = "/api/v1/containers/123456789abc/"
	fileRequest(t, s, fileTLS, fileTLS, "reader-fixture", target+"stop", "{}", 403)
	fileRequest(t, s, fileTLS, fileTLS, "alice-admin", target+"stop?node=remote", "{}", 400)
	for _, action := range []string{"start", "stop", "restart"} {
		fileRequest(t, s, fileTLS, fileTLS, "alice-admin", target+action, "{}", 200)
	}
	check(fileTLS, "reader-fixture", "", 403, false)
	check(fileTLS, "alice-admin", "", 200, false)
	fileRequest(t, s, fileTLS, fileTLS, "alice-admin", filePlugin, desktopOn, 200)
	check(fileTLS, "alice-admin", "", 200, true)
	check(fileTLS, "bob-admin", "", 200, false)
	check(fileTLS, "alice-admin", "?node=remote", 400, false)
	check(fileTLS, "alice-admin", "?token=", 200, false)
	check(fileHTTP, "alice-admin", "", 200, false)
	fileRequest(t, s, fileHTTP, fileHTTP, "alice-admin", filePlugin, desktopHTTPOn, 200)
	check(fileHTTP, "alice-admin", "", 200, true)
	fileRequest(t, s, fileHTTP, fileHTTP, "alice-admin", filePlugin, desktopOff, 200)
	check(fileHTTP, "alice-admin", "", 200, false)
	check(fileTLS, "alice-admin", "", 200, false)
}
