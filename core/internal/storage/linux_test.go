//go:build linux

package storage

import "testing"

func TestPhysicalDiskCandidates(t *testing.T) {
	for _, name := range []string{"loop0", "ram0", "zram0", "dm-0", "md127", "sr0"} {
		if !skipDisk(name) {
			t.Fatalf("logical device %s counted as a drive", name)
		}
	}
	for _, name := range []string{"sda", "nvme1n1", "vda", "mmcblk0"} {
		if skipDisk(name) {
			t.Fatalf("missing drive %s", name)
		}
	}
}
