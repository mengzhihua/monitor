package plugins

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
)

func uiPackageFixture(t *testing.T, dir, id string) {
	t.Helper()
	root := filepath.Join(dir, id)
	if err := os.MkdirAll(filepath.Join(root, "ui"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "ui", "index.html"), []byte("<!doctype html><title>ui</title>"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := map[string]any{
		"api_version": 1, "id": id, "name": "Panel", "version": "1.0.0", "protocol": ProtocolV1,
		"capabilities": []string{"ui"}, "ui": map[string]string{"entry": "ui/index.html"},
	}
	b, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "plugin.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func zipPlugin(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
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

func TestManifestUICapabilityAndTraversal(t *testing.T) {
	dir := t.TempDir()
	uiPackageFixture(t, dir, "panel")
	specs, diagnostics := DiscoverManifests(dir)
	if len(specs) != 1 || len(diagnostics) != 0 || specs[0].Command != "" || specs[0].Manifest.UI.Entry != "ui/index.html" {
		t.Fatalf("ui package: specs=%d diagnostics=%v command=%q", len(specs), diagnostics, specs[0].Command)
	}
	for name, edit := range map[string]func(map[string]any){
		"missing-entry": func(m map[string]any) { delete(m, "ui") },
		"parent":        func(m map[string]any) { m["ui"] = map[string]string{"entry": "../index.html"} },
		"absolute":      func(m map[string]any) { m["ui"] = map[string]string{"entry": "/ui/index.html"} },
		"outside-ui":    func(m map[string]any) { m["ui"] = map[string]string{"entry": "plugin.json"} },
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			uiPackageFixture(t, root, "panel")
			path := filepath.Join(root, "panel", "plugin.json")
			raw, _ := os.ReadFile(path)
			var manifest map[string]any
			if err := json.Unmarshal(raw, &manifest); err != nil {
				t.Fatal(err)
			}
			edit(manifest)
			b, _ := json.Marshal(manifest)
			if err := os.WriteFile(path, b, 0o600); err != nil {
				t.Fatal(err)
			}
			specs, diagnostics := DiscoverManifests(root)
			if len(specs) != 0 || len(diagnostics) != 1 {
				t.Fatalf("invalid ui package accepted: specs=%d diagnostics=%v", len(specs), diagnostics)
			}
		})
	}
}

func TestInstallUninstallAndServeUI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("posix zip modes")
	}
	dir := t.TempDir()
	m := New(newReg(&memSink{}), nil, Options{Dir: dir})
	runTestManager(t, m)
	archive := zipPlugin(t, map[string]string{
		"plugin.json":   `{"api_version":1,"id":"panel","name":"Panel","version":"1.0.0","protocol":"plugins.d/v1","capabilities":["ui"],"ui":{"entry":"ui/index.html"}}`,
		"ui/index.html": "<!doctype html><title>panel</title>",
	})
	catalog, err := m.Install(context.Background(), bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.Plugins) != 1 || catalog.Plugins[0].Name != "panel" {
		t.Fatalf("installed catalog: %+v", catalog.Plugins)
	}
	waitFor(t, func() bool { return statusNamed(m, "panel").State == StateRunning }, "ui package running")
	file, _, err := m.OpenUI("panel", "index.html")
	if err != nil {
		t.Fatal(err)
	}
	file.Close()
	if _, _, err := m.OpenUI("panel", "../plugin.json"); err == nil {
		t.Fatal("ui path escaped the package")
	}
	if _, err := m.Apply(context.Background(), ControlRequest{Name: "panel", Action: "uninstall", IfRevision: m.Catalog().Revision}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "panel")); !os.IsNotExist(err) {
		t.Fatal("uninstall left the package directory")
	}
	if statusNamed(m, "panel").Name != "" {
		t.Fatal("uninstalled plugin remained in the catalog")
	}
}

func TestUninstallStopsProcessAndKeepsHistory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell processes")
	}
	dir := t.TempDir()
	packageFixture(t, dir, "example", nil)
	if err := os.WriteFile(filepath.Join(dir, "example", "collector"), []byte("#!/bin/sh\nprintf 'CHART plugin.example.v\\nDIMENSION v\\nBEGIN plugin.example.v\\nSET v = 3\\nEND\\n'\nwhile :; do sleep 30; done\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	sink := &memSink{}
	m := New(newReg(sink), nil, Options{Dir: dir})
	runTestManager(t, m)
	waitFor(t, func() bool {
		return statusNamed(m, "example").State == StateRunning && statusNamed(m, "example").PID > 0
	}, "example running")
	waitFor(t, func() bool { sink.mu.Lock(); defer sink.mu.Unlock(); return len(sink.rows["plugin.example.v|v"]) >= 1 }, "sample")
	pid := statusNamed(m, "example").PID
	if _, err := m.Apply(context.Background(), ControlRequest{Name: "example", Action: "uninstall", IfRevision: m.Catalog().Revision}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "example")); !os.IsNotExist(err) {
		t.Fatal("package directory remained")
	}
	if processAlive(pid) {
		t.Fatal("plugin process still running after uninstall")
	}
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if len(sink.rows["plugin.example.v|v"]) < 1 {
		t.Fatal("uninstall removed metric history")
	}
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return proc.Signal(syscall.Signal(0)) == nil
}

func TestInstallRejectsTraversalAndBrokenManifest(t *testing.T) {
	dir := t.TempDir()
	m := New(newReg(&memSink{}), nil, Options{Dir: dir})
	runTestManager(t, m)
	for name, archive := range map[string][]byte{
		"traversal": zipPlugin(t, map[string]string{"../plugin.json": `{}`, "plugin.json": `{"api_version":1}`}),
		"broken":    zipPlugin(t, map[string]string{"plugin.json": `{`}),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := m.Install(context.Background(), bytes.NewReader(archive), int64(len(archive))); err == nil {
				t.Fatal("invalid archive installed")
			}
		})
	}
}
