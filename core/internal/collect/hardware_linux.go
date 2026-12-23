//go:build linux

package collect

import (
	"context"

	"github.com/mengzhihua/monitor/core/internal/registry"
)

func detectPlatformHardware(_ context.Context, h *registry.Hardware) { linuxInventory("/", h) }
func newHardwareSensor(_ *registry.Hardware) *hardwareSensor {
	p := &sysfsProbe{root: "/"}
	return &hardwareSensor{read: p.sample}
}
