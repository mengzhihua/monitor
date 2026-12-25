package storage

import (
	"context"
	"testing"
)

func TestParseMDStat(t *testing.T) {
	raw := `Personalities : [raid1]
md0 : active raid1 sdb1[1] sda1[0]
      1046528 blocks super 1.2 [2/2] [UU]

unused devices: <none>
`
	got := parseMDStat(raw)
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
	got := parseMDStat(raw)
	if len(got) != 1 || got[0].Name != "md0" || got[0].State != "inactive" || got[0].Level != "" {
		t.Fatalf("inactive mdstat: %+v", got)
	}
	if len(got[0].Devices) != 2 || got[0].Devices[0] != "sdb1" || got[0].Devices[1] != "sda1" {
		t.Fatalf("inactive devices: %+v", got[0].Devices)
	}
}

func TestParseTemperatureUsesCurrentValue(t *testing.T) {
	ata := "194 Temperature_Celsius     0x0022   100   100   000    Old_age   Always       -       35 (0 21 0 0 0)\n"
	got := parseTemperature(ata)
	if got == nil || *got != 35 {
		t.Fatalf("ata temperature: %v", got)
	}
	nvme := "Temperature:                        35 Celsius\n"
	got = parseTemperature(nvme)
	if got == nil || *got != 35 {
		t.Fatalf("nvme temperature: %v", got)
	}
}

func TestInspectReturnsVolumes(t *testing.T) {
	snap := Inspect(context.Background())
	if snap.Volumes == nil || snap.Disks == nil || snap.Arrays == nil {
		t.Fatal("nil slices")
	}
	if len(snap.Volumes) == 0 {
		t.Fatal("expected at least one mounted volume")
	}
}
