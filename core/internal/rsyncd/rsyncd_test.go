package rsyncd

import "testing"

func TestParseModules(t *testing.T) {
	modules := parse("uid = nobody\n[backup]\npath = /data/backup\nread only = yes\n")
	if len(modules) != 1 || modules[0].Name != "backup" || modules[0].Path != "/data/backup" {
		t.Fatalf("modules: %+v", modules)
	}
}

func TestInspectReturnsSlice(t *testing.T) {
	if Inspect().Modules == nil {
		t.Fatal("nil modules")
	}
}
