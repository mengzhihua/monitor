package vpninv

import "testing"

func TestInspectReturnsSlice(t *testing.T) {
	if Inspect().Tunnels == nil {
		t.Fatal("nil tunnels")
	}
}
