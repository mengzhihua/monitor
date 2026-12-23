package collect

import (
	"context"
	"strconv"
	"time"

	"github.com/mengzhihua/monitor/core/internal/registry"
	"golang.org/x/sys/unix"
)

func detectPlatformHardware(_ context.Context, h *registry.Hardware) {
	h.CPUModel, _ = unix.Sysctl("hw.model")
}
func newHardwareSensor(h *registry.Hardware) *hardwareSensor {
	return &hardwareSensor{read: func(_ context.Context, _ time.Time) hardwareSample {
		s := hardwareSample{source: "dev.cpu.freq"}
		for i := 0; i < min(h.LogicalCPUs, 256); i++ {
			id := strconv.Itoa(i)
			if mhz, err := unix.SysctlUint32("dev.cpu." + id + ".freq"); err == nil {
				s.clock("cpu"+id, float64(mhz))
			}
		}
		return s
	}}
}
