package hostinfo

import "testing"

func TestInspectHasHostnameAndClock(t *testing.T) {
	snap := Inspect()
	if snap.Hostname == "" || snap.Now == 0 || snap.CPUCores < 1 || snap.LogicalCPUs < snap.CPUCores {
		t.Fatalf("incomplete info: %+v", snap)
	}
}

func TestParseTimedatectl(t *testing.T) {
	ntp := parseTimedatectl("Timezone=Asia/Shanghai\nNTP=yes\nNTPSynchronized=yes\n")
	if ntp.Timezone != "Asia/Shanghai" || !ntp.Enabled || !ntp.Synchronized {
		t.Fatalf("ntp: %+v", ntp)
	}
}
