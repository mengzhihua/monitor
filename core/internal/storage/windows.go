//go:build windows

package storage

import (
	"context"
	"strconv"
	"strings"

	"github.com/yusufpapurcu/wmi"
)

// Use the Windows disk index for smartctl's /dev/pdN device name. An
// operating-system status of OK by itself is not a SMART test result.
func disks(ctx context.Context) []Disk {
	var drives []struct {
		Index         uint32
		Model         string
		Size          uint64
		InterfaceType string
	}
	if ctx.Err() != nil || wmi.Query("SELECT Index,Model,Size,InterfaceType FROM Win32_DiskDrive WHERE Size > 0", &drives) != nil {
		return []Disk{}
	}
	out := make([]Disk, 0, len(drives))
	for _, d := range drives {
		out = append(out, Disk{Name: "pd" + strconv.FormatUint(uint64(d.Index), 10), Model: strings.TrimSpace(d.Model), Bus: d.InterfaceType, Size: d.Size})
	}
	return out
}
