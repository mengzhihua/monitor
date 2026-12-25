package snaps

import "testing"

func TestInspectReturnsSlice(t *testing.T) {
	if Inspect().Items == nil {
		t.Fatal("nil snapshots")
	}
}

func TestParseBtrfsAndZFS(t *testing.T) {
	items := parseBtrfs("/", "ID 256 gen 8 cgen 8 top level 5 otime 2026-12-25 10:00:00 path @snap/home\n")
	if len(items) != 1 || items[0].Name != "@snap/home" || items[0].Created != "2026-12-25 10:00:00" {
		t.Fatalf("btrfs: %+v", items)
	}
	zfs := parseZFS("tank/home@daily\tFri Dec 25 10:00 2026\n")
	if len(zfs) != 1 || zfs[0].Name != "tank/home@daily" || zfs[0].Kind != "zfs" {
		t.Fatalf("zfs: %+v", zfs)
	}
}
