package collect

import (
	"context"
	"os"
	"os/exec"
	"time"

	"github.com/mengzhihua/monitor/core/internal/registry"
)

// Apple Silicon provides cluster telemetry, not an Intel turbo ratio.
func macProcessorInfo(*registry.Hardware) {}

func macProcessorSensor(_ *registry.Hardware) *hardwareSensor {
	// powermetrics requires privileges. Never probe sudo or change permissions.
	if os.Geteuid() != 0 {
		return nil
	}
	return &hardwareSensor{interval: 5 * time.Second, read: func(ctx context.Context, _ time.Time) hardwareSample {
		sampleCtx, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
		defer cancel()
		cmd := exec.CommandContext(sampleCtx, "/usr/bin/powermetrics", "--samplers", "cpu_power", "-i", "150", "-n", "1")
		cmd.Env = []string{"LC_ALL=C", "PATH=/usr/bin:/usr/sbin:/bin:/sbin"}
		data, err := cmd.Output()
		if err != nil {
			return hardwareSample{}
		}
		return applePower(string(data))
	}}
}
