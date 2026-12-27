//go:build darwin

package storage

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDiskutilPhysicalOnly(t *testing.T) {
	got := appleDisks(func(args ...string) []byte {
		switch strings.Join(args, " ") {
		case "list -plist physical":
			return []byte(`<plist><dict><key>WholeDisks</key><array><string>disk0</string><string>disk1</string><string>disk7</string><string>disk2s1</string><string>--bad</string></array></dict></plist>`)
		case "info -plist disk0":
			return []byte(`<plist><dict><key>DeviceIdentifier</key><string>disk0</string><key>SolidState</key><true/><key>MediaName</key><string>SSD</string><key>SMARTStatus</key><string>Verified</string><key>SerialNumber</key><string>private</string><key>TotalSize</key><integer>4096</integer></dict></plist>`)
		case "info -plist disk1":
			return []byte(`<plist><dict><key>DeviceIdentifier</key><string>disk1</string><key>VirtualOrPhysical</key><string>Virtual</string></dict></plist>`)
		case "info -plist disk7":
			return []byte(`<plist><dict><key>DeviceIdentifier</key><string>disk7</string><key>SMARTStatus</key><string>Failing</string></dict></plist>`)
		default:
			t.Fatalf("unexpected diskutil args %v", args)
			return nil
		}
	})
	if len(got) != 2 || got[0].Model != "SSD" || got[0].Size != 4096 || got[0].Rotational == nil || *got[0].Rotational || got[0].Smart != "passed" || got[1].Rotational != nil || got[1].Smart != "failed" {
		t.Fatalf("inventory %+v", got)
	}
	if b, _ := json.Marshal(got); strings.Contains(string(b), "private") {
		t.Fatal("exposed device identity")
	}
}
