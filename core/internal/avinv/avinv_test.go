package avinv

import "testing"

func TestParseClamd(t *testing.T) {
	snap := Snapshot{}
	parseClamd("LocalSocket /var/run/clamav/clamd.ctl\nTCPSocket 3310\n", &snap)
	if snap.Socket != "/var/run/clamav/clamd.ctl" || snap.Port != 3310 {
		t.Fatalf("clamd: %+v", snap)
	}
}

func TestParseFreshclamDir(t *testing.T) {
	if got := parseFreshclamDir("DatabaseDirectory /var/lib/clamav\n"); got != "/var/lib/clamav" {
		t.Fatalf("dir: %s", got)
	}
}

func TestInspectDoesNotPanic(t *testing.T) {
	_ = Inspect()
}
