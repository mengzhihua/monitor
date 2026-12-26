package wsdinv

import "testing"

func TestParseWSDReadsHostAndWorkgroup(t *testing.T) {
	snap := Snapshot{}
	parseWSD("hostname = NAS\nworkgroup = WORKGROUP\npassword = secret\n", &snap)
	if snap.Hostname != "NAS" || snap.Workgroup != "WORKGROUP" {
		t.Fatalf("wsd: %+v", snap)
	}
}

func TestParseWSDReadsDaemonArgs(t *testing.T) {
	snap := Snapshot{}
	parseWSD(`WSDD_PARAMS="-n DISKSTATION -w WORKGROUP"`, &snap)
	if snap.Hostname != "DISKSTATION" || snap.Workgroup != "WORKGROUP" {
		t.Fatalf("args: %+v", snap)
	}
}

func TestInspectDoesNotPanic(t *testing.T) {
	_ = Inspect()
}
