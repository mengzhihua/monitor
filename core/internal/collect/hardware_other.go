//go:build !linux && !darwin && !windows && !freebsd

package collect

import (
	"context"

	"github.com/mengzhihua/monitor/core/internal/registry"
)

func detectPlatformHardware(context.Context, *registry.Hardware) {}
func newHardwareSensor(*registry.Hardware) *hardwareSensor       { return nil }
