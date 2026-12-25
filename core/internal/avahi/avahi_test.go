package avahi

import "testing"

func TestInspectReturnsSlice(t *testing.T) {
	if Inspect().Services == nil {
		t.Fatal("nil services")
	}
}
