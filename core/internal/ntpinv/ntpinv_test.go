package ntpinv

import "testing"

func TestParseChrony(t *testing.T) {
	servers, allow := parseChrony("pool pool.ntp.org iburst\nallow 192.168.1.0/24\n")
	if len(servers) != 1 || servers[0] != "pool.ntp.org" || len(allow) != 1 || allow[0] != "192.168.1.0/24" {
		t.Fatalf("chrony: %v %v", servers, allow)
	}
}

func TestInspectReturnsSlices(t *testing.T) {
	snap := Inspect()
	if snap.Servers == nil || snap.Allow == nil {
		t.Fatal("nil slices")
	}
}
