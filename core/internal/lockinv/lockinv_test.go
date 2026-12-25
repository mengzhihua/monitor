package lockinv

import "testing"

func TestParseFaillock(t *testing.T) {
	snap := Snapshot{}
	parseFaillock("deny = 5\nunlock_time = 600\nfail_interval = 900\n", &snap)
	if snap.Deny != 5 || snap.UnlockTime != 600 || snap.FailInterval != 900 {
		t.Fatalf("faillock: %+v", snap)
	}
}

func TestInspectDoesNotPanic(t *testing.T) {
	_ = Inspect()
}
