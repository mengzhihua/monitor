package resmon

import "testing"

func TestProcessTable(t *testing.T) {
	rows := parseProcessTable(`
   21  2048  125:00.00 01:00:00 Window Server
   22  12  0:00.00 1-02:03:04 idle
   23  100  0:00.01 00:00 very new
   24  - 0:01.50 00:02 no rss
   25  55  - 00:02 no cpu
   26  18014398509481984  0:01.00 - overflow
   27  10  0:00.10 00:01 ps
   bad row
`, 27)
	if len(rows) != 5 || rows[0].pid != 21 || rows[0].memory != 2<<20 || rows[0].name != "Window Server" || rows[0].cpu != 100.0*7500/3600 {
		t.Fatalf("bad table: %+v", rows)
	}
	if !rows[1].cpuOK || rows[1].cpu != 0 || rows[2].cpuOK || !rows[2].memoryOK || rows[3].memoryOK || rows[3].cpu != 75 || rows[4].cpuOK {
		t.Fatalf("invalid unavailable flags: %+v", rows)
	}
	if n, ok := psSeconds("1-02:03:04"); !ok || n != 93784 {
		t.Fatal("incorrect elapsed time")
	}
}
