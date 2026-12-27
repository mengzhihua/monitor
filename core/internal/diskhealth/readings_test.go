package diskhealth

import "testing"

func TestParseMDStat(t *testing.T) {
	raw := `Personalities : [raid1]
md0 : active raid1 sdb1[1] sda1[0]
      1046528 blocks super 1.2 [2/2] [UU]

unused devices: <none>
`
	got := ParseMDStat(raw)
	if len(got) != 1 || got[0].Name != "md0" || got[0].Level != "raid1" || got[0].State != "active" {
		t.Fatalf("mdstat: %+v", got)
	}
	if len(got[0].Devices) != 2 || got[0].Devices[0] != "sdb1" || got[0].Devices[1] != "sda1" {
		t.Fatalf("devices: %+v", got[0].Devices)
	}
}

func TestParseMDStatInactiveArray(t *testing.T) {
	raw := `Personalities : [raid1]
md0 : inactive sdb1[1](S) sda1[0](S)
      1046528 blocks

unused devices: <none>
`
	got := ParseMDStat(raw)
	if len(got) != 1 || got[0].Name != "md0" || got[0].State != "inactive" || got[0].Level != "" {
		t.Fatalf("inactive mdstat: %+v", got)
	}
	if len(got[0].Devices) != 2 || got[0].Devices[0] != "sdb1" || got[0].Devices[1] != "sda1" {
		t.Fatalf("inactive devices: %+v", got[0].Devices)
	}
}

func TestParseTemperatureUsesCurrentValue(t *testing.T) {
	ata := "194 Temperature_Celsius     0x0022   100   100   000    Old_age   Always       -       35 (0 21 0 0 0)\n"
	got := ParseSMART([]byte(ata), nil).Temperature
	if got == nil || *got != 35 {
		t.Fatalf("ata temperature: %v", got)
	}
	nvme := "Temperature:                        35 Celsius\n"
	got = ParseSMART([]byte(nvme), nil).Temperature
	if got == nil || *got != 35 {
		t.Fatalf("nvme temperature: %v", got)
	}
}

func TestMDStatMemberLossAndOperations(t *testing.T) {
	raw := `Personalities : [raid5]
md0 : active (read-only) raid5 sda1[0] sdb1[1](F) sdc1[2] sdd1[3](S)
	1000 blocks super 1.2 level 5, 64k chunk [3/2] [U_U]
	[=>...................]  recovery =  7.3% (73/1000) finish=0.1min speed=20K/sec
	bitmap: 0/2 pages [0KB], 65536KB chunk
md1 : active raid1 sde1[0] sdf1[1]
	1234 blocks super 1.2 [2/2]
	[>....................] check = 0.0% (0/1234)
md2 : active raid1 sdg1[1]
	2200 blocks [2/1]
	resync=DELAYED
md3 : inactive
md4 : active linear sdb[0]
	1234 blocks super 1.2
	[>..] repair = 101%
unused devices: <none>`
	arr := ParseMDStat(raw)
	if len(arr) != 5 {
		t.Fatalf("arrays: %+v", arr)
	}
	a := arr[0]
	if !a.ReadOnly || a.Level != "raid5" || a.Expected != 3 || a.Active != 2 || len(a.Failed) != 1 || a.Failed[0] != "sdb1" || len(a.Spares) != 1 || a.Spares[0] != "sdd1" || a.Operation != "recovery" || a.Progress == nil || *a.Progress != 7.3 {
		t.Fatalf("degraded: %+v", a)
	}
	if arr[1].Expected != 2 || arr[1].Active != 2 || arr[1].Operation != "check" || arr[1].Progress == nil || *arr[1].Progress != 0 || arr[2].Active != 1 || arr[2].Expected != 2 || arr[2].Operation != "resync" || arr[2].Progress != nil || arr[3].Detail != "" || arr[4].Expected != 0 || arr[4].Progress != nil {
		t.Fatalf("operation parsing: %+v", arr)
	}
}

func TestSMARTStatusAndRawReadings(t *testing.T) {
	raw := `SMART overall-health self-assessment test result: PASSED
Warning Comp. Temperature Threshold: 83 Celsius
Temperature Sensor 1: 68 Celsius
Power On Hours: 1,234
Power Cycles: 0
Percentage Used: 117%
SMART Health Status: FAILED
SMART Health Status: OK`
	r := ParseSMART([]byte(raw), nil)
	if r.Smart != "failed" || r.Temperature != nil || r.Hours == nil || *r.Hours != 1234 || r.Cycles == nil || *r.Cycles != 0 || r.Wear == nil || *r.Wear != 117 {
		t.Fatalf("unexpected values %+v", r)
	}
	r = ParseSMART([]byte("No PASSED tests, command FAILED\nCurrent Drive Temperature: 32 C"), nil)
	if r.Smart != "unknown" || r.Temperature == nil || *r.Temperature != 32 {
		t.Fatalf("non-health text: %+v", r)
	}
	r = ParseSMART([]byte(`{"temperature":{"current":0},"nvme_smart_health_information_log":{"percentage_used":3}}`), nil)
	if r.Smart != "unknown" || r.Temperature == nil || *r.Temperature != 0 || r.Wear == nil || *r.Wear != 3 || r.Hours != nil {
		t.Fatalf("missing fields: %+v", r)
	}
	r = ParseSMART([]byte("  9 Power_On_Hours 0x0032 100 100 000 Old_age Always - 3578\n 12 Power_Cycle_Count 0x0032 100 100 000 Old_age Always - 99"), nil)
	if r.Hours == nil || *r.Hours != 3578 || r.Cycles == nil || *r.Cycles != 99 {
		t.Fatal("expected raw ATA counters")
	}
}
