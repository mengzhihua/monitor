//go:build linux

package storage

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func disks() []Disk {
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
	return strings.HasPrefix(name, "loop") || strings.HasPrefix(name, "ram") || strings.HasPrefix(name, "zram") || strings.HasPrefix(name, "sr")
}

func arrays() []Array {
	raw, err := os.ReadFile("/proc/mdstat")
	if err != nil {
		return []Array{}
	}
	return parseMDStat(string(raw))
}
