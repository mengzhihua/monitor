//go:build linux

package storage

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

func usbDisks() []Disk {
	out := make([]Disk, 0)
	for _, disk := range disks(context.Background()) {
		if removable(disk.Name) || usbBus(disk.Name) {
			out = append(out, disk)
		}
	}
	return out
}

func removable(name string) bool {
	return readTrim(filepath.Join("/sys/block", name, "removable")) == "1"
}

func usbBus(name string) bool {
	target, err := filepath.EvalSymlinks(filepath.Join("/sys/block", name))
	if err != nil {
		target, err = os.Readlink(filepath.Join("/sys/block", name))
		if err != nil {
			return false
		}
	}
	return strings.Contains(target, "/usb")
}
