package resmon

import (
	"context"
	"testing"
)

func TestInspectHasMemoryAndProcesses(t *testing.T) {
	snap := Inspect(t.Context(), nil)
	if snap.MemoryTotal == 0 || snap.Processes == nil || snap.Disks == nil || snap.Networks == nil {
		t.Fatal("incomplete resource snapshot")
	}
	if len(snap.Processes) > 20 {
		t.Fatal("unbounded process list")
	}
	for i := 1; i < len(snap.Processes); i++ {
		prev, next := snap.Processes[i-1], snap.Processes[i]
		if prev.CPU < next.CPU || prev.CPU == next.CPU && prev.Memory < next.Memory {
			t.Fatal("processes not ordered by CPU then RSS")
		}
	}
}

func TestInspectCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := Inspect(ctx, nil); got.MemoryTotal != 0 || len(got.Processes)+len(got.Disks)+len(got.Networks) != 0 {
		t.Fatal("abandoned request still scanned the host")
	}
}
