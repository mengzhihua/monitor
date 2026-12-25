package advisor

import "testing"

func TestInspectReturnsChecks(t *testing.T) {
	snap := Inspect()
	if snap.Listeners == nil || len(snap.Checks) != 2 {
		t.Fatalf("snapshot: %+v", snap)
	}
}

func TestParseHexAddrIPv4(t *testing.T) {
	addr, port, ok := parseHexAddr("0100007F:0016", false)
	if !ok || addr != "127.0.0.1" || port != 22 {
		t.Fatalf("parsed %s %d %v", addr, port, ok)
	}
}
