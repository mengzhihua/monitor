package ups

import "testing"

func TestInspectReturnsSlices(t *testing.T) {
	snap := Inspect()
	if snap.Supplies == nil || snap.UPS == nil {
		t.Fatalf("nil slices: %+v", snap)
	}
}

func TestParseUPSCAndAPCAccess(t *testing.T) {
	nut := parseUPSC("ups", "ups.status: OL\nbattery.charge: 100\nbattery.runtime: 1800\nups.load: 12\n")
	if nut.Status != "OL" || nut.Charge != "100" || nut.Runtime != "1800" || nut.Load != "12" {
		t.Fatalf("nut: %+v", nut)
	}
	apc := parseAPCAccess("UPSNAME  : rack\nSTATUS   : ONLINE\nBCHARGE  : 99.0 Percent\nTIMELEFT : 24.0 Minutes\nLOADPCT  : 10.0 Percent\n")
	if apc.Name != "rack" || apc.Status != "ONLINE" || apc.Charge == "" || apc.Runtime == "" {
		t.Fatalf("apc: %+v", apc)
	}
}
