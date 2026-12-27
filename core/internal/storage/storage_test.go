package storage

import (
	"context"
	"testing"
)

func TestInspectReturnsVolumes(t *testing.T) {
	snap := Inspect(context.Background())
	if snap.Volumes == nil || snap.Disks == nil || snap.Arrays == nil {
		t.Fatal("nil slices")
	}
	if len(snap.Volumes) == 0 {
		t.Fatal("expected at least one mounted volume")
	}
	for _, v := range snap.Volumes {
		if virtualMount(v.FSType) {
			t.Fatal("system pseudo-volume in capacity inventory")
		}
	}
	if !virtualMount("devfs") || !virtualMount("autofs") || virtualMount("apfs") || virtualMount("overlay") || virtualMount("btrfs") {
		t.Fatal("incorrect pseudo-filesystem filter")
	}
}
