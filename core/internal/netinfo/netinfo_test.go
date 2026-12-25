package netinfo

import "testing"

func TestInspectListsInterfaces(t *testing.T) {
	snap := Inspect()
	if snap.Interfaces == nil || snap.DNS == nil {
		t.Fatal("nil slices")
	}
	if len(snap.Interfaces) == 0 {
		t.Fatal("expected at least one interface")
	}
}
