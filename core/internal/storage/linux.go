//go:build linux

package storage

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func disks(_ context.Context) []Disk {
	entries, err := os.ReadDir("/sys/block")
	if err != nil {
		return []Disk{}
	}
	out := make([]Disk, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if skipDisk(name) {
			continue
		}
		base := filepath.Join("/sys/block", name)
		sectors, _ := strconv.ParseUint(readTrim(filepath.Join(base, "size")), 10, 64)
		item := Disk{
			Name:  name,
			Model: readTrim(filepath.Join(base, "device", "model")),
			Size:  sectors * 512,
		}
		if raw := readTrim(filepath.Join(base, "queue", "rotational")); raw == "0" || raw == "1" {
			rot := raw == "1"
			item.Rotational = &rot
		}
		out = append(out, item)
	}
	return out
}

func skipDisk(name string) bool {
	// Volume and RAID maps are shown separately from their backing devices.
	for _, prefix := range []string{"loop", "ram", "zram", "sr", "dm-", "md"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}
