package quotainv

import "testing"

func TestParseRepquota(t *testing.T) {
	entries := parseRepquota("*** Report for user quotas on device /dev/sda1\nBlock grace time: 7days\n                        Block limits                File limits\nUser            used    soft    hard  grace    used  soft  hard  grace\n----------------------------------------------------------------------\nalice     --    1024    2048    4096            10     0     0\n")
	if len(entries) != 1 || entries[0].User != "alice" || entries[0].Used != "1024" || entries[0].Mount != "/dev/sda1" {
		t.Fatalf("entries: %+v", entries)
	}
}

func TestInspectReturnsSlice(t *testing.T) {
	if Inspect().Entries == nil {
		t.Fatal("nil entries")
	}
}
