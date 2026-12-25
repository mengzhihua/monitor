package resmon

import "testing"

func TestInspectHasMemoryAndProcesses(t *testing.T) {
	snap := Inspect()
	if snap.MemoryTotal == 0 || snap.Processes == nil || snap.Disks == nil || snap.Networks == nil {
		t.Fatalf("incomplete resource snapshot: %+v", snap)
	}
}
